// 承認の API の判定 (REQ-OAUTH2-062、REQ-OAUTH2-063)。
package usecases

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	approvaldomain "github.com/ambi/idmagic/backend/oauth2/internal/approval/domain"
	approvalports "github.com/ambi/idmagic/backend/oauth2/internal/approval/ports"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	notificationports "github.com/ambi/idmagic/backend/shared/notification/ports"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// ErrResourceServerNotRegistered は、認証したクライアントを登録した有効な MCP サーバーがないことを表す。
var ErrResourceServerNotRegistered = errors.New("no active resource server is bound to the client")

// ErrResourceAccessNotConfigured は、必須の依存を配線していない組み立てを表す。
var ErrResourceAccessNotConfigured = errors.New("resource access evaluation is not configured")

// ErrOperationKeyRequired は、承認した操作の評価に operation_key がないことを表す。
var ErrOperationKeyRequired = errors.New("operation_key is required")

// ResourceAccessDeps は評価の境界である。Tokens は失効の判定まで済ませた結果を返す。
type ResourceAccessDeps struct {
	Servers   oauthports.McpResourceServerRepository
	Tokens    oauthports.TokenIntrospector
	Clients   oauthports.OAuth2ClientRepository
	Relations accessports.RelationChecker
	Replay    oauthports.DpopReplayStore
	// Approvals は承認した操作の照合と使用権に使う。未配線で評価しない。
	Approvals approvalports.ApprovalRequestStore
	// Recipients と Notifier は評価が起票した承認を本人へ知らせる。ApprovalURL はアカウントポータルの
	// 承認の画面で、起票を求める評価に必須である (REQ-OAUTH2-093)。
	Recipients  ApprovalRecipients
	Notifier    notificationports.Notifier
	ApprovalURL string
	Emit        func(spec.DomainEvent)
}

// ResourceAccessRequest は 1 回の評価の入力である。ClientID は認証済みの値で、主体と行為者は
// 受け取らない。
type ResourceAccessRequest struct {
	TenantID string
	ClientID string
	// Resource は要求を受けた MCP サーバーの resource である。登録の client_id が ClientID と一致するものだけを評価する。
	Resource              string
	Token                 string
	ResourceType          string
	ResourceID            string
	Relation              string
	DPoPProof             string
	HTM                   string
	HTU                   string
	CertificateThumbprint string
	OperationKey          string
	OperationParameters   string
	// RequiredScopes は要求がツールに求めた必要なスコープである。空なら登録したすべてのスコープを求める (REQ-OAUTH2-083)。
	RequiredScopes []string
	// RequestID は応答の X-Request-ID と同じ値で、監査イベントの相関に使う。
	RequestID string
	// ApprovalStart は、承認が足りないときに承認リクエストを起票させる。ApprovalRequestID は、
	// この入口の起票で作った承認リクエストを、トークンを差し替えずに参照する (REQ-OAUTH2-093)。
	ApprovalStart     bool
	ApprovalRequestID string
}

// ApprovedOperationUse は、許可した承認済みの操作をリソースサーバーの結果と結ぶ相関である。
type ApprovedOperationUse struct {
	ApprovalRequestID string
	OperationDigest   string
	Replayed          bool
}

// ResourceAccessDecision は評価の結果である。トークンのクレームを持たない。
type ResourceAccessDecision struct {
	Permitted         bool
	Reasons           []string
	ApprovedOperation *ApprovedOperationUse
	// Remediation は承認がないか使えないことで拒否したときだけ持つ、承認に求める明細である。
	// 要求と登録の写しであり、トークンのクレームを含まない (REQ-OAUTH2-065)。
	Remediation []spec.AuthorizationDetail
	// StartedApproval は理由が approval_pending のときだけ持つ、起票したか参照した承認リクエストである。
	StartedApproval *StartedApproval
}

