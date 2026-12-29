package client_scim

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
)

var _ provisioningports.ProvisioningTargetClient = (*Client)(nil)

// Client is the outbound SCIM 2.0 wire client for one ProvisioningConnection.
// It sends idempotent, mapping-driven resource documents built by BuildResource
// to a downstream SCIM service provider (docs/modules/provisioning/ §配送・信頼性).
// HTTPClient is injectable so tests can point it at an httptest.Server without
// the SSRF-safe dialer NewClient builds for production use (mirrors
// idmagic/shared/security/tokens_jose.JWKResolver's ValidateJWKSURI/Destinations split).
type Client struct {
	HTTPClient *http.Client
	BaseURL    string
	// tokenSource supplies the Authorization value for each request. bearer_token
	// connections return the stored value; oauth2_client_credentials connections
	// fetch, reuse and re-fetch an access token (RFC 6749 §4.4). Keeping it behind
	// this interface is what lets every send path below stay unaware of the
	// connection's auth method.
	tokenSource tokenSource
}

// NewClient validates baseURL (ValidateOutboundBaseURL) and builds a Client with
// an SSRF-safe transport for production use. credential selects how the outbound
// Authorization value is obtained; secret is the stored credential (a bearer
// token, or the OAuth2 client secret).
func NewClient(
	baseURL string,
	credential provisioningdomain.ProvisioningConnectionCredentialMetadata,
	secret string,
) (*Client, error) {
	if err := provisioningdomain.ValidateOutboundBaseURL(baseURL); err != nil {
		return nil, err
	}
	httpClient := newSafeHTTPClient()
	// The token endpoint is reached with the same SSRF-safe client as the SCIM
	// endpoints: it is an operator-supplied URL and deserves the same treatment.
	source, err := newTokenSource(credential, secret, httpClient, time.Now)
	if err != nil {
		return nil, err
	}
	return &Client{HTTPClient: httpClient, BaseURL: baseURL, tokenSource: source}, nil
}

// NewBearerTokenClient builds a Client that presents a fixed bearer token over
// the supplied http.Client. Production code goes through NewClient, which also
// builds the SSRF-safe transport and picks the token source from the auth
// method; this exists for callers that inject their own transport.
func NewBearerTokenClient(httpClient *http.Client, baseURL, token string) *Client {
	return &Client{HTTPClient: httpClient, BaseURL: baseURL, tokenSource: staticToken(token)}
}

const maxResponseBytes = 1 << 20 // 1 MiB, mirrors idmagic/shared/security/tokens_jose.maxJWKSBytes

