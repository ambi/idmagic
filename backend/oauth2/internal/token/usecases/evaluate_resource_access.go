// /resource-access/evaluate の中核 (REQ-OAUTH2-062、REQ-OAUTH2-063)。
package usecases

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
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
	rlports "github.com/ambi/idmagic/backend/shared/ratelimit/ports"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// ErrResourceServerNotRegistered は、認証したクライアントに束縛した Active の登録がないことを表す。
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
	// Approvals は承認した操作の照合と使用権に使う。該当の規則を未配線で評価しない。
	Approvals approvalports.ApprovalRequestStore
	// Limiter は規則の上限を数える。上限を持つ規則を未配線で評価しない。
	Limiter rlports.RateLimiter
	// Grants は交換の許可を保存する。交換を求める評価を未配線で許可しない。
	Grants oauthports.TokenExchangeGrantStore
	// Recipients と Notifier は評価が起票した承認を本人へ知らせる。ApprovalURL はアカウントポータルの
	// 承認の画面で、起票を求める評価に必須である (REQ-OAUTH2-093)。
	Recipients  ApprovalRecipients
	Notifier    notificationports.Notifier
	ApprovalURL string
	Emit        func(spec.DomainEvent)
}

// resourceAccessLimitPolicyID は規則の上限の回数の名前空間で、入口の resource_access の予算と分ける。
const resourceAccessLimitPolicyID = "resource_access_rule_limit"