// EvaluateResourceAccess は登録、トークン、提示の証明、割当、承認の論理積で許可する。
// error は評価不能を表し、呼び出し側はこれを許可へ退避してはならない。
func EvaluateResourceAccess(ctx context.Context, deps ResourceAccessDeps, in ResourceAccessRequest, now time.Time) (ResourceAccessDecision, error) {
	if deps.Servers == nil || deps.Tokens == nil || deps.Relations == nil || deps.Approvals == nil {
		return ResourceAccessDecision{}, ErrResourceAccessNotConfigured
	}
	server, err := deps.Servers.FindByResource(ctx, in.TenantID, in.Resource)
	if err != nil {
		return ResourceAccessDecision{}, err
	}
	if server == nil || !server.AcceptsClient(in.ClientID) {
		return ResourceAccessDecision{}, ErrResourceServerNotRegistered
	}
	decision, audit, err := evaluateForServer(ctx, deps, server, in, now)
	if err != nil {
		return ResourceAccessDecision{}, err
	}
	if deps.Emit != nil {
		event := &oauthdomain.ResourceAccessEvaluated{
			At: now, TenantID: in.TenantID, RSClientID: in.ClientID, ResourceServerID: server.ID,
			TokenID: audit.tokenID, UserID: audit.userID, AgentID: audit.agentID, ActorChain: audit.actorChain, RequestID: in.RequestID,
			ExternalSubject: audit.externalSubject, WAGProviderID: audit.wagProviderID, WAGPolicyID: audit.wagPolicyID,
			ResourceType: in.ResourceType, Relation: in.Relation,
			Permitted: decision.Permitted, Reasons: decision.Reasons,
		}
		if use := decision.ApprovedOperation; use != nil {
			event.ApprovalRequestID, event.OperationDigest, event.Replayed = use.ApprovalRequestID, use.OperationDigest, use.Replayed
		}
		if started := decision.StartedApproval; started != nil {
			event.ApprovalRequestID = started.ID
		}
		deps.Emit(event)
	}
	return decision, nil
}

// evaluationAudit は判断を記録するための相関である。主体は、トークンと提示の証明が成り立つときだけ持つ。
// 成り立たないトークンの持ち主を記録すると、盗んだトークンの試行が本人の操作に見える (REQ-OAUTH2-062)。
type evaluationAudit struct {
	tokenID    string
	userID     string
	agentID    string
	actorChain []string
	// 以下は外部ワークロードの不透明な主体と、割当の主体にした発行ポリシー (REQ-OAUTH2-115)。
	externalSubject string
	wagProviderID   string
	wagPolicyID     string
}

func newEvaluationAudit(token *oauthports.IntrospectionResult, subject accessports.PrincipalRef, actors []accessports.PrincipalRef) evaluationAudit {
	audit := evaluationAudit{tokenID: token.JTI}
	switch subject.Type {
	case oauthdomain.PrincipalTypeAgent:
		audit.agentID = subject.ID
	case oauthdomain.PrincipalTypeWAGPolicy:
		audit.externalSubject, audit.wagProviderID, audit.wagPolicyID = token.Sub, token.WAG.ProviderID, token.WAG.PolicyID
	default:
		audit.userID = subject.ID
	}
	for _, actor := range actors {
		audit.actorChain = append(audit.actorChain, actor.ID)
	}
	if audit.agentID == "" && len(audit.actorChain) > 0 {
		audit.agentID = audit.actorChain[0]
	}
	return audit
}

func evaluateForServer(
	ctx context.Context, deps ResourceAccessDeps, server *oauthdomain.McpResourceServer, in ResourceAccessRequest, now time.Time,
) (ResourceAccessDecision, evaluationAudit, error) {
	registered := registeredOperation(in)
	// 評価できない操作も試行者を記録するためにトークンを確かめるが、理由は語り分けない。
	reasonFor := func(reason string) string {
		if !registered {
			return oauthdomain.ReasonOperationNotRegistered
		}
		return reason
	}
	token, err := deps.Tokens.IntrospectAccessToken(ctx, in.Token)
	if err != nil {
		return ResourceAccessDecision{}, evaluationAudit{}, err
	}
	if token == nil || !token.Active || !slices.Contains(token.Aud, server.Resource) {
		return denyResourceAccess(reasonFor(oauthdomain.ReasonTokenRejected)), evaluationAudit{}, nil
	}
	audit := evaluationAudit{tokenID: token.JTI}
	proved, err := senderProofHolds(ctx, deps, server, token, in, now)
	if err != nil {
		return ResourceAccessDecision{}, audit, err
	}
	if !proved {
		return denyResourceAccess(reasonFor(oauthdomain.ReasonSenderProofInvalid)), audit, nil
	}
	subject, actors, resolved, err := principalsFromToken(ctx, deps, in.TenantID, token)
	if err != nil {
		return ResourceAccessDecision{}, audit, err
	}
	if resolved {
		audit = newEvaluationAudit(token, subject, actors)
	}
	if !registered {
		return denyResourceAccess(oauthdomain.ReasonOperationNotRegistered), audit, nil
	}
	if !resolved {
		return denyResourceAccess(oauthdomain.ReasonPrincipalUnresolved), audit, nil
	}
	// 権限のない呼び出し元には、承認の要否も知らせない。
	reason, err := checkToolScopes(ctx, deps.Relations, server, in.RequiredScopes, subject, actors, strings.Fields(token.Scope))
	if err != nil {
		return ResourceAccessDecision{}, audit, err
	}
	if reason != "" {
		return denyResourceAccess(reason), audit, nil
	}
	approval, denied, err := findApproval(ctx, deps, server, token, subject, in, now)
	if err != nil {
		return ResourceAccessDecision{}, audit, err
	}
	if denied != nil {
		return *denied, audit, nil
	}
	// 使用権は最後に得る。ほかの理由で不許可の要求に承認を消費させない。
	use, reason, err := claimApprovedOperation(ctx, deps, approval, now)
	if err != nil {
		return ResourceAccessDecision{}, audit, err
	}
	if reason != "" {
		return denyApproval(server, in, reason), audit, nil
	}
	return ResourceAccessDecision{Permitted: true, ApprovedOperation: use}, audit, nil
}

