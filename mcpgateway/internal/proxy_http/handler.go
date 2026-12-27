// Package proxy_http は、MCP の入口で解釈、評価、転送、記録を編成する。
package proxy_http

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ambi/idmagic/mcpgateway/internal/approval_http"
	mcpgatewaydomain "github.com/ambi/idmagic/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/mcpgateway/internal/exchange_http"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp/rules"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/selfhost"
	"github.com/ambi/idmagic/mcpgateway/internal/verification_http"
)

// 実装が定義できる範囲 (-32000 から -32019) から割り当てるコードである。
const (
	codeForbidden              = -32000
	codeUnauthenticated        = -32001
	codeUnavailable            = -32002
	codeUpstreamFailed         = -32003
	codeApprovalUsed           = -32004
	codeApprovalOutcomeUnknown = -32005
)

const (
	outcomeForwarded       = "forwarded"
	outcomePermitted       = "permitted"
	outcomeDenied          = "denied"
	outcomeUnauthenticated = "unauthenticated"
	outcomeInvalid         = "invalid"
	outcomeUnavailable     = "unavailable"
	outcomeUpstreamFailed  = "upstream_failed"
	outcomeApprovalUnknown = "approval_outcome_unknown"
	outcomeInputRequired   = "input_required"
)

// approvalInputKey は InputRequiredResult の inputRequests と再送の inputResponses で、承認の elicitation を指す。
// 上流の MRTR の項目と衝突しないよう名前を分ける。
const approvalInputKey = "idmagic_approval"

const (
	metadataPath   = "/.well-known/oauth-protected-resource"
	maxLoggedValue = 128
	// envoyPartialBodyHeader は Envoy が ext_authz の呼び出しへ必ず付け、呼び出し元の値を上書きする。
	envoyPartialBodyHeader   = "X-Envoy-Auth-Partial-Body"
	envoyHeadersToRemove     = "X-Envoy-Auth-Headers-To-Remove"
	credentialHeadersToStrip = "authorization, dpop, cookie"
)

// Approver は承認の API を呼び出す。
type Approver interface {
	Approve(ctx context.Context, in approval_http.Request) (approval_http.Result, error)
}

// TokenVerifier はトークンと DPoP の証明を手元で検証する (REQ-MCPGATEWAY-018)。
type TokenVerifier interface {
	Verify(ctx context.Context, scheme, token, proof string) (verification_http.Verified, error)
}

// Exchanger は許可を下流宛のトークンへ交換する。
type Exchanger interface {
	Exchange(ctx context.Context, subjectToken, correlationID string) (exchange_http.Credential, error)
}

// LimitCounter は許可した呼び出しを上限で数える (REQ-MCPGATEWAY-021)。
type LimitCounter interface {
	Exceeded(tool string, limits []rules.Limit, subject rules.LimitSubject, now time.Time) (rules.Limit, bool)
}

// Admission は要求を受け付け、終わりに呼ぶ関数を返す (REQ-MCPGATEWAY-040)。
type Admission interface {
	Admit(now time.Time) (release func(), refusal mcpgatewaydomain.Refusal, retryAfterSeconds int)
}

// Recorder はツール別の指標を記録する。
type Recorder interface {
	Request(method, tool, outcome string)
	Evaluation(elapsed time.Duration)
}

// Options はハンドラーの依存である。
type Options struct {
	Resource *url.URL
	// Scopes は MCP サーバーの登録のスコープである。必要なスコープを書いていないツールは、そのすべてを求める
	// (REQ-MCPGATEWAY-019)。
	Scopes   []string
	Upstream *url.URL
	// EnvoyExtAuthz なら Upstream を持たず、許可を Envoy への応答で伝える。
	EnvoyExtAuthz       bool
	AuthorizationServer string
	AllowedOrigins      []string
	MaxBodyBytes        int64
	// Rules はツールごとの規則で、nil なら規則を持たない (REQ-MCPGATEWAY-017)。
	Rules *rules.Set
	// Limits は規則の上限を数える。規則が上限を持つなら必須である (REQ-MCPGATEWAY-021)。
	Limits LimitCounter
	// Tokens は手元の検証である。承認の規則が必要な操作でだけ Approver を使う。
	Tokens   TokenVerifier
	Approver Approver
	// Downstream があれば、転送ごとにトークンを差し替える (REQ-MCPGATEWAY-008)。
	Downstream    Exchanger
	REST          []mcp.RESTTool
	RESTExchange  func(context.Context, string, string, string, string) (exchange_http.Credential, error)
	UpstreamOAuth func(context.Context, mcpgatewaydomain.Principal, *http.Request) (*http.Response, error)
	ConnectorID   string
	ConnectionURL string
	// Members があれば、上流を持たない集約として振る舞う (REQ-MCPGATEWAY-034)。
	Members []Member
	// Admission があれば、トークンの検証の後に要求の数を制限する (REQ-MCPGATEWAY-040)。
	Admission Admission
	// Tenant と PublicPath は管理の構成での監査ログの項目で、設定ファイルの構成では空である (REQ-MCPGATEWAY-038)。
	Tenant, PublicPath string
	// RequestStateKey は承認を待つ再送の requestState を封じる鍵で、クライアントシークレットから導く (REQ-MCPGATEWAY-014)。
	RequestStateKey []byte
	Audit           *slog.Logger
	Metrics         Recorder
	Transport       http.RoundTripper
}

