package domain

// McpGateway は、接続先とは別に持つ Gateway の登録である (REQ-OAUTH2-127)。一つの Gateway が複数の上流を
// 中継し、上流ごとに接続先が一つ対応する。マネージド型の Gateway は上流を集めた集約も持てる (REQ-OAUTH2-129)。

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ambi/idmagic/backend/shared/protocol/mcp"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// McpGatewayHosting は Gateway の配置方法である。作成後は変えない。
type McpGatewayHosting string

const (
	McpGatewayManaged    McpGatewayHosting = "managed"
	McpGatewaySelfHosted McpGatewayHosting = "self_hosted"
)

// Gateway の登録の上限 (REQ-OAUTH2-127、REQ-OAUTH2-129)。
const (
	MaxMcpGatewayUpstreams          = 50
	MaxMcpGatewayAggregations       = 20
	MaxMcpGatewayAggregationMembers = 20
	MaxMcpGatewayAggregationTools   = 200
	maxMcpGatewayAllowedOrigins     = 20
)

// McpGatewayToolSeparator は集約のツール名で上流の公開パスと元の名前を分ける文字である。公開パスは含めない。
const McpGatewayToolSeparator = "_"

var mcpGatewayPathPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// ValidMcpGatewayPath は公開パスの形を確かめる。
func ValidMcpGatewayPath(path string) bool { return mcpGatewayPathPattern.MatchString(path) }

// McpGatewayUpstream は Gateway が中継する一つの MCP サーバーである。マネージド型だけが上流 URL、認証、
// Origin、規則を持ち、セルフホスト型だけが下流の宛先を持つ。
type McpGatewayUpstream struct {
	Path             string                    `json:"path"`
	ResourceServerID string                    `json:"resource_server_id"`
	UpstreamURL      string                    `json:"upstream_url,omitempty"`
	Authentication   string                    `json:"authentication,omitempty"`
	ConnectorID      string                    `json:"connector_id,omitempty"`
	REST             *mcp.RESTConfig           `json:"rest,omitempty"`
	AllowedOrigins   []string                  `json:"allowed_origins,omitempty"`
	GatewayRules     map[string]rules.ToolRule `json:"gateway_rules,omitempty"`
	Downstream       *McpDownstream            `json:"downstream,omitempty"`
}

// Rules は検証済みの規則を返す。保存した規則は Validate を通っているので、誤りは保存後の改変を表す。
func (u McpGatewayUpstream) Rules() (*rules.Set, error) { return rules.New(u.GatewayRules) }

// TokenExchangeResource はこの上流に登録した交換の宛先を返す。なければ空を返す (REQ-OAUTH2-079)。
func (u McpGatewayUpstream) TokenExchangeResource() string {
	switch {
	case u.Downstream != nil:
		return u.Downstream.Resource
	case u.Authentication == "token_exchange":
		return u.UpstreamURL
	}
	return ""
}

// McpGatewayAggregationMember は集約に載せる上流と、その上流から載せるツールである。Tools が空ならすべてを載せる。
type McpGatewayAggregationMember struct {
	UpstreamPath string   `json:"upstream_path"`
	Tools        []string `json:"tools,omitempty"`
}

// Includes は元の名前のツールを集約に載せるかを返す。
func (m McpGatewayAggregationMember) Includes(tool string) bool {
	return len(m.Tools) == 0 || slices.Contains(m.Tools, tool)
}

// McpGatewayAggregation は複数の上流を一つの公開 URL に集めた接続先である。
type McpGatewayAggregation struct {
	Path             string                        `json:"path"`
	ResourceServerID string                        `json:"resource_server_id"`
	Members          []McpGatewayAggregationMember `json:"members"`
}

// Member は公開パスの上流が集約に載っていれば、その項目を返す。
func (a McpGatewayAggregation) Member(upstreamPath string) (McpGatewayAggregationMember, bool) {
	for _, member := range a.Members {
		if member.UpstreamPath == upstreamPath {
			return member, true
		}
	}
	return McpGatewayAggregationMember{}, false
}

type McpGateway struct {
	TenantID     string                  `json:"tenant_id"`
	ID           string                  `json:"id"`
	Name         string                  `json:"name"`
	Hosting      McpGatewayHosting       `json:"hosting"`
	ClientID     string                  `json:"client_id"`
	Upstreams    []McpGatewayUpstream    `json:"upstreams"`
	Aggregations []McpGatewayAggregation `json:"aggregations"`
	CreatedAt    time.Time               `json:"created_at"`
	UpdatedAt    time.Time               `json:"updated_at"`
}