// findApproval は、承認リクエストの識別子かトークンが示す承認を操作と照合する。使えなければ不許可の判断を返す。
func findApproval(
	ctx context.Context, deps ResourceAccessDeps, server *oauthdomain.McpResourceServer, token *oauthports.IntrospectionResult,
	subject accessports.PrincipalRef, in ResourceAccessRequest, now time.Time,
) (*matchedApproval, *ResourceAccessDecision, error) {
	// 承認を承認リクエストの識別子で扱う評価では、承認の明細をトークンに求めない (REQ-OAUTH2-093)。
	byReference := referencesStartedApproval(in, token)
	holds := oauthdomain.HoldsApprovedOperationDetail(token.AuthorizationDetails, server.Resource, in.Relation, in.ResourceID)
	if !byReference && (token.ApprovalRequestID == "" || !holds) {
		denied := denyApproval(server, in, oauthdomain.ReasonApprovalRequired)
		return nil, &denied, nil
	}
	if in.OperationKey == "" {
		return nil, nil, ErrOperationKeyRequired
	}
	if byReference {
		outcome, err := resolveStartedApproval(ctx, deps, server, token, subject, in, now)
		return outcome.matched, outcome.deny, err
	}
	matched, reason, err := matchApprovedOperation(ctx, deps, server, token, in, now)
	if err != nil {
		return nil, nil, err
	}
	if reason != "" {
		denied := denyApproval(server, in, reason)
		return nil, &denied, nil
	}
	return matched, nil, nil
}

// matchedApproval は照合を通った承認で、使用権の記録に渡す。
type matchedApproval struct {
	requestID string
	digest    string
	keyHash   string
}

// matchApprovedOperation は実際の操作を承認と照合する。読むだけで、使用権を記録しない (REQ-OAUTH2-065)。
func matchApprovedOperation(
	ctx context.Context, deps ResourceAccessDeps, server *oauthdomain.McpResourceServer,
	token *oauthports.IntrospectionResult, in ResourceAccessRequest, now time.Time,
) (*matchedApproval, string, error) {
	if token.ApprovalRequestID == "" {
		return nil, oauthdomain.ReasonApprovalRequired, nil
	}
	rec, err := deps.Approvals.FindByID(ctx, token.ApprovalRequestID)
	if err != nil {
		return nil, "", err
	}
	if rec == nil || rec.UserID != token.Sub || rec.ClientID != token.ClientID {
		return nil, oauthdomain.ReasonApprovalExpired, nil
	}
	digest, err := approvaldomain.CanonicalizeOperationParameters(in.OperationParameters)
	if err != nil {
		return nil, oauthdomain.ReasonApprovedOperationMismatch, nil //nolint:nilerr // 比較できない引数は評価不能ではなく不一致である。
	}
	switch approvaldomain.MatchApprovedOperation(rec, approvaldomain.OperationBinding{
		DetailType: oauthdomain.ApprovedOperationDetailType, Location: server.Resource, Action: in.Relation, Identifier: in.ResourceID,
	}, digest, now) {
	case approvaldomain.ApprovedOperationExpired:
		return nil, oauthdomain.ReasonApprovalExpired, nil
	case approvaldomain.ApprovedOperationMismatched:
		return nil, oauthdomain.ReasonApprovedOperationMismatch, nil
	}
	keyHash := approvaldomain.HashOperationKey(in.ClientID, in.OperationKey)
	if rec.Use != nil && rec.Use.KeyHash != keyHash {
		return nil, oauthdomain.ReasonApprovalAlreadyUsed, nil
	}
	return &matchedApproval{requestID: rec.ID, digest: digest, keyHash: keyHash}, "", nil
}