// Handler は MCP の入口である。
type Handler struct {
	options     Options
	path        string
	metadataURL string
	metadata    []byte
	proxy       *httputil.ReverseProxy
	// transport は上流への通信で、本人の接続を使う上流では資格情報を付ける。
	transport http.RoundTripper
}

// NewHandler はハンドラーを組み立てる。
func NewHandler(options Options) (*Handler, error) {
	if options.Tokens == nil {
		return nil, errors.New("proxy_http: Tokens is required")
	}
	if options.Limits == nil {
		return nil, errors.New("proxy_http: Limits is required")
	}
	if len(options.REST) != 0 {
		oauth, exchange := options.UpstreamOAuth != nil, options.Downstream != nil
		if options.EnvoyExtAuthz || oauth == exchange || (exchange && options.RESTExchange == nil) {
			return nil, errors.New("proxy_http: REST requires proxy mode and exactly one complete upstream authentication method")
		}
	}
	path := options.Resource.EscapedPath()
	if path == "" {
		path = "/"
	}
	metadata, err := json.Marshal(map[string]any{
		"resource": options.Resource.String(), "authorization_servers": []string{options.AuthorizationServer},
		"scopes_supported": append([]string{}, options.Scopes...),
	})
	if err != nil {
		return nil, err
	}
	base := url.URL{Scheme: options.Resource.Scheme, Host: options.Resource.Host, Path: metadataPath}
	if path != "/" {
		base.Path += options.Resource.Path
	}
	h := &Handler{options: options, path: path, metadataURL: base.String(), metadata: metadata}
	if options.UpstreamOAuth != nil {
		options.Transport = connectionTransport{forward: options.UpstreamOAuth}
	}
	h.transport = options.Transport
	h.proxy = &httputil.ReverseProxy{
		Rewrite:        h.rewrite,
		Transport:      options.Transport,
		FlushInterval:  -1,
		ModifyResponse: h.modifyResponse,
		ErrorHandler:   h.upstreamFailed,
		ErrorLog:       slog.NewLogLogger(options.Audit.Handler(), slog.LevelWarn),
	}
	return h, nil
}

type requestRecord struct {
	// filterTools は tools/list の応答を usableScopes で呼び出せるものに絞ることを表す (REQ-MCPGATEWAY-015)。
	filterTools bool
	// legacy は従来のバージョンの tools/list を表し、上流の 404 をセッションの終わりとして伝える (REQ-MCPGATEWAY-042)。
	legacy                                              bool
	usableScopes                                        []string
	correlationID, method, methodLabel, tool, toolLabel string
	operation                                           mcpgatewaydomain.Operation
	outcome, evaluationRequestID                        string
	reasons                                             []string
	downstream                                          exchange_http.Credential
	approval                                            *approval_http.ApprovedOperationUse
	// exceededLimit は拒否の原因になった上限で、監査ログに by と窓だけを載せる (REQ-MCPGATEWAY-021)。
	exceededLimit *rules.Limit
	// pendingApprovalID は、InputRequiredResult で利用者へ示した承認リクエストである。
	pendingApprovalID string
	rpcID             json.RawMessage
	proxyFailed       bool
	principal         mcpgatewaydomain.Principal
	// aggregatedUpstream は、集約の公開 URL への呼び出しを渡した上流の公開パスである。
	aggregatedUpstream string
	rest               *mcp.RESTRequest
}

type recordKey struct{}

// ServeHTTP は REQ-MCPGATEWAY-002 から 006 を編成する。転送は評価の許可の後の一か所だけにある。
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == metadataPath || r.URL.Path == metadataPath+h.path {
		// Envoy は判定の 200 を許可と読むので、判定の呼び出しへメタデータを返すと要求が上流へ届く。
		if h.options.EnvoyExtAuthz && r.Header.Get(envoyPartialBodyHeader) != "" {
			http.NotFound(w, r)
			return
		}
		h.serveMetadata(w, r)
		return
	}
	record := &requestRecord{correlationID: newCorrelationID(), outcome: outcomeInvalid}
	w.Header().Set("X-Request-ID", record.correlationID)
	// 転送の途中で接続が切れると ReverseProxy は panic で中断するので、記録は defer に置く。
	defer h.finish(context.WithoutCancel(r.Context()), record)
	h.enforce(w, r.WithContext(context.WithValue(r.Context(), recordKey{}, record)), record)
}