// IsManaged は IdMagic の api プロセスが中継する Gateway かを返す。
func (g McpGateway) IsManaged() bool { return g.Hosting == McpGatewayManaged }

// Upstream は公開パスの上流を返す。
func (g McpGateway) Upstream(path string) (*McpGatewayUpstream, bool) {
	for i := range g.Upstreams {
		if g.Upstreams[i].Path == path {
			return &g.Upstreams[i], true
		}
	}
	return nil, false
}

// Aggregation は公開パスの集約を返す。
func (g McpGateway) Aggregation(path string) (*McpGatewayAggregation, bool) {
	for i := range g.Aggregations {
		if g.Aggregations[i].Path == path {
			return &g.Aggregations[i], true
		}
	}
	return nil, false
}

// UpstreamForResourceServer は接続先に対応する上流を返す。一つの接続先は一つの上流にだけ対応する。
func (g McpGateway) UpstreamForResourceServer(resourceServerID string) (*McpGatewayUpstream, bool) {
	for i := range g.Upstreams {
		if g.Upstreams[i].ResourceServerID == resourceServerID {
			return &g.Upstreams[i], true
		}
	}
	return nil, false
}

// ResourceServerIDs は上流と集約が参照するすべての接続先の ID を返す。
func (g McpGateway) ResourceServerIDs() []string {
	ids := make([]string, 0, len(g.Upstreams)+len(g.Aggregations))
	for _, upstream := range g.Upstreams {
		ids = append(ids, upstream.ResourceServerID)
	}
	for _, aggregation := range g.Aggregations {
		ids = append(ids, aggregation.ResourceServerID)
	}
	return ids
}

// Paths は上流と集約の公開パスを返す。
func (g McpGateway) Paths() []string {
	paths := make([]string, 0, len(g.Upstreams)+len(g.Aggregations))
	for _, upstream := range g.Upstreams {
		paths = append(paths, upstream.Path)
	}
	for _, aggregation := range g.Aggregations {
		paths = append(paths, aggregation.Path)
	}
	return paths
}

// Clone は保存と読み出しの間で一覧と規則を共有しない写しを返す。
func (g McpGateway) Clone() McpGateway {
	g.Upstreams = slices.Clone(g.Upstreams)
	for i := range g.Upstreams {
		g.Upstreams[i] = g.Upstreams[i].clone()
	}
	g.Aggregations = slices.Clone(g.Aggregations)
	for i := range g.Aggregations {
		members := slices.Clone(g.Aggregations[i].Members)
		for j := range members {
			members[j].Tools = slices.Clone(members[j].Tools)
		}
		g.Aggregations[i].Members = members
	}
	return g
}

func (u McpGatewayUpstream) clone() McpGatewayUpstream {
	if u.REST != nil {
		rest := *u.REST
		rest.Tools = slices.Clone(rest.Tools)
		u.REST = &rest
	}
	u.AllowedOrigins = slices.Clone(u.AllowedOrigins)
	if u.GatewayRules != nil {
		cloned := make(map[string]rules.ToolRule, len(u.GatewayRules))
		for name, rule := range u.GatewayRules {
			rule.Limits = slices.Clone(rule.Limits)
			for i := range rule.Limits {
				rule.Limits[i].By = slices.Clone(rule.Limits[i].By)
			}
			cloned[name] = rule
		}
		u.GatewayRules = cloned
	}
	if u.Downstream != nil {
		downstream := *u.Downstream
		downstream.Scopes = slices.Clone(u.Downstream.Scopes)
		u.Downstream = &downstream
	}
	return u
}