// ResourceAccessRequest は 1 回の評価の入力である。ClientID は認証済みの値で、主体と行為者は
// 受け取らない。
type ResourceAccessRequest struct {
	TenantID              string
	ClientID              string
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
	// Attributes はリソースサーバーが申告する条件の入力で、規則が条件を持つときだけ読む。
	Attributes string
	// TokenExchangeResource は許可の後に交換する宛先である (REQ-OAUTH2-079)。
	TokenExchangeResource string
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

// ResourceAccessDecision は評価の結果である。不許可ではトークンのクレームを持たない。
type ResourceAccessDecision struct {
	// AllowedTools は tools/list の許可でだけ持つ、現在の操作割当を満たす名前である。
	AllowedTools []string
	// Caller は内部の代理転送だけが使う検証済みの事実。HTTP 応答へは変換しない。
	Caller               *oauthports.IntrospectionResult `json:"-"`
	Permitted            bool
	Reasons              []string
	Scope                string
	DelegationMode       oauthdomain.DelegationMode
	AuthorizationDetails []spec.AuthorizationDetail
	ApprovedOperation    *ApprovedOperationUse
	// TokenExchangeGrant は宛先への一回限りの交換の許可で、ログと監査へ出さない。
	TokenExchangeGrant string
	// Remediation は承認がないか使えないことで拒否したときだけ持つ、承認に求める明細である。
	// 要求と登録の写しであり、トークンのクレームを含まない (REQ-OAUTH2-065)。
	Remediation []spec.AuthorizationDetail
	// StartedApproval は理由が approval_pending のときだけ持つ、起票したか参照した承認リクエストである。
	StartedApproval *StartedApproval
}

// EvaluateResourceAccess は登録、規則、トークン、提示の証明、関係の判定の論理積で許可する。
// error は評価不能を表し、呼び出し側はこれを許可へ退避してはならない。
func EvaluateResourceAccess(ctx context.Context, deps ResourceAccessDeps, in ResourceAccessRequest, now time.Time) (ResourceAccessDecision, error) {
	if deps.Servers == nil || deps.Tokens == nil || deps.Relations == nil {
		return ResourceAccessDecision{}, ErrResourceAccessNotConfigured
	}
	server, err := deps.Servers.FindByClientID(ctx, in.TenantID, in.ClientID)
	if err != nil {
		return ResourceAccessDecision{}, err
	}
	if server == nil || !server.IsActive() {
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
		event.ConditionVersion, event.ConditionOutcome, event.DeclaredAttributesDigest = audit.conditionVersion, string(audit.conditionOutcome), audit.attributesDigest
		if exceeded := audit.exceededLimit; exceeded != nil {
			event.ExceededLimitBy, event.ExceededLimitWindowSeconds = exceeded.By, exceeded.WindowSeconds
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
	// 以下は評価した条件の相関。関係の判定まで届いた評価だけが持つ。
	conditionVersion string
	conditionOutcome oauthdomain.ConditionOutcome
	attributesDigest string
	// exceededLimit は不許可の原因になった上限である。
	exceededLimit *oauthdomain.ResourceAccessLimit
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
	operation := resolveResourceOperation(server, in)
	rule, registered := operation.Rule, operation.Registered
	in = operation.Request
	if registered && rule.RequiresApprovedOperation && in.OperationKey == "" {
		return ResourceAccessDecision{}, evaluationAudit{}, ErrOperationKeyRequired
	}
	// 規則にない操作も試行者を記録するためにトークンを確かめるが、理由は語り分けない。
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
	// 承認を求める規則では、明細のないトークンを関係の判定の後に承認の不足として断る。
	// 権限のない呼び出し元に承認の要否を知らせず、権限のある Agent には承認の要求へ導く。
	detailsPresent := rule.PermitsDetails(token.AuthorizationDetails, server.Resource, in.ResourceID)
	// 承認を承認リクエストの識別子で扱う評価では、承認の明細をトークンに求めない (REQ-OAUTH2-093)。
	byReference := referencesStartedApproval(in, token)
	if !detailsPresent && !rule.RequiresApprovedOperation {
		return denyResourceAccess(oauthdomain.ReasonAuthorizationDetailMismatch), audit, nil
	}
	if !resolved {
		return denyResourceAccess(oauthdomain.ReasonPrincipalUnresolved), audit, nil
	}
	var allowedTools []string
	var relation accessports.RelationDecision
	if operation.Preparation {
		names, listErr := assignedToolNames(ctx, deps, server, subject, actors, strings.Fields(token.Scope))
		if listErr != nil {
			return ResourceAccessDecision{}, audit, listErr
		}
		if len(names) == 0 {
			return denyResourceAccess("operation_assignment_required"), audit, nil
		}
		relation.Permitted = true
		if in.ResourceID == "tools/list" {
			allowedTools = names
		}
		// 接続準備にも上流宛の交換が必要なことがある。割当済みの操作が明示した宛先だけを使う。
		for _, candidate := range server.AccessRules {
			if candidate.Tool != nil && slices.Contains(names, candidate.Tool.Name) && candidate.PermitsTokenExchange(in.TokenExchangeResource) {
				rule.TokenExchangeResources = []string{in.TokenExchangeResource}
				break
			}
		}
	} else {
		relation, err = operationPermission(ctx, deps, server, operation, subject, actors, strings.Fields(token.Scope))
	}
	if err != nil {
		return ResourceAccessDecision{}, audit, err
	}
	if !relation.Permitted {
		return ResourceAccessDecision{Reasons: relation.Reasons}, audit, nil
	}
	approvalDetailType := ""
	if rule.RequiresApprovedOperation {
		approvalDetailType = rule.AuthorizationDetailType
	}
	if rule.Condition != nil {
		attributes, digest := declaredAttributes(in.Attributes)
		outcome := oauthdomain.ConditionIndeterminate
		if attributes != nil {
			outcome = rule.Condition.Evaluate(conditionInput(token, in, attributes, now))
		}
		audit.conditionVersion, audit.conditionOutcome, audit.attributesDigest = rule.Condition.Version(), outcome, digest
		switch outcome {
		case oauthdomain.ConditionDeny:
			return denyResourceAccess(oauthdomain.ReasonConditionDenied), audit, nil
		case oauthdomain.ConditionIndeterminate:
			return denyResourceAccess(oauthdomain.ReasonConditionIndeterminate), audit, nil
		case oauthdomain.ConditionRequireApproval:
			approvalDetailType = rule.Condition.ApprovalDetailType
			detail := oauthdomain.ResourceAccessRule{AuthorizationDetailType: approvalDetailType, Relation: in.Relation}
			if !byReference && (token.ApprovalRequestID == "" || !detail.PermitsDetails(token.AuthorizationDetails, server.Resource, in.ResourceID)) {
				return denyApproval(server, rule, approvalDetailType, in, oauthdomain.ReasonApprovalRequired), audit, nil
			}
			// 規則だけでは鍵が要るか決まらないので、承認の経路へ進むときに確かめる。
			if in.OperationKey == "" {
				return ResourceAccessDecision{}, audit, ErrOperationKeyRequired
			}
		}
	}
	// 承認の使用権と上限の回数を減らす前に断る。交換の派生は承認を引き継がないので、承認の操作には出さない。
	// 外部ワークロードを subject にした交換は定めていないので、許可を出さない (REQ-OAUTH2-115)。
	if in.TokenExchangeResource != "" && (approvalDetailType != "" || !rule.PermitsTokenExchange(in.TokenExchangeResource) || token.JTI == "" ||
		token.PrincipalType == oauthdomain.PrincipalTypeExternalWorkload) {
		return denyResourceAccess(oauthdomain.ReasonTokenExchangeNotPermitted), audit, nil
	}
	var approval *matchedApproval
	if approvalDetailType != "" && byReference {
		outcome, err := resolveStartedApproval(ctx, deps, server, rule, approvalDetailType, token, subject, in, now)
		if err != nil {
			return ResourceAccessDecision{}, audit, err
		}
		if outcome.deny != nil {
			return *outcome.deny, audit, nil
		}
		approval = outcome.matched
	} else if approvalDetailType != "" {
		// 条件の拒否と交換の不許可を優先し、その後で明細のないトークンを承認の不足とする。
		if !detailsPresent {
			return denyApproval(server, rule, approvalDetailType, in, oauthdomain.ReasonApprovalRequired), audit, nil
		}
		matched, reason, err := matchApprovedOperation(ctx, deps, server, approvalDetailType, token, in, now)
		if err != nil {
			return ResourceAccessDecision{}, audit, err
		}
		if reason != "" {
			return denyApproval(server, rule, approvalDetailType, in, reason), audit, nil
		}
		approval = matched
	}
	// 上限は照合の後に数え、不一致の要求に予算を減らさせない。
	limit, exceeded, err := enforceResourceAccessLimits(ctx, deps, server, rule, audit, in, now)
	if err != nil {
		return ResourceAccessDecision{}, audit, err
	}
	if exceeded {
		audit.exceededLimit = &limit
		return denyResourceAccess(oauthdomain.ReasonLimitExceeded), audit, nil
	}
	var approved *ApprovedOperationUse
	if approval != nil {
		// 使用権は最後に得る。ほかの理由で不許可の要求に承認を消費させない。
		use, reason, err := claimApprovedOperation(ctx, deps, approval, now)
		if err != nil {
			return ResourceAccessDecision{}, audit, err
		}
		if reason != "" {
			return denyApproval(server, rule, approvalDetailType, in, reason), audit, nil
		}
		approved = use
	}
	grant, err := issueTokenExchangeGrant(ctx, deps, in, token.JTI, now)
	if err != nil {
		return ResourceAccessDecision{}, audit, err
	}
	return ResourceAccessDecision{
		AllowedTools:       allowedTools,
		Permitted:          true,
		Caller:             token,
		ApprovedOperation:  approved,
		TokenExchangeGrant: grant,
		Scope:              token.Scope,
		DelegationMode: oauthdomain.DeriveDelegationMode(oauthdomain.DelegationSubject{
			Sub: token.Sub, ClientID: token.ClientID, PrincipalType: token.PrincipalType, Act: token.Act,
		}),
		AuthorizationDetails: token.AuthorizationDetails,
	}, audit, nil
}

// issueTokenExchangeGrant は許可の判断の後に許可を保存する。保存できなければ評価不能にし、値のない許可を返さない。
func issueTokenExchangeGrant(ctx context.Context, deps ResourceAccessDeps, in ResourceAccessRequest, subjectTokenID string, now time.Time) (string, error) {
	if in.TokenExchangeResource == "" {
		return "", nil
	}
	if deps.Grants == nil {
		return "", ErrResourceAccessNotConfigured
	}
	grant := rand.Text()
	if err := deps.Grants.Save(ctx, oauthdomain.HashTokenExchangeGrant(grant), oauthdomain.TokenExchangeGrant{
		ClientID: in.ClientID, SubjectTokenID: subjectTokenID, Resource: in.TokenExchangeResource,
		ExpiresAt: now.Add(oauthdomain.TokenExchangeGrantTTL),
	}); err != nil {
		return "", err
	}
	return grant, nil
}

// enforceResourceAccessLimits は規則の上限を順に数え、超えた上限を返す。超えた上限より後は数えない。
func enforceResourceAccessLimits(
	ctx context.Context, deps ResourceAccessDeps, server *oauthdomain.McpResourceServer, rule oauthdomain.ResourceAccessRule,
	audit evaluationAudit, in ResourceAccessRequest, now time.Time,
) (oauthdomain.ResourceAccessLimit, bool, error) {
	if len(rule.Limits) == 0 {
		return oauthdomain.ResourceAccessLimit{}, false, nil
	}
	if deps.Limiter == nil {
		return oauthdomain.ResourceAccessLimit{}, false, ErrResourceAccessNotConfigured
	}
	// 外部ワークロードは自律して振る舞う主体なので、Agent の単位の上限をその不透明な主体で数える (REQ-OAUTH2-115)。
	agentID := audit.agentID
	if audit.externalSubject != "" {
		agentID = audit.externalSubject
	}
	subject := oauthdomain.ResourceAccessLimitSubject{AgentID: agentID, UserID: audit.userID, ResourceID: in.ResourceID}
	for _, limit := range rule.OrderedLimits() {
		key, applies := resourceAccessLimitKey(server, rule, limit, subject, in.TenantID)
		if !applies {
			continue
		}
		result, err := deps.Limiter.AllowWithin(ctx, resourceAccessLimitPolicyID, key,
			rlports.RateLimitPolicyConfig{MaxRequests: limit.MaxRequests, WindowSeconds: limit.WindowSeconds}, now)
		if err != nil {
			return oauthdomain.ResourceAccessLimit{}, false, err
		}
		if !result.Allowed {
			return limit, true, nil
		}
	}
	return oauthdomain.ResourceAccessLimit{}, false, nil
}

// resourceAccessLimitKey は回数の鍵を作る。識別子を含むので、応答とログへ出さない。
func resourceAccessLimitKey(
	server *oauthdomain.McpResourceServer, rule oauthdomain.ResourceAccessRule, limit oauthdomain.ResourceAccessLimit,
	subject oauthdomain.ResourceAccessLimitSubject, tenantID string,
) (string, bool) {
	bucket, applies := limit.Bucket(subject)
	if !applies {
		return "", false
	}
	return fmt.Sprintf("%q:%q:%q:%q:%s", tenantID, server.ID, rule.ResourceType, rule.Relation, bucket), true
}

// matchedApproval は照合を通った承認で、使用権の記録に渡す。
type matchedApproval struct {
	requestID string
	digest    string
	keyHash   string
}

// matchApprovedOperation は実際の操作を承認と照合する。読むだけで、使用権を記録しない (REQ-OAUTH2-065)。
func matchApprovedOperation(
	ctx context.Context, deps ResourceAccessDeps, server *oauthdomain.McpResourceServer, detailType string,
	token *oauthports.IntrospectionResult, in ResourceAccessRequest, now time.Time,
) (*matchedApproval, string, error) {
	if deps.Approvals == nil {
		return nil, "", ErrResourceAccessNotConfigured
	}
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
		DetailType: detailType, Location: server.Resource, Action: in.Relation, Identifier: in.ResourceID,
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

// declaredAttributes は申告を読み、監査のダイジェストとともに返す。読めない申告は nil で、
// 平文を残さずに試行を突き合わせられるよう生の文字列のダイジェストを返す。
func declaredAttributes(raw string) (map[string]any, string) {
	attributes, err := approvaldomain.DecodeStrictJSONObject(raw)
	if err != nil {
		sum := sha256.Sum256([]byte(raw))
		return nil, hex.EncodeToString(sum[:])
	}
	digest, err := approvaldomain.DigestOperationFields(attributes)
	if err != nil {
		return nil, ""
	}
	return attributes, digest
}

// conditionInput は式へ渡す値を作る。値のないクレームはキーを持たず、式が has で区別する。
func conditionInput(token *oauthports.IntrospectionResult, in ResourceAccessRequest, attributes map[string]any, now time.Time) oauthdomain.ConditionInput {
	claims := map[string]any{
		"scope": strings.Fields(token.Scope), "aud": token.Aud, "iat": token.Iat, "exp": token.Exp,
		"delegation_mode": string(oauthdomain.DeriveDelegationMode(oauthdomain.DelegationSubject{
			Sub: token.Sub, ClientID: token.ClientID, PrincipalType: token.PrincipalType, Act: token.Act,
		})),
	}
	for key, value := range map[string]string{
		"sub": token.Sub, "client_id": token.ClientID, "principal_type": token.PrincipalType, "agent_id": token.AgentID,
	} {
		if value != "" {
			claims[key] = value
		}
	}
	if len(token.AgentChain) > 0 {
		claims["agent_chain"] = token.AgentChain
	}
	return oauthdomain.ConditionInput{
		Token: claims, Now: now, Attributes: attributes,
		Operation: map[string]any{"resource_type": in.ResourceType, "resource_id": in.ResourceID, "relation": in.Relation},
	}
}

func denyResourceAccess(reason string) ResourceAccessDecision {
	return ResourceAccessDecision{Reasons: []string{reason}}
}

// denyApproval は承認の経路の不許可で、承認がないか使えないときだけ承認に求める明細を添える。
// 使用済みの承認には添えない。結果を確かめずに新しい承認で再実行させないためである (REQ-OAUTH2-065)。
func denyApproval(
	server *oauthdomain.McpResourceServer, rule oauthdomain.ResourceAccessRule, approvalDetailType string, in ResourceAccessRequest, reason string,
) ResourceAccessDecision {
	decision := denyResourceAccess(reason)
	switch reason {
	case oauthdomain.ReasonApprovalRequired, oauthdomain.ReasonApprovalExpired, oauthdomain.ReasonApprovedOperationMismatch:
		decision.Remediation = approvalRemediation(server, rule, approvalDetailType, in)
	}
	return decision
}

// approvalRemediation は要求と登録の写しから、承認に求める明細を組み立てる。照合と同じ規則で
// 読めない引数には明細を示さず、nil を返す。
func approvalRemediation(
	server *oauthdomain.McpResourceServer, rule oauthdomain.ResourceAccessRule, approvalDetailType string, in ResourceAccessRequest,
) []spec.AuthorizationDetail {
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
	detail := func(detailType string) spec.AuthorizationDetail {
		return spec.AuthorizationDetail{
			Type: detailType, Locations: []string{server.Resource}, Actions: []string{in.Relation}, Identifier: in.ResourceID,
		}
	}
	var details []spec.AuthorizationDetail
	// 条件が承認を求めた操作では、承認したトークンも規則の明細を満たす必要がある。
	if rule.AuthorizationDetailType != "" && rule.AuthorizationDetailType != approvalDetailType {
		details = append(details, detail(rule.AuthorizationDetailType))
	}
	approval := detail(approvalDetailType)
	approval.Fields = fields
	return append(details, approval)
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
	server, err := deps.Servers.FindByClientID(ctx, tenantID, clientID)
	if err != nil {
		return false, err
	}
	return server != nil && server.IsActive(), nil
}