func (h *Handler) enforce(w http.ResponseWriter, r *http.Request, record *requestRecord) {
	if len(h.options.REST) != 0 {
		ctx, cancel := context.WithTimeout(r.Context(), restTimeout)
		defer cancel()
		r = r.WithContext(ctx)
	}
	// ext_authz はクエリを除けないので、判定していない値を上流へ渡さないよう拒否する。
	if r.URL.EscapedPath() != h.path || (h.options.EnvoyExtAuthz && r.URL.RawQuery != "") {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && !slices.Contains(h.options.AllowedOrigins, origin) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !acceptableContent(r.Header) {
		http.Error(w, "unsupported media type", http.StatusUnsupportedMediaType)
		return
	}
	// 断片を判定すると、読んでいない後続が上流へ届く。
	if h.options.EnvoyExtAuthz && r.Header.Get(envoyPartialBodyHeader) != "false" {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}
	scheme, token, ok := presentedToken(r.Header)
	if !ok {
		record.outcome = outcomeUnauthenticated
		h.challenge(w, nil, "")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.options.MaxBodyBytes))
	if err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "request body could not be read", http.StatusBadRequest)
		return
	}
	message, violation := mcpgatewaydomain.Inspect(r.Header.Values, body)
	if violation != nil {
		writeViolation(w, violation)
		return
	}
	record.method = message.Method
	record.rpcID = message.ID
	record.tool = truncateRunes(message.ToolName, maxLoggedValue)
	if message.Method == mcpgatewaydomain.MethodToolsCall {
		if member, tool, ok := h.aggregatedMember(message.ToolName); ok {
			h.enforceAggregated(w, r, record, member, tool, message, body)
			return
		}
	}
	evaluation := mcpgatewaydomain.Decide(message)
	if message.Method == mcpgatewaydomain.MethodToolsCall {
		record.toolLabel = mcpgatewaydomain.UnmappedTool
		if h.options.Rules.Has(message.ToolName) {
			record.toolLabel = message.ToolName
		}
	}
	record.operation = evaluation.Operation
	switch evaluation.Kind {
	case mcpgatewaydomain.MethodNotFound:
		record.reasons = []string{evaluation.Reason}
		// 従来のクライアントは 404 をセッションの終わりと読む。Envoy は 200 を許可と読むので、404 を保つ。
		if message.Legacy && !h.options.EnvoyExtAuthz {
			if message.Notification() {
				w.WriteHeader(http.StatusAccepted)
				return
			}
			writeError(w, http.StatusOK, message.ID, mcpgatewaydomain.CodeMethodNotFound, "method not found", nil)
			return
		}
		writeError(w, http.StatusNotFound, message.ID, mcpgatewaydomain.CodeMethodNotFound, "method not found", nil)
		return
	case mcpgatewaydomain.DenyWithoutEvaluation:
		record.methodLabel, record.outcome, record.reasons = message.Method, outcomeDenied, []string{evaluation.Reason}
		writeError(w, http.StatusForbidden, message.ID, codeForbidden, "forbidden", nil)
		return
	}
	record.methodLabel = message.Method
	proof := r.Header.Values("DPoP")
	if len(proof) > 1 || (len(proof) == 1 && strings.Contains(proof[0], ",")) {
		record.outcome = outcomeUnauthenticated
		h.challenge(w, message.ID, `error="invalid_token"`)
		return
	}
	presentedProof := ""
	if len(proof) == 1 {
		presentedProof = proof[0]
	}
	verified, err := h.options.Tokens.Verify(r.Context(), scheme, token, presentedProof)
	switch {
	case errors.Is(err, verification_http.ErrUnavailable):
		record.outcome, record.reasons = outcomeUnavailable, []string{"token_verification_unavailable"}
		h.options.Audit.LogAttrs(r.Context(), slog.LevelWarn, "token verification unavailable",
			slog.String("correlation_id", record.correlationID), slog.String("error", err.Error()))
		writeError(w, http.StatusServiceUnavailable, message.ID, codeUnavailable, "authorization is unavailable", nil)
		return
	case err != nil:
		record.outcome, record.reasons = outcomeUnauthenticated, []string{"token_rejected"}
		h.challenge(w, message.ID, `error="invalid_token"`)
		return
	}
	record.principal = verified.Principal
	if h.options.Admission != nil {
		release, refusal, retryAfter := h.options.Admission.Admit(time.Now())
		if refusal != mcpgatewaydomain.Admitted {
			h.refuseAdmission(w, record, message, refusal, retryAfter)
			return
		}
		defer release()
	}
	if len(h.options.REST) != 0 && !h.prepareREST(w, record, message) {
		return
	}
	if len(h.options.Members) != 0 && h.refuseAggregated(w, message) {
		return
	}
	// ツールは規則の決めるスコープのすべてを、ほかの方法は登録のスコープのどれかを求める (REQ-MCPGATEWAY-019)。
	held := len(h.options.Scopes) == 0 || slices.ContainsFunc(h.options.Scopes, func(scope string) bool { return slices.Contains(verified.Scopes, scope) })
	if message.Method == mcpgatewaydomain.MethodToolsCall {
		held = h.options.Rules.Permits(message.ToolName, h.options.Scopes, verified.Scopes)
	}
	if !held {
		record.outcome, record.reasons = outcomeDenied, []string{"insufficient_scope"}
		h.insufficientScope(w, message, h.requiredScopes(message))
		return
	}
	started := time.Now()
	in := approval_http.Request{
		CorrelationID: record.correlationID, Resource: h.options.Resource.String(), Token: token, Operation: evaluation.Operation,
		HTU: h.options.Resource.String(),
	}
	ruleOutcome := rules.Allow
	if message.Method == mcpgatewaydomain.MethodToolsCall {
		parameters, err := json.Marshal(message.Arguments)
		if err != nil {
			record.outcome = outcomeDenied
			writeError(w, http.StatusForbidden, message.ID, codeForbidden, "forbidden", nil)
			return
		}
		if message.Arguments == nil {
			parameters = []byte("{}")
		}
		if len(parameters) > 64<<10 {
			record.outcome, record.reasons = outcomeDenied, []string{"operation_parameters_too_large"}
			writeError(w, http.StatusForbidden, message.ID, codeForbidden, "forbidden", nil)
			return
		}
		// 要求ごとに別の鍵を使う。同じ承認の再送も並行要求も、最初の使用と同じ組にはしない。
		in.OperationKey = newCorrelationID()
		in.OperationParameters = string(parameters)
		// 規則は Gateway が現在時刻と操作の引数で判定する (REQ-MCPGATEWAY-017)。
		ruleOutcome = h.options.Rules.Evaluate(message.ToolName, in.OperationParameters, time.Now()).Outcome
		in.RequiredScopes = h.requiredScopes(message)
	}
	if len(proof) == 1 {
		in.DPoPProof = proof[0]
	}
	if ruleOutcome != rules.RequireApproval {
		h.forwardLocally(w, r, record, message, ruleOutcome, in.Token, verified, body)
		return
	}
	if h.options.Approver == nil || h.options.Downstream != nil {
		record.outcome, record.reasons = outcomeDenied, []string{"approval_unavailable"}
		writeError(w, http.StatusForbidden, message.ID, codeForbidden, "forbidden", nil)
		return
	}
	// Envoy は 200 を許可と読むので、InputRequiredResult を返せる proxy だけが承認へ導く。
	guidesApproval := message.Method == mcpgatewaydomain.MethodToolsCall && !h.options.EnvoyExtAuthz
	if guidesApproval {
		reference, ours, refusal := h.approvalReference(message, time.Now())
		if refusal != "" {
			record.outcome, record.reasons = outcomeDenied, []string{refusal}
			writeError(w, http.StatusForbidden, message.ID, codeForbidden, "forbidden", nil)
			return
		}
		if ours {
			// 上流は自分の発行していない状態を受け取らない。評価の前に除き、除けない要求で承認を消費させない。
			stripped, err := withoutApprovalRetry(body)
			if err != nil {
				record.outcome, record.reasons = outcomeInvalid, []string{"request_state_unremovable"}
				writeError(w, http.StatusBadRequest, message.ID, mcpgatewaydomain.CodeInvalidRequest, "the request could not be forwarded", nil)
				return
			}
			body = stripped
		}
		in.ApprovalStart, in.ApprovalRequestID = message.ElicitationURL, reference
	}
	result, err := h.options.Approver.Approve(r.Context(), in)
	h.options.Metrics.Evaluation(time.Since(started))
	record.evaluationRequestID = result.RequestID
	if err != nil || !result.Available || (result.Permitted && result.ApprovedOperation == nil) {
		record.outcome = outcomeUnavailable
		if err != nil {
			record.reasons = []string{"evaluation_failed"}
			h.options.Audit.LogAttrs(r.Context(), slog.LevelWarn, "evaluation failed",
				slog.String("correlation_id", record.correlationID), slog.String("error", err.Error()))
		}
		if result.RetryAfter != "" {
			w.Header().Set("Retry-After", result.RetryAfter)
		}
		writeError(w, http.StatusServiceUnavailable, message.ID, codeUnavailable, "authorization is unavailable", nil)
		return
	}
	record.reasons = result.Reasons
	if result.Permitted {
		record.approval = result.ApprovedOperation
	}
	if slices.Contains(result.Reasons, "approval_already_used") || (result.ApprovedOperation != nil && result.ApprovedOperation.Replayed) {
		record.outcome, record.reasons = outcomeDenied, []string{"approval_already_used"}
		writeError(w, http.StatusForbidden, message.ID, codeApprovalUsed, "approval was already attempted; check the operation outcome", nil)
		return
	}
	if !result.Permitted && guidesApproval && message.ElicitationURL && result.ApprovalRequest != nil {
		h.requireApproval(w, record, message, result.ApprovalRequest)
		return
	}
	if !result.Permitted {
		if slices.Contains(result.Reasons, "token_rejected") || slices.Contains(result.Reasons, "sender_proof_invalid") {
			record.outcome = outcomeUnauthenticated
			h.challenge(w, message.ID, `error="invalid_token"`)
			return
		}
		record.outcome = outcomeDenied
		if slices.Contains(result.Reasons, "insufficient_scope") {
			h.insufficientScope(w, message, h.requiredScopes(message))
			return
		}
		if result.Remediation != nil {
			h.remediate(w, message.ID, result.Remediation)
			return
		}
		writeError(w, http.StatusForbidden, message.ID, codeForbidden, "forbidden", nil)
		return
	}
	if h.limitExceeded(w, record, message, verified) {
		return
	}
	if h.options.EnvoyExtAuthz {
		h.permitEnvoy(w, record)
		return
	}
	h.forward(w, r, record, body)
}

