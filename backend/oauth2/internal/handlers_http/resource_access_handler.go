// /resource-access/approval (REQ-OAUTH2-062)
package handlers_http

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tokenusecases "github.com/ambi/idmagic/backend/oauth2/internal/token/usecases"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/logging"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

type resourceAccessResponse struct {
	Decision          bool                       `json:"decision"`
	Reasons           []string                   `json:"reasons,omitempty"`
	ApprovedOperation *approvedOperationResponse `json:"approved_operation,omitempty"`
	// AuthorizationRemediation は承認に求める明細で、承認がないか使えない不許可だけが持つ。
	AuthorizationRemediation *authorizationRemediationResponse `json:"authorization_remediation,omitempty"`
	// ApprovalRequest は理由が approval_pending のときだけ持つ、起票したか参照した承認リクエストである。
	ApprovalRequest *startedApprovalResponse `json:"approval_request,omitempty"`
}

type startedApprovalResponse struct {
	ID          string    `json:"id"`
	Status      string    `json:"status"`
	ExpiresAt   time.Time `json:"expires_at"`
	ApprovalURI string    `json:"approval_uri"`
}

// authorizationRemediationResponse は draft-ietf-oauth-rar-metadata-remediation-00 の
// authorization_remediation を符号化する前の形である。一回限りの承認なので authorization_reference を持たない。
type authorizationRemediationResponse struct {
	AuthorizationDetails []spec.AuthorizationDetail `json:"authorization_details"`
}

type approvedOperationResponse struct {
	ApprovalRequestID string `json:"approval_request_id"`
	OperationDigest   string `json:"operation_digest"`
	Replayed          bool   `json:"replayed"`
}

// 業務の引数は短く、上限は巨大な本文の正規化で評価の入口を占有させないためにある。
const (
	maxOperationKeyLength        = 256
	maxOperationParametersLength = 64 << 10
)

// validOperationInput は REQ-OAUTH2-065 の形だけを確かめる。鍵を要求するかは規則が決めるので、
// 空は「規則が求めるときに不足」として扱い、ここでは拒否しない。
func validOperationInput(key, parameters string) bool {
	return utf8.RuneCountInString(key) <= maxOperationKeyLength &&
		strings.IndexFunc(key, unicode.IsControl) < 0 &&
		len(parameters) <= maxOperationParametersLength
}

// optionalFormBool は省略を偽として読み、true と false 以外を受け付けない。
func optionalFormBool(raw string) (bool, bool) {
	switch raw {
	case "", "false":
		return false, true
	case "true":
		return true, true
	}
	return false, false
}