// Validate は Gateway の登録だけで決まる条件を確かめる。接続先の存在、テナントをまたぐ一意性、Gateway の
// クライアントの種類は、保存の前にユースケースが確かめる。
func (g McpGateway) Validate() error {
	if g.Hosting != McpGatewayManaged && g.Hosting != McpGatewaySelfHosted {
		return errors.New("hosting must be managed or self_hosted")
	}
	if strings.TrimSpace(g.ClientID) == "" {
		return errors.New("client_id is required")
	}
	if len(g.Upstreams) > MaxMcpGatewayUpstreams {
		return fmt.Errorf("upstreams must not exceed %d", MaxMcpGatewayUpstreams)
	}
	if len(g.Aggregations) > MaxMcpGatewayAggregations {
		return fmt.Errorf("aggregations must not exceed %d", MaxMcpGatewayAggregations)
	}
	if len(g.Aggregations) > 0 && !g.IsManaged() {
		return errors.New("aggregations are only valid for a managed gateway")
	}
	paths := g.Paths()
	for i, path := range paths {
		if !ValidMcpGatewayPath(path) {
			return fmt.Errorf("path %q must be 1 to 63 lowercase letters, digits, or inner hyphens", path)
		}
		if slices.Contains(paths[:i], path) {
			return fmt.Errorf("path %q is used more than once", path)
		}
	}
	ids := g.ResourceServerIDs()
	for i, id := range ids {
		if strings.TrimSpace(id) == "" {
			return errors.New("resource_server_id is required")
		}
		if slices.Contains(ids[:i], id) {
			return fmt.Errorf("resource server %q is used more than once", id)
		}
	}
	for _, upstream := range g.Upstreams {
		if err := upstream.validate(g.Hosting); err != nil {
			return fmt.Errorf("upstream %q: %w", upstream.Path, err)
		}
	}
	for _, aggregation := range g.Aggregations {
		if err := g.validateAggregation(aggregation); err != nil {
			return fmt.Errorf("aggregation %q: %w", aggregation.Path, err)
		}
	}
	return spec.All(
		spec.Required("ID", g.ID),
		spec.Required("Name", g.Name, spec.Chars(1, spec.LengthDisplayName)),
		spec.Required("CreatedAt", g.CreatedAt),
		spec.Required("UpdatedAt", g.UpdatedAt),
	)
}

func (u McpGatewayUpstream) validate(hosting McpGatewayHosting) error {
	if hosting == McpGatewaySelfHosted {
		if u.REST != nil {
			return errors.New("rest is only valid for a managed gateway")
		}
		if u.UpstreamURL != "" || u.Authentication != "" || u.ConnectorID != "" || len(u.AllowedOrigins) > 0 {
			return errors.New("upstream_url, authentication, connector_id and allowed_origins are only valid for a managed gateway")
		}
		if len(u.GatewayRules) > 0 {
			return errors.New("gateway_rules are only valid for a managed gateway; write self-hosted rules in the configuration file")
		}
		return u.validateDownstream()
	}
	if u.Downstream != nil {
		return errors.New("downstream is only valid for a self-hosted gateway")
	}
	if err := ValidateMcpUpstreamURL(u.UpstreamURL); err != nil {
		return err
	}
	switch u.Authentication {
	case "token_exchange":
		if u.ConnectorID != "" {
			return errors.New("connector_id is only valid for upstream_oauth")
		}
	case "upstream_oauth":
		if strings.TrimSpace(u.ConnectorID) == "" {
			return errors.New("connector_id is required for upstream_oauth")
		}
	default:
		return errors.New("authentication must be token_exchange or upstream_oauth")
	}
	if len(u.AllowedOrigins) > maxMcpGatewayAllowedOrigins {
		return fmt.Errorf("allowed_origins must not exceed %d", maxMcpGatewayAllowedOrigins)
	}
	for _, origin := range u.AllowedOrigins {
		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
			return errors.New("allowed_origins must contain HTTP origins without paths or credentials")
		}
	}
	if _, err := u.Rules(); err != nil {
		return fmt.Errorf("gateway_rules: %w", err)
	}
	if u.REST != nil {
		if _, err := u.REST.Compile(); err != nil {
			return fmt.Errorf("rest: %w", err)
		}
	}
	return nil
}

func (u McpGatewayUpstream) validateDownstream() error {
	d := u.Downstream
	if d == nil {
		return nil
	}
	parsed, err := url.Parse(d.Resource)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.Fragment != "" || strings.Contains(d.Resource, "#") {
		return errors.New("downstream resource must be an https URL without a fragment")
	}
	if len(d.Scopes) == 0 || len(d.Scopes) > maxDownstreamScopes {
		return errors.New("downstream scopes must contain between 1 and 32 scopes")
	}
	for i, scope := range d.Scopes {
		switch {
		case scope == "" || strings.ContainsFunc(scope, isScopeSeparator):
			return errors.New("downstream scopes must be single scope tokens")
		case scope == OfflineAccessScope || strings.HasPrefix(scope, "account:"):
			return errors.New("downstream scopes must not include offline_access or account scopes")
		case slices.Contains(d.Scopes[:i], scope):
			return errors.New("downstream scopes must not repeat")
		}
	}
	return nil
}