func (h *Handler) refuseAdmission(w http.ResponseWriter, record *requestRecord, message mcpgatewaydomain.Message, refusal mcpgatewaydomain.Refusal, retryAfterSeconds int) {
	record.reasons = []string{string(refusal)}
	if refusal == mcpgatewaydomain.RefusedGatewayBusy {
		record.outcome = outcomeUnavailable
		writeError(w, http.StatusServiceUnavailable, message.ID, codeUnavailable, "the gateway is busy", nil)
		return
	}
	record.outcome = outcomeDenied
	if retryAfterSeconds > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds))
	}
	writeError(w, http.StatusTooManyRequests, message.ID, codeForbidden, "too many requests", nil)
}

// forwardLocally は人の承認を要しない操作を手元で判定し、必要なら上流のトークンを交換する。
func (h *Handler) forwardLocally(w http.ResponseWriter, r *http.Request, record *requestRecord, message mcpgatewaydomain.Message, ruleOutcome rules.Outcome, token string, verified verification_http.Verified, body []byte) {
	if ruleOutcome != rules.Allow {
		record.outcome, record.reasons = outcomeDenied, []string{"gateway_rule_" + string(ruleOutcome)}
		writeError(w, http.StatusForbidden, message.ID, codeForbidden, "forbidden", nil)
		return
	}
	if h.limitExceeded(w, record, message, verified) {
		return
	}
	if h.options.EnvoyExtAuthz {
		h.permitEnvoy(w, record)
		return
	}
	if message.Method == mcp.MethodToolsList {
		record.usableScopes, record.filterTools, record.legacy = verified.Scopes, true, message.Legacy
	}
	if (len(h.options.REST) != 0 || len(h.options.Members) != 0) && message.Method != mcp.MethodToolsCall {
		h.serveLocal(w, r, record, message, verified.Scopes, body)
		return
	}
	if h.options.Downstream != nil && !h.obtainDownstream(r.Context(), record, token) {
		writeError(w, http.StatusServiceUnavailable, message.ID, codeUnavailable, "authorization is unavailable", nil)
		return
	}
	h.forward(w, r, record, body)
}