// claimApprovedOperation は照合を通った承認の使用権を得る。並行した別の鍵にはここで負ける。
// 同じ鍵の再送は、結果の不明な要求を資源の冪等性へ委ねるために許可する。
func claimApprovedOperation(ctx context.Context, deps ResourceAccessDeps, approval *matchedApproval, now time.Time) (*ApprovedOperationUse, string, error) {
	claimed, recorded, err := deps.Approvals.ClaimUse(ctx, approval.requestID, approvaldomain.ApprovalUse{KeyHash: approval.keyHash, ClaimedAt: now}, now)
	if err != nil {
		return nil, "", err
	}
	if claimed == nil || claimed.Use == nil {
		return nil, oauthdomain.ReasonApprovalExpired, nil
	}
	if claimed.Use.KeyHash != approval.keyHash {
		return nil, oauthdomain.ReasonApprovalAlreadyUsed, nil
	}
	return &ApprovedOperationUse{ApprovalRequestID: approval.requestID, OperationDigest: approval.digest, Replayed: !recorded}, "", nil
}

func denyResourceAccess(reason string) ResourceAccessDecision {
	return ResourceAccessDecision{Reasons: []string{reason}}
}

// denyApproval は承認の経路の不許可で、承認がないか使えないときだけ承認に求める明細を添える。
// 使用済みの承認には添えない。結果を確かめずに新しい承認で再実行させないためである (REQ-OAUTH2-065)。
func denyApproval(server *oauthdomain.McpResourceServer, in ResourceAccessRequest, reason string) ResourceAccessDecision {
	decision := denyResourceAccess(reason)
	switch reason {
	case oauthdomain.ReasonApprovalRequired, oauthdomain.ReasonApprovalExpired, oauthdomain.ReasonApprovedOperationMismatch:
		decision.Remediation = approvalRemediation(server, in)
	}
	return decision
}

// approvalRemediation は要求と登録の写しから、承認に求める明細を組み立てる。照合と同じ規則で
// 読めない引数には明細を示さず、nil を返す。
func approvalRemediation(server *oauthdomain.McpResourceServer, in ResourceAccessRequest) []spec.AuthorizationDetail {
	var fields map[string]any
	if strings.TrimSpace(in.OperationParameters) != "" {
		decoded, err := approvaldomain.DecodeStrictJSONObject(in.OperationParameters)
		if err != nil {
			return nil
		}
		// 照合 (CanonicalizeOperationParameters) と同じく、数の範囲と有効桁を確かめる。
		if _, err := approvaldomain.DigestOperationFields(decoded); err != nil {
			return nil
		}
		fields = decoded
	}
	return []spec.AuthorizationDetail{{
		Type: oauthdomain.ApprovedOperationDetailType, Locations: []string{server.Resource}, Actions: []string{in.Relation},
		Identifier: in.ResourceID, Fields: fields,
	}}
}