func (d Deps) handleApproveResourceAccess(c *echo.Context) error {
	if err := c.Request().ParseForm(); err != nil {
		return support.NoStoreJSON(c, http.StatusBadRequest, support.OAuthErrorBody("invalid_request", "form parse"))
	}
	client, err := d.authenticateTokenClient(c)
	if err != nil {
		return writeOAuthError(c, err)
	}
	form := c.Request().PostFormValue
	in := tokenusecases.ResourceAccessRequest{
		TenantID: support.RequestTenantID(c), ClientID: client.ID, Resource: form("resource"), Token: form("token"),
		ResourceType: form("resource_type"), ResourceID: form("resource_id"), Relation: form("relation"),
		DPoPProof: form("dpop_proof"), HTM: form("htm"), HTU: form("htu"),
		CertificateThumbprint: form("client_certificate_thumbprint"),
		OperationKey:          form("operation_key"), OperationParameters: form("operation_parameters"),
		RequestID: logging.RequestIDFromContext(c.Request().Context()),
	}
	if in.Resource == "" || len(in.Resource) > 2048 {
		return support.NoStoreJSON(c, http.StatusBadRequest, support.OAuthErrorBody("invalid_request", "resource is required"))
	}
	if in.OperationKey == "" || !validOperationInput(in.OperationKey, in.OperationParameters) {
		return support.NoStoreJSON(c, http.StatusBadRequest,
			support.OAuthErrorBody("invalid_request", "operation_key or operation_parameters is not acceptable"))
	}
	approvalStart, startOK := optionalFormBool(form("approval_start"))
	in.ApprovalStart, in.ApprovalRequestID = approvalStart, form("approval_request_id")
	if !startOK || spec.All(spec.Optional("ApprovalRequestID", in.ApprovalRequestID, spec.UUID())) != nil {
		return support.NoStoreJSON(c, http.StatusBadRequest,
			support.OAuthErrorBody("invalid_request", "approval_start or approval_request_id is not acceptable"))
	}
	if form("gateway_rule") != "" || form("token_exchange_resource") != "" {
		return support.NoStoreJSON(c, http.StatusBadRequest,
			support.OAuthErrorBody("invalid_request", "approval requests do not accept rule results or exchange resources"))
	}
	in.ApprovalRequired = true
	in.ToolImpact = rules.Impact(form("tool_impact"))
	if _, present := c.Request().PostForm["tool_impact"]; present && !in.ToolImpact.Valid() {
		return support.NoStoreJSON(c, http.StatusBadRequest,
			support.OAuthErrorBody("invalid_request", "tool_impact is not acceptable"))
	}
	if in.Token == "" || in.ResourceType != spec.ResourceTypeMcpOperation || in.ResourceID == "" || in.Relation != spec.RelationMcpInvoke {
		return support.NoStoreJSON(c, http.StatusBadRequest,
			support.OAuthErrorBody("invalid_request", "token, resource_type, resource_id and relation are required"))
	}
	// 評価の必須依存なので、共通ヘルパーの nil 時の通過規則を使わない。
	if d.RateLimiter == nil {
		return support.NoStoreJSON(c, http.StatusServiceUnavailable,
			support.OAuthErrorBody("temporarily_unavailable", "the evaluation rate limiter is not configured"))
	}
	// 引用した二つの文字列を鍵にし、区切り文字を含むクライアント ID でも衝突させない。
	key := fmt.Sprintf("%q:%q", in.TenantID, client.ID)
	if blocked, err := support.CheckRateLimit(c, d.RateLimiter, d.Metrics, "resource_access", key); err != nil {
		return err
	} else if blocked {
		return nil
	}
	decision, err := tokenusecases.EvaluateResourceAccess(c.Request().Context(), tokenusecases.ResourceAccessDeps{
		Servers: d.McpResourceServerRepo, Gateways: d.McpGatewayRepo,
		Tokens:  tokenusecases.RevocationCheckingIntrospector{Deps: d.introspectDeps()},
		Clients: d.ClientRepo, Relations: d.RelationChecker, Replay: d.DpopReplayStore,
		Approvals: d.ApprovalRequestStore, Limiter: d.RateLimiter, Emit: d.Emit,
		Recipients: d.UserRepo, Notifier: d.Notifier,
		ApprovalURL: strings.TrimSuffix(support.RequestIssuer(c, d.Issuer), "/") + "/account/approvals",
	}, in, time.Now().UTC())
	if errors.Is(err, tokenusecases.ErrInvalidToolImpact) {
		return support.NoStoreJSON(c, http.StatusBadRequest,
			support.OAuthErrorBody("invalid_request", "tool_impact is not acceptable"))
	}
	if errors.Is(err, tokenusecases.ErrOperationKeyRequired) {
		return support.NoStoreJSON(c, http.StatusBadRequest,
			support.OAuthErrorBody("invalid_request", "operation_key is required for this operation"))
	}
	if errors.Is(err, tokenusecases.ErrResourceServerNotRegistered) {
		return support.NoStoreJSON(c, http.StatusForbidden,
			support.OAuthErrorBody("access_denied", "the client does not represent an active resource server"))
	}
	if err != nil {
		// 評価できないことを許可へ倒さない。原因はリソースサーバーへ語らない。
		c.Logger().Error("resource access evaluation failed", "error", err)
		return support.NoStoreJSON(c, http.StatusServiceUnavailable,
			support.OAuthErrorBody("temporarily_unavailable", "the evaluation could not complete"))
	}
	response := resourceAccessResponse{
		Decision: decision.Permitted, Reasons: decision.Reasons,
	}
	if use := decision.ApprovedOperation; use != nil {
		response.ApprovedOperation = &approvedOperationResponse{
			ApprovalRequestID: use.ApprovalRequestID, OperationDigest: use.OperationDigest, Replayed: use.Replayed,
		}
	}
	if len(decision.Remediation) > 0 {
		response.AuthorizationRemediation = &authorizationRemediationResponse{AuthorizationDetails: decision.Remediation}
	}
	if started := decision.StartedApproval; started != nil {
		response.ApprovalRequest = &startedApprovalResponse{
			ID: started.ID, Status: started.Status, ExpiresAt: started.ExpiresAt, ApprovalURI: started.URI,
		}
	}
	return support.NoStoreJSON(c, http.StatusOK, response)
}