// limitExceeded は、許可した tools/call を上限で数え、超えたら 403 で拒否して真を返す (REQ-MCPGATEWAY-021)。
// 不許可の呼び出しはここへ届かないので数えない。承認の使用を許可された呼び出しが超えても、承認は戻さない。
func (h *Handler) limitExceeded(w http.ResponseWriter, record *requestRecord, message mcpgatewaydomain.Message, verified verification_http.Verified) bool {
	if message.Method != mcpgatewaydomain.MethodToolsCall {
		return false
	}
	limit, exceeded := h.options.Limits.Exceeded(message.ToolName, h.options.Rules.Limits(message.ToolName), verified.Principal.LimitSubject(), time.Now())
	if !exceeded {
		return false
	}
	record.outcome, record.reasons, record.exceededLimit = outcomeDenied, []string{"limit_exceeded"}, &limit
	writeError(w, http.StatusForbidden, message.ID, codeForbidden, "forbidden", nil)
	return true
}

func (h *Handler) permitEnvoy(w http.ResponseWriter, record *requestRecord) {
	record.outcome = outcomePermitted
	w.Header().Set(envoyHeadersToRemove, credentialHeadersToStrip)
	w.WriteHeader(http.StatusOK)
}

// forward は検査した本文を上流へ一回だけ送る。
func (h *Handler) forward(w http.ResponseWriter, r *http.Request, record *requestRecord, body []byte) {
	record.outcome = outcomeForwarded
	if record.approval != nil {
		// 応答の途中で ReverseProxy が接続を切って中断した場合も、結果不明として監査へ残す。
		record.outcome = outcomeApprovalUnknown
	}
	if record.rest != nil {
		h.forwardREST(w, r, record)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	h.proxy.ServeHTTP(w, r)
	if !record.proxyFailed {
		record.outcome = outcomeForwarded
	}
}

// obtainDownstream は下流の資格情報を得る。得られなければ転送しない。
func (h *Handler) obtainDownstream(ctx context.Context, record *requestRecord, token string) bool {
	var credential exchange_http.Credential
	var err error
	if record.rest != nil {
		credential, err = h.options.RESTExchange(ctx, token, record.correlationID, record.rest.Method, record.rest.URL)
	} else {
		credential, err = h.options.Downstream.Exchange(ctx, token, record.correlationID)
	}
	if err == nil {
		record.downstream = credential
		return true
	}
	h.options.Audit.LogAttrs(ctx, slog.LevelWarn, "token exchange failed",
		slog.String("correlation_id", record.correlationID), slog.String("error", err.Error()))
	record.outcome, record.reasons = outcomeUnavailable, []string{"token_exchange_failed"}
	return false
}

func (h *Handler) serveMetadata(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(h.metadata)
}

func (h *Handler) rewrite(request *httputil.ProxyRequest) {
	target := *h.options.Upstream
	request.Out.URL = &target
	request.Out.Host = target.Host
	request.Out.Header.Del("Authorization")
	request.Out.Header.Del("DPoP")
	request.Out.Header.Del("Cookie")
	if record, ok := request.In.Context().Value(recordKey{}).(*requestRecord); ok {
		request.Out.Header.Set("X-Request-ID", record.correlationID)
		if record.downstream.Token != "" {
			request.Out.Header.Set("Authorization", "DPoP "+record.downstream.Token)
			request.Out.Header.Set("DPoP", record.downstream.Proof)
		}
	}
}

// modifyResponse は相関 ID を保ち、必要な場合だけツール一覧を検査して差し替える。
func (h *Handler) modifyResponse(response *http.Response) error {
	if h.options.UpstreamOAuth != nil {
		for name := range response.Header {
			switch http.CanonicalHeaderKey(name) {
			case "Content-Type", "Mcp-Session-Id", "Mcp-Protocol-Version", "Content-Length":
			default:
				response.Header.Del(name)
			}
		}
		response.Header.Set("Cache-Control", "no-store")
	}
	if record, ok := response.Request.Context().Value(recordKey{}).(*requestRecord); ok {
		response.Header.Set("X-Request-ID", record.correlationID)
		if record.filterTools && record.legacy && response.StatusCode == http.StatusNotFound {
			_ = response.Body.Close()
			response.Body, response.ContentLength, response.TransferEncoding = http.NoBody, 0, nil
			response.Header.Del("Content-Type")
			response.Header.Set("Content-Length", "0")
			response.Header.Set("Cache-Control", "no-store")
			return nil
		}
		if record.filterTools {
			keep := func(name string) bool { return h.options.Rules.Permits(name, h.options.Scopes, record.usableScopes) }
			return mcp.FilterToolsListResponse(response, record.rpcID, keep)
		}
	}
	return nil
}

func (h *Handler) upstreamFailed(w http.ResponseWriter, r *http.Request, err error) {
	if record, ok := r.Context().Value(recordKey{}).(*requestRecord); ok {
		record.proxyFailed = true
		if h.options.UpstreamOAuth != nil && h.connectionFailure(w, record, err) {
			return
		}
		record.outcome = outcomeUpstreamFailed
		h.options.Audit.LogAttrs(r.Context(), slog.LevelWarn, "upstream failed",
			slog.String("correlation_id", record.correlationID), slog.String("error", err.Error()))
		if record.approval != nil {
			record.outcome = outcomeApprovalUnknown
			writeError(w, http.StatusBadGateway, record.rpcID, codeApprovalOutcomeUnknown, "approved operation outcome is unknown; check the outcome before requesting a new approval", nil)
			return
		}
	}
	writeError(w, http.StatusBadGateway, nil, codeUpstreamFailed, "the MCP server is unavailable", nil)
}

type connectionTransport struct {
	forward func(context.Context, mcpgatewaydomain.Principal, *http.Request) (*http.Response, error)
}

func (t connectionTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	record, ok := request.Context().Value(recordKey{}).(*requestRecord)
	if !ok {
		return nil, selfhost.ErrAccessDenied
	}
	response, err := t.forward(request.Context(), record.principal, request)
	if response != nil {
		response.Request = request
	}
	return response, err
}

func (h *Handler) connectionFailure(w http.ResponseWriter, record *requestRecord, err error) bool {
	var reason string
	switch {
	case errors.Is(err, selfhost.ErrConnectionRequired):
		reason = "connection_required"
	case errors.Is(err, selfhost.ErrReauthorizationRequired):
		reason = "reauthorization_required"
	case errors.Is(err, selfhost.ErrUpstreamCredentialsRejected):
		reason = "upstream_credentials_rejected"
	case errors.Is(err, selfhost.ErrAccessDenied):
		record.outcome = outcomeDenied
		writeError(w, http.StatusForbidden, record.rpcID, codeForbidden, "forbidden", nil)
		return true
	case errors.Is(err, selfhost.ErrUnavailable):
		record.outcome = outcomeUnavailable
		writeError(w, http.StatusServiceUnavailable, record.rpcID, codeUnavailable, "authorization is unavailable", nil)
		return true
	default:
		return false
	}
	record.outcome = outcomeDenied
	record.reasons = []string{reason}
	w.Header().Set("Cache-Control", "no-store")
	writeError(w, http.StatusForbidden, record.rpcID, codeForbidden, "upstream connection requires attention", &errorData{UpstreamConnection: &connectionRemediation{Reason: reason, ConnectorID: h.options.ConnectorID, URI: h.options.ConnectionURL}})
	return true
}

// insufficientScope は、求めるスコープを scope に載せた 403 を返す (REQ-MCPGATEWAY-019)。
func (h *Handler) insufficientScope(w http.ResponseWriter, message mcpgatewaydomain.Message, required []string) {
	w.Header().Set("WWW-Authenticate", fmt.Sprintf("Bearer error=\"insufficient_scope\", scope=%q, resource_metadata=%q", strings.Join(required, " "), h.metadataURL))
	writeError(w, http.StatusForbidden, message.ID, codeForbidden, "insufficient_scope", nil)
}

// requiredScopes は要求が求めるスコープである。ツールは規則で決まり、ほかの方法は登録のどのスコープでもよいので、
// 登録のすべてを示してクライアントに選ばせる。
func (h *Handler) requiredScopes(message mcpgatewaydomain.Message) []string {
	if message.Method == mcpgatewaydomain.MethodToolsCall {
		return h.options.Rules.RequiredScopes(message.ToolName, h.options.Scopes)
	}
	return h.options.Scopes
}

func (h *Handler) challenge(w http.ResponseWriter, id json.RawMessage, parameter string) {
	value := fmt.Sprintf("Bearer resource_metadata=%q", h.metadataURL)
	if parameter != "" {
		value = "Bearer " + parameter + fmt.Sprintf(", resource_metadata=%q", h.metadataURL)
	}
	w.Header().Set("WWW-Authenticate", value)
	writeError(w, http.StatusUnauthorized, id, codeUnauthenticated, "unauthenticated", nil)
}

// maxRemediationHeaderBytes は符号化した authorization_remediation をヘッダーに載せる上限である。
// fields は最大 64 KiB で、HTTP のヘッダーの一般的な上限を超え得る。
const maxRemediationHeaderBytes = 8 << 10

// remediate は draft-ietf-oauth-rar-metadata-remediation-00 のチャレンジで、承認に求める明細を返す。
// 草案の 401 ではなく 403 にする。MCP では 401 が認可のやり直しを意味するためである (REQ-MCPGATEWAY-003)。
func (h *Handler) remediate(w http.ResponseWriter, id, remediation json.RawMessage) {
	value := `Bearer error="insufficient_authorization"`
	if encoded := base64.RawURLEncoding.EncodeToString(remediation); len(encoded) <= maxRemediationHeaderBytes {
		value += fmt.Sprintf(", authorization_remediation=%q", encoded)
	}
	w.Header().Set("WWW-Authenticate", value+fmt.Sprintf(", resource_metadata=%q", h.metadataURL))
	writeError(w, http.StatusForbidden, id, codeForbidden, "approval is required", &errorData{AuthorizationRemediation: remediation})
}

// approvalReference は再送の requestState を読み、参照する承認リクエストを返す。ours はこのゲートウェイの
// 状態を運ぶ再送であることを、refusal は評価せずに拒否する理由を表す。期限を過ぎた状態は参照を持たない要求にする。
func (h *Handler) approvalReference(message mcpgatewaydomain.Message, now time.Time) (approvalRequestID string, ours bool, refusal string) {
	if !strings.HasPrefix(message.RequestState, mcpgatewaydomain.RequestStatePrefix) {
		return "", false, ""
	}
	if raw, answered := message.InputResponses[approvalInputKey]; answered {
		var response struct {
			Action string `json:"action"`
		}
		if json.Unmarshal(raw, &response) != nil || response.Action != "accept" {
			return "", true, "approval_declined"
		}
	}
	state, err := mcpgatewaydomain.OpenRequestState(h.options.RequestStateKey, h.options.Resource.String(), message.RequestState, now)
	if errors.Is(err, mcpgatewaydomain.ErrRequestStateExpired) {
		return "", true, ""
	}
	if err != nil {
		return "", true, "request_state_invalid"
	}
	digest, err := mcpgatewaydomain.OperationDigest(message.ToolName, message.Arguments)
	if err != nil || digest != state.OperationDigest {
		return "", true, "request_state_mismatch"
	}
	return state.ApprovalRequestID, true, ""
}

// requireApproval は MRTR の InputRequiredResult で、承認の URL を開くよう求める。状態には承認リクエストの
// 参照だけを封じ、許可は再送の評価が IdMagic で決める。
func (h *Handler) requireApproval(w http.ResponseWriter, record *requestRecord, message mcpgatewaydomain.Message, approval *approval_http.ApprovalRequest) {
	digest, err := mcpgatewaydomain.OperationDigest(message.ToolName, message.Arguments)
	if err == nil {
		var sealed string
		sealed, err = mcpgatewaydomain.SealRequestState(h.options.RequestStateKey, h.options.Resource.String(), mcpgatewaydomain.RequestState{
			ApprovalRequestID: approval.ID, OperationDigest: digest, ExpiresAt: approval.ExpiresAt,
		}, rand.Reader)
		if err == nil {
			record.outcome, record.pendingApprovalID = outcomeInputRequired, approval.ID
			writeInputRequired(w, message.ID, approval.URI, sealed)
			return
		}
	}
	record.outcome, record.reasons = outcomeUnavailable, []string{"request_state_unavailable"}
	writeError(w, http.StatusServiceUnavailable, message.ID, codeUnavailable, "authorization is unavailable", nil)
}

func writeInputRequired(w http.ResponseWriter, id json.RawMessage, uri, state string) {
	type elicitation struct {
		Mode    string `json:"mode"`
		Message string `json:"message"`
		URL     string `json:"url"`
	}
	type inputRequest struct {
		Method string      `json:"method"`
		Params elicitation `json:"params"`
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Result  any             `json:"result"`
	}{JSONRPC: "2.0", ID: id, Result: struct {
		ResultType    string                  `json:"resultType"`
		InputRequests map[string]inputRequest `json:"inputRequests"`
		RequestState  string                  `json:"requestState"`
	}{
		ResultType: "input_required", RequestState: state,
		InputRequests: map[string]inputRequest{approvalInputKey: {Method: "elicitation/create", Params: elicitation{
			Mode: "url", URL: uri,
			Message: "This operation needs your approval. Open the link, sign in, and approve it, then return here to continue.",
		}}},
	}}); err != nil {
		// ヘッダーを送った後なので、応答を変えられない。
		return
	}
}