// do sends one SCIM request. A 401 is retried exactly once with a freshly
// fetched token, because a downstream may expire a token before its stated
// lifetime. Retrying only once matters: a connection whose credentials are
// simply wrong must not hammer the downstream token endpoint.
func (c *Client) do(ctx context.Context, method, path string, body any) (*http.Response, []byte, error) {
	resp, data, err := c.send(ctx, method, path, body, false)
	if err != nil {
		return nil, nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized && c.tokenSource != nil {
		return c.send(ctx, method, path, body, true)
	}
	return resp, data, nil
}

func (c *Client) send(ctx context.Context, method, path string, body any, refreshToken bool) (*http.Response, []byte, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Accept", "application/scim+json")
	if body != nil {
		req.Header.Set("Content-Type", "application/scim+json")
	}
	if c.tokenSource != nil {
		// The token is resolved per request. For bearer_token this is the stored
		// value; for oauth2_client_credentials it may trigger a fetch. Failing to
		// obtain one fails the task rather than sending it unauthenticated.
		token, tokenErr := c.tokenSource.token(ctx, refreshToken)
		if tokenErr != nil {
			return nil, nil, tokenErr
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, nil, err
	}
	return resp, data, nil
}

// classify maps a non-2xx SCIM response to the protocol-agnostic error
// taxonomy ports.ConflictError/ports.NotFoundError/ports.RetryableError
// declares (decision 2: the provisioning engine usecase must not depend
// on this package).
func classify(resp *http.Response, data []byte) error {
	switch {
	case resp.StatusCode == http.StatusConflict:
		return &provisioningports.ConflictError{Detail: scimErrorDetail(data)}
	case resp.StatusCode == http.StatusNotFound:
		return &provisioningports.NotFoundError{}
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return &provisioningports.RetryableError{StatusCode: resp.StatusCode, RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After"))}
	default:
		return fmt.Errorf("provisioning/scim: unexpected status %d: %s", resp.StatusCode, scimErrorDetail(data))
	}
}

func scimErrorDetail(data []byte) string {
	var payload struct {
		Detail string `json:"detail"`
	}
	if json.Unmarshal(data, &payload) == nil && payload.Detail != "" {
		return payload.Detail
	}
	return string(data)
}

func parseRetryAfter(header string) time.Duration {
	if header == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(header); err == nil {
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(header); err == nil {
		return time.Until(when)
	}
	return 0
}

// Discover fetches /ServiceProviderConfig and caches nothing itself; callers
// persist the result on ProvisioningConnection.Capabilities
// (docs/modules/provisioning/ interfaces.TestProvisioningConnection).
func (c *Client) Discover(ctx context.Context) (provisioningdomain.ProvisioningCapabilities, error) {
	resp, data, err := c.do(ctx, http.MethodGet, "/ServiceProviderConfig", nil) //nolint:bodyclose // do() already reads and closes resp.Body before returning
	if err != nil {
		return provisioningdomain.ProvisioningCapabilities{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return provisioningdomain.ProvisioningCapabilities{}, classify(resp, data)
	}
	var payload struct {
		Patch  struct{ Supported bool } `json:"patch"`
		Bulk   struct{ Supported bool } `json:"bulk"`
		Filter struct{ Supported bool } `json:"filter"`
		Etag   struct{ Supported bool } `json:"etag"`
		Sort   struct{ Supported bool } `json:"sort"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return provisioningdomain.ProvisioningCapabilities{}, fmt.Errorf("provisioning/scim: decode ServiceProviderConfig: %w", err)
	}
	return provisioningdomain.ProvisioningCapabilities{
		SupportsPatch:  payload.Patch.Supported,
		SupportsBulk:   payload.Bulk.Supported,
		SupportsFilter: payload.Filter.Supported,
		SupportsEtag:   payload.Etag.Supported,
		SupportsSort:   payload.Sort.Supported,
	}, nil
}

// CreateUser applies rules against attrs (BuildResource) and POSTs the result to
// /Users, returning the downstream id and etag (etag is nil when the response
// has none, e.g. supports_etag=false). It satisfies ports.ProvisioningTargetClient.
func (c *Client) CreateUser(ctx context.Context, rules []provisioningdomain.AttributeMappingRule, attrs map[string]any) (remoteID string, etag *string, err error) {
	doc, err := BuildResource(rules, resolverFromMap(attrs), ApplyOnCreate)
	if err != nil {
		return "", nil, err
	}
	return c.createResource(ctx, "/Users", withSchemas(doc, userSchemaURN))
}

// CreateGroup applies rules against attrs and POSTs the result to /Groups.
func (c *Client) CreateGroup(ctx context.Context, rules []provisioningdomain.AttributeMappingRule, attrs map[string]any) (remoteID string, etag *string, err error) {
	doc, err := BuildResource(rules, resolverFromMap(attrs), ApplyOnCreate)
	if err != nil {
		return "", nil, err
	}
	return c.createResource(ctx, "/Groups", withSchemas(doc, groupSchemaURN))
}

// RFC 7643 §3 が定める core スキーマの URN。リソース表現の `schemas` に載せる。
const (
	userSchemaURN  = "urn:ietf:params:scim:schemas:core:2.0:User"
	groupSchemaURN = "urn:ietf:params:scim:schemas:core:2.0:Group"
)

// withSchemas はリソース表現に必須属性 `schemas` を載せる。
//
// これは属性対応付けの外側に置く。`schemas` はリソース表現の必須属性であって
// 対応付けの対象ではなく、管理者が編集できる表に置くと消せてしまうからである
// (対応付けの対象パスの文法は配列リテラルを取れないので、そもそも書けない)。
//
// 載せるのはリソース表現だけである。PATCH の本文は `PatchOp` というメッセージで、
// 自分の URN を既に持つ。その `Operations[].value` は部分断片であってリソース表現
// ではないので、`schemas` を持たない。
func withSchemas(doc map[string]any, urn string) map[string]any {
	out := make(map[string]any, len(doc)+1)
	maps.Copy(out, doc)
	out["schemas"] = []string{urn}
	return out
}

func resolverFromMap(attrs map[string]any) AttributeResolver {
	return func(key string) (any, bool) {
		v, ok := attrs[key]
		return v, ok
	}
}

func (c *Client) createResource(ctx context.Context, path string, doc map[string]any) (string, *string, error) {
	resp, data, err := c.do(ctx, http.MethodPost, path, doc) //nolint:bodyclose // do() already reads and closes resp.Body before returning
	if err != nil {
		return "", nil, err
	}
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", nil, classify(resp, data)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &created); err != nil {
		return "", nil, fmt.Errorf("provisioning/scim: decode created resource: %w", err)
	}
	return created.ID, etagFromHeader(resp), nil
}

func etagFromHeader(resp *http.Response) *string {
	if v := resp.Header.Get("ETag"); v != "" {
		return &v
	}
	return nil
}

// UpdateUser applies rules against attrs (BuildResource) as the desired-state
// document for remoteID. When supportsPatch is true it sends a single PATCH
// replace operation (RFC 7644 §3.5.2.1, an operation without "path" replaces
// the listed top-level attributes); otherwise it falls back to PUT (full
// resource replace), per the PATCH→PUT fallback requirement.
func (c *Client) UpdateUser(ctx context.Context, remoteID string, rules []provisioningdomain.AttributeMappingRule, attrs map[string]any, supportsPatch bool) (*string, error) {
	doc, err := BuildResource(rules, resolverFromMap(attrs), ApplyOnUpdate)
	if err != nil {
		return nil, err
	}
	return c.updateResource(ctx, "/Users/"+url.PathEscape(remoteID), doc, userSchemaURN, supportsPatch)
}

// UpdateGroup applies rules against attrs as the desired-state document for a
// Group (excluding members, which PatchGroupMembers manages incrementally).
func (c *Client) UpdateGroup(ctx context.Context, remoteID string, rules []provisioningdomain.AttributeMappingRule, attrs map[string]any, supportsPatch bool) (*string, error) {
	doc, err := BuildResource(rules, resolverFromMap(attrs), ApplyOnUpdate)
	if err != nil {
		return nil, err
	}
	return c.updateResource(ctx, "/Groups/"+url.PathEscape(remoteID), doc, groupSchemaURN, supportsPatch)
}

func (c *Client) updateResource(ctx context.Context, path string, doc map[string]any, schemaURN string, supportsPatch bool) (*string, error) {
	method := http.MethodPut
	// PUT は完全なリソース表現を送るので schemas を持つ。PATCH の本文は PatchOp
	// というメッセージで自分の URN を持ち、その value は部分断片なので持たない。
	body := any(withSchemas(doc, schemaURN))
	if supportsPatch {
		method = http.MethodPatch
		body = map[string]any{
			"schemas":    []string{"urn:ietf:params:scim:api:messages:2.0:PatchOp"},
			"Operations": []any{map[string]any{"op": "replace", "value": doc}},
		}
	}
	resp, data, err := c.do(ctx, method, path, body) //nolint:bodyclose // do() already reads and closes resp.Body before returning
	if err != nil {
		return nil, err
	}
	if !updateSucceeded(method, resp.StatusCode) {
		return nil, classify(resp, data)
	}
	return etagFromHeader(resp), nil
}

// updateSucceeded は更新の要求に対する成功の応答を判定する。
// PUT の成功は 200 だけである (RFC 7644 §3.5.1)。PATCH は本文を返さない 204 No Content も
// 成功に数える (RFC 7644 §3.5.2)。
func updateSucceeded(method string, status int) bool {
	if status == http.StatusOK {
		return true
	}
	return method == http.MethodPatch && status == http.StatusNoContent
}

// PatchGroupMembers sends a single add/remove Operation against a Group's
// members attribute.
// op must be "add" or "remove".
func (c *Client) PatchGroupMembers(ctx context.Context, remoteGroupID, op string, remoteUserIDs []string) error {
	members := make([]map[string]string, 0, len(remoteUserIDs))
	for _, id := range remoteUserIDs {
		members = append(members, map[string]string{"value": id})
	}
	body := map[string]any{
		"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:PatchOp"},
		"Operations": []any{map[string]any{
			"op":    op,
			"path":  "members",
			"value": members,
		}},
	}
	resp, data, err := c.do(ctx, http.MethodPatch, "/Groups/"+url.PathEscape(remoteGroupID), body) //nolint:bodyclose // do() already reads and closes resp.Body before returning
	if err != nil {
		return err
	}
	if !updateSucceeded(http.MethodPatch, resp.StatusCode) {
		return classify(resp, data)
	}
	return nil
}

// DeleteUser DELETEs /Users/{remoteID}. A 404 is treated as idempotent success
// (the resource is already gone, which is the desired end state).
func (c *Client) DeleteUser(ctx context.Context, remoteID string) error {
	return c.deleteResource(ctx, "/Users/"+url.PathEscape(remoteID))
}

// DeleteGroup DELETEs /Groups/{remoteID}, with the same 404-is-success idempotency.
func (c *Client) DeleteGroup(ctx context.Context, remoteID string) error {
	return c.deleteResource(ctx, "/Groups/"+url.PathEscape(remoteID))
}

func (c *Client) deleteResource(ctx context.Context, path string) error {
	resp, data, err := c.do(ctx, http.MethodDelete, path, nil) //nolint:bodyclose // do() already reads and closes resp.Body before returning
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return classify(resp, data)
	}
	return nil
}

// SearchUserByAttribute resolves a 409 conflict by looking up the existing
// downstream resource via MatchingRule.conflict_match_attribute
// (docs/modules/provisioning/ models.MatchingRule).
func (c *Client) SearchUserByAttribute(ctx context.Context, attribute, value string) (remoteID string, found bool, err error) {
	return c.searchResource(ctx, "/Users", attribute, value)
}

// SearchGroupByAttribute is the Group analogue of SearchUserByAttribute.
func (c *Client) SearchGroupByAttribute(ctx context.Context, attribute, value string) (remoteID string, found bool, err error) {
	return c.searchResource(ctx, "/Groups", attribute, value)
}

// jsonString はフィルターの比較値を JSON の文字列として符号化する (RFC 7644 §3.4.2.2 の compValue)。
// Go の引用符付けは `\x01` や `\v` のような JSON にない逃がし方を使うので使わない。
// HTML の特殊文字は SCIM の相手にとって意味を持たないので `\u` で逃がさない。
func jsonString(value string) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return "", fmt.Errorf("provisioning/scim: encode filter value: %w", err)
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

func (c *Client) searchResource(ctx context.Context, path, attribute, value string) (string, bool, error) {
	literal, err := jsonString(value)
	if err != nil {
		return "", false, err
	}
	filter := attribute + " eq " + literal
	resp, data, err := c.do(ctx, http.MethodGet, path+"?filter="+url.QueryEscape(filter), nil) //nolint:bodyclose // do() already reads and closes resp.Body before returning
	if err != nil {
		return "", false, err
	}
	if resp.StatusCode != http.StatusOK {
		return "", false, classify(resp, data)
	}
	var list struct {
		TotalResults int `json:"totalResults"`
		Resources    []struct {
			ID string `json:"id"`
		} `json:"Resources"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return "", false, fmt.Errorf("provisioning/scim: decode search results: %w", err)
	}
	if list.TotalResults == 0 || len(list.Resources) == 0 {
		return "", false, nil
	}
	return list.Resources[0].ID, true, nil
}