// senderProofHolds は送信者制約に応じた提示の証明を確かめる。制約のないトークンでは、送られた
// 証明を検証せず、jti も記録しない。リプレイ記録へ届かないときだけ error を返す。
func senderProofHolds(
	ctx context.Context, deps ResourceAccessDeps, server *oauthdomain.McpResourceServer,
	token *oauthports.IntrospectionResult, in ResourceAccessRequest, now time.Time,
) (bool, error) {
	constraint := token.SenderConstraint
	if constraint == nil {
		return true, nil
	}
	switch constraint.Type {
	case spec.SenderConstraintDPoP:
		if in.DPoPProof == "" || !htuWithinResource(in.HTU, server.Resource) {
			return false, nil
		}
		if deps.Replay == nil {
			return false, ErrResourceAccessNotConfigured
		}
		verified, err := tokens_jose.VerifyDPoPForResource(ctx, in.DPoPProof, in.HTM, in.HTU, in.Token, deps.Replay, now)
		if errors.Is(err, tokens_jose.ErrDPoPReplayStoreUnavailable) {
			return false, err
		}
		if err != nil || verified == nil {
			return false, nil //nolint:nilerr // 証明の不正は評価不能ではなく不許可である。
		}
		return subtle.ConstantTimeCompare([]byte(verified.JKT), []byte(constraint.JKT)) == 1, nil
	case spec.SenderConstraintMTLS:
		return in.CertificateThumbprint != "" &&
			subtle.ConstantTimeCompare([]byte(in.CertificateThumbprint), []byte(constraint.X5TS256)) == 1, nil
	default:
		return false, nil
	}
}

// htuWithinResource は、証明の対象が登録の resource と同じオリジンの配下にあることを確かめる。
// 文字列の前方一致では https://mcp.example.evil/ のような別のホストを通してしまう。
func htuWithinResource(htu, resource string) bool {
	target, err := url.Parse(htu)
	if err != nil {
		return false
	}
	base, err := url.Parse(resource)
	if err != nil || target.Scheme != base.Scheme || !strings.EqualFold(target.Host, base.Host) {
		return false
	}
	prefix := strings.TrimSuffix(base.Path, "/")
	return target.Path == prefix || strings.HasPrefix(target.Path, prefix+"/")
}

// principalsFromToken は主体と行為者を検証済みのトークンだけから導く。Agent へ解決できない act を
// 持つトークンは、代行の連鎖を確かめられないので解決できないものとして扱う。
func principalsFromToken(
	ctx context.Context, deps ResourceAccessDeps, tenantID string, token *oauthports.IntrospectionResult,
) (accessports.PrincipalRef, []accessports.PrincipalRef, bool, error) {
	// 外部ワークロードは、発行の根拠に記録した発行ポリシーを主体にし、行為者を持たない (REQ-OAUTH2-115)。
	if token.PrincipalType == oauthdomain.PrincipalTypeExternalWorkload {
		if token.WAG == nil || len(token.Act) > 0 {
			return accessports.PrincipalRef{}, nil, false, nil
		}
		return accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeWAGPolicy, ID: token.WAG.PolicySubjectID()}, nil, true, nil
	}
	agents := oauthdomain.MergeAgentChain([]string{token.AgentID}, token.AgentChain)
	var subject accessports.PrincipalRef
	if token.PrincipalType == oauthdomain.PrincipalTypeAgent && token.AgentID != "" {
		subject = accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeAgent, ID: token.AgentID}
	} else {
		user, err := isUserSubject(ctx, deps.Clients, tenantID, token.Sub)
		if err != nil {
			return accessports.PrincipalRef{}, nil, false, err
		}
		if !user {
			return accessports.PrincipalRef{}, nil, false, nil
		}
		subject = accessports.PrincipalRef{Type: "user", ID: token.Sub}
	}
	actors := make([]accessports.PrincipalRef, 0, len(agents))
	for _, agentID := range agents {
		if subject.Type == oauthdomain.PrincipalTypeAgent && agentID == subject.ID {
			continue
		}
		actors = append(actors, accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeAgent, ID: agentID})
	}
	if len(token.Act) > 0 && len(actors) == 0 {
		intermediary, err := actIsResourceServer(ctx, deps, tenantID, subject, token.Act)
		if err != nil || !intermediary {
			return accessports.PrincipalRef{}, nil, false, err
		}
	}
	return subject, actors, true, nil
}

// actIsResourceServer は、Agent の主体の act がゲートウェイ一人だけかを判定する。ゲートウェイは
// 執行の中継で権限を足さないので、代行の連鎖として確かめる行為者がいなくても主体を導ける (REQ-OAUTH2-079)。
func actIsResourceServer(ctx context.Context, deps ResourceAccessDeps, tenantID string, subject accessports.PrincipalRef, act map[string]any) (bool, error) {
	clientID, _ := act["sub"].(string)
	if subject.Type != oauthdomain.PrincipalTypeAgent || clientID == "" || act["act"] != nil {
		return false, nil
	}
	servers, err := deps.Servers.ListByClientID(ctx, tenantID, clientID)
	return len(servers) > 0, err
}