func (g McpGateway) validateAggregation(a McpGatewayAggregation) error {
	if len(a.Members) == 0 {
		return errors.New("members must not be empty")
	}
	if len(a.Members) > MaxMcpGatewayAggregationMembers {
		return fmt.Errorf("members must not exceed %d", MaxMcpGatewayAggregationMembers)
	}
	for i, member := range a.Members {
		if _, ok := g.Upstream(member.UpstreamPath); !ok {
			return fmt.Errorf("member %q is not an upstream of the gateway", member.UpstreamPath)
		}
		if slices.ContainsFunc(a.Members[:i], func(other McpGatewayAggregationMember) bool { return other.UpstreamPath == member.UpstreamPath }) {
			return fmt.Errorf("member %q is listed more than once", member.UpstreamPath)
		}
		if len(member.Tools) > MaxMcpGatewayAggregationTools {
			return fmt.Errorf("member %q tools must not exceed %d", member.UpstreamPath, MaxMcpGatewayAggregationTools)
		}
		for j, tool := range member.Tools {
			if tool == "" || slices.Contains(member.Tools[:j], tool) {
				return fmt.Errorf("member %q tools must be distinct and non-empty", member.UpstreamPath)
			}
		}
	}
	return nil
}

// ValidateResourceServers は、上流と集約の接続先が条件を満たすかを確かめる。規則の求めるスコープは接続先の登録にあり、マネージド型では接続先の
// resource が issuer に /mcp/{公開パス} を継いだ URL と一致し、セルフホスト型の下流の宛先は接続先の resource
// と異なる。resourceServers は ID から接続先への対応で、ないものは同じテナントにない。
func (g McpGateway) ValidateResourceServers(issuer string, resourceServers map[string]*McpResourceServer) error {
	check := func(path, id string) (*McpResourceServer, error) {
		server := resourceServers[id]
		if server == nil {
			return nil, fmt.Errorf("resource server %q does not exist", id)
		}
		if g.IsManaged() && server.Resource != McpGatewayPublicURL(issuer, path) {
			return nil, fmt.Errorf("resource of resource server %q must be %s", id, McpGatewayPublicURL(issuer, path))
		}
		return server, nil
	}
	for _, upstream := range g.Upstreams {
		server, err := check(upstream.Path, upstream.ResourceServerID)
		if err != nil {
			return fmt.Errorf("upstream %q: %w", upstream.Path, err)
		}
		if upstream.Downstream != nil && upstream.Downstream.Resource == server.Resource {
			return fmt.Errorf("upstream %q: downstream resource must differ from the resource server", upstream.Path)
		}
		set, err := upstream.Rules()
		if err != nil {
			return fmt.Errorf("upstream %q: gateway_rules: %w", upstream.Path, err)
		}
		if err := set.CheckScopes(server.Scopes); err != nil {
			return fmt.Errorf("upstream %q: %w", upstream.Path, err)
		}
	}
	for _, aggregation := range g.Aggregations {
		aggregate, err := check(aggregation.Path, aggregation.ResourceServerID)
		if err != nil {
			return fmt.Errorf("aggregation %q: %w", aggregation.Path, err)
		}
		// 集約のトークンは集約の接続先のスコープしか持てない。上流のスコープが欠けると、そのスコープを求める
		// ツールを集約から誰も呼び出せない (REQ-OAUTH2-129)。
		for _, member := range aggregation.Members {
			upstream, ok := g.Upstream(member.UpstreamPath)
			if !ok || resourceServers[upstream.ResourceServerID] == nil {
				continue
			}
			for _, scope := range resourceServers[upstream.ResourceServerID].Scopes {
				if !slices.Contains(aggregate.Scopes, scope) {
					return fmt.Errorf("aggregation %q: its resource server must register scope %q of upstream %q", aggregation.Path, scope, member.UpstreamPath)
				}
			}
		}
	}
	return nil
}

// McpGatewayPublicURL はマネージド型の公開 URL を返す (REQ-OAUTH2-091)。
func McpGatewayPublicURL(issuer, path string) string {
	return strings.TrimRight(issuer, "/") + "/mcp/" + path
}

// SplitMcpGatewayToolName は集約のツール名を最初の区切りで上流の公開パスと元の名前に分ける (REQ-OAUTH2-131)。
func SplitMcpGatewayToolName(name string) (upstreamPath, tool string, ok bool) {
	upstreamPath, tool, ok = strings.Cut(name, McpGatewayToolSeparator)
	if !ok || upstreamPath == "" || tool == "" {
		return "", "", false
	}
	return upstreamPath, tool, true
}

// McpGatewayToolName は集約で示すツール名を返す (REQ-OAUTH2-130)。
func McpGatewayToolName(upstreamPath, tool string) string {
	return upstreamPath + McpGatewayToolSeparator + tool
}