// withoutApprovalRetry は params.requestState と params.inputResponses の承認の項目を除く。ほかの項目は値を変えない。
func withoutApprovalRetry(body []byte) ([]byte, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	var params map[string]json.RawMessage
	if err := json.Unmarshal(envelope["params"], &params); err != nil {
		return nil, err
	}
	delete(params, "requestState")
	if raw, ok := params["inputResponses"]; ok {
		var responses map[string]json.RawMessage
		if err := json.Unmarshal(raw, &responses); err != nil {
			return nil, err
		}
		delete(responses, approvalInputKey)
		delete(params, "inputResponses")
		if len(responses) > 0 {
			remaining, err := json.Marshal(responses)
			if err != nil {
				return nil, err
			}
			params["inputResponses"] = remaining
		}
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	envelope["params"] = encoded
	return json.Marshal(envelope)
}

func (h *Handler) finish(ctx context.Context, record *requestRecord) {
	h.options.Metrics.Request(record.methodLabel, record.toolLabel, record.outcome)
	attributes := []slog.Attr{
		slog.String("kind", "mcp_gateway_request"),
		slog.String("correlation_id", record.correlationID),
		slog.String("method", truncateRunes(record.method, maxLoggedValue)),
		slog.String("tool", record.tool),
		slog.String("resource_type", record.operation.ResourceType),
		slog.String("relation", record.operation.Relation),
		slog.String("resource_id", truncateRunes(record.operation.ResourceID, maxLoggedValue)),
		slog.String("outcome", record.outcome),
		slog.Any("reasons", record.reasons),
		slog.String("evaluation_request_id", record.evaluationRequestID),
	}
	if h.options.Tenant != "" {
		attributes = append(attributes, slog.String("tenant", h.options.Tenant), slog.String("public_path", h.options.PublicPath))
	}
	if record.aggregatedUpstream != "" {
		attributes = append(attributes, slog.String("aggregated_upstream", record.aggregatedUpstream))
	}
	if approval := record.approval; approval != nil {
		attributes = append(attributes, slog.String("approval_request_id", approval.ApprovalRequestID), slog.String("operation_digest", approval.OperationDigest))
	} else if record.pendingApprovalID != "" {
		attributes = append(attributes, slog.String("approval_request_id", record.pendingApprovalID))
	}
	if limit := record.exceededLimit; limit != nil {
		// 単位の値は識別子なので載せず、どの上限かだけを示す。
		attributes = append(attributes, slog.Any("exceeded_limit_by", rules.CanonicalLimit(*limit).By), slog.Int("exceeded_limit_window_seconds", limit.WindowSeconds))
	}
	h.options.Audit.LogAttrs(ctx, slog.LevelInfo, "mcp gateway request", attributes...)
}

// acceptableContent は JSON の平文だけを受ける。圧縮された本文は解釈と転送の間で読み替えの余地を作る。
func acceptableContent(headers http.Header) bool {
	mediaType, _, err := mime.ParseMediaType(headers.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return false
	}
	encodings := headers.Values("Content-Encoding")
	return len(encodings) == 0 || (len(encodings) == 1 && strings.EqualFold(encodings[0], "identity"))
}

// presentedToken はトークンを解析せずに取り出す。Envoy は重複したヘッダーをカンマで連結するので、カンマは複数の値を表す。
func presentedToken(headers http.Header) (string, string, bool) {
	values := headers.Values("Authorization")
	if len(values) != 1 {
		return "", "", false
	}
	scheme, token, found := strings.Cut(values[0], " ")
	if !found || token == "" || strings.Contains(token, ",") || (!strings.EqualFold(scheme, "Bearer") && !strings.EqualFold(scheme, "DPoP")) {
		return "", "", false
	}
	return scheme, token, true
}

type errorData struct {
	Supported []string `json:"supported,omitempty"`
	// AuthorizationRemediation は承認に求める明細で、HTTP のヘッダーを読めない MCP クライアントにも渡す。
	AuthorizationRemediation json.RawMessage        `json:"authorization_remediation,omitempty"`
	UpstreamConnection       *connectionRemediation `json:"upstream_connection,omitempty"`
}

type connectionRemediation struct {
	Reason      string `json:"reason"`
	ConnectorID string `json:"connector_id"`
	URI         string `json:"uri"`
}

type errorBody struct {
	Code    int        `json:"code"`
	Message string     `json:"message"`
	Data    *errorData `json:"data,omitempty"`
}

type errorEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Error   errorBody       `json:"error"`
}

func writeViolation(w http.ResponseWriter, violation *mcpgatewaydomain.Violation) {
	var data *errorData
	if violation.UnsupportedVersionError {
		data = &errorData{Supported: mcpgatewaydomain.SupportedVersions()}
	}
	writeError(w, http.StatusBadRequest, violation.ID, violation.Code, violation.Message, data)
}

func writeError(w http.ResponseWriter, status int, id json.RawMessage, code int, message string, data *errorData) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	envelope := errorEnvelope{JSONRPC: "2.0", ID: id, Error: errorBody{Code: code, Message: message, Data: data}}
	if err := json.NewEncoder(w).Encode(envelope); err != nil {
		return
	}
}

func truncateRunes(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return string([]rune(value)[:limit])
}

func newCorrelationID() string {
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	return hex.EncodeToString(raw[:])
}
