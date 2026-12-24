// 承認の API とマネージド型 Gateway の判定 (REQ-OAUTH2-062、REQ-OAUTH2-063)。
package usecases

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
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
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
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

// ErrInvalidGatewayRule は、Gateway の規則の結果の形が不正であることを表す (REQ-OAUTH2-062)。
var ErrInvalidGatewayRule = errors.New("gateway_rule is invalid")

// ErrInvalidToolImpact は、tool_impact が三つの変更度のどれでもないか、ツールの呼び出し以外に添えられたことを表す。
var ErrInvalidToolImpact = errors.New("tool_impact is invalid")

// validateGatewayRule は Gateway の申告の形を確かめる。式は Gateway が評価済みであり、ここでは読まない。
func validateGatewayRule(g rules.Result) error {
	if len(g.Version) != sha256.Size*2 || strings.Trim(g.Version, "0123456789abcdef") != "" {
		return ErrInvalidGatewayRule
	}
	switch g.Outcome {
	case rules.Allow, rules.Deny, rules.RequireApproval, rules.Indeterminate:
	default:
		return ErrInvalidGatewayRule
	}
	return nil
}

// ResourceAccessDeps は評価の境界である。Tokens は失効の判定まで済ませた結果を返す。
type ResourceAccessDeps struct {
	Servers oauthports.McpResourceServerRepository
	// Gateways は Gateway のクライアントに束縛した Gateway を解決する (REQ-OAUTH2-062)。
	Gateways  oauthports.McpGatewayRepository
	Tokens    oauthports.TokenIntrospector
	Clients   oauthports.OAuth2ClientRepository
	Relations accessports.RelationChecker
	Replay    oauthports.DpopReplayStore
	// Approvals は承認した操作の照合と使用権に使う。該当の規則を未配線で評価しない。
	Approvals approvalports.ApprovalRequestStore
	// Limiter はマネージド型の Gateway の上限を数える。上限を持つ評価を未配線で許可しない (REQ-OAUTH2-092)。
	Limiter rlports.RateLimiter
	// Recipients と Notifier は評価が起票した承認を本人へ知らせる。ApprovalURL はアカウントポータルの
	// 承認の画面で、起票を求める評価に必須である (REQ-OAUTH2-093)。
	Recipients  ApprovalRecipients
	Notifier    notificationports.Notifier
	ApprovalURL string
	Emit        func(spec.DomainEvent)
}

// resourceAccessLimitPolicyID はマネージド型の Gateway の上限の回数の名前空間で、入口の resource_access の予算と分ける。
const resourceAccessLimitPolicyID = "resource_access_rule_limit"

// ResourceAccessRequest は 1 回の評価の入力である。ClientID は認証済みの値で、主体と行為者は
// 受け取らない。
type ResourceAccessRequest struct {
	TenantID string
	ClientID string
	// Resource は要求を受けた上流の接続先の resource で、Gateway の上流か集約の中から接続先を決める。
	Resource string
	// AggregateResource は集約の公開 URL への要求で、集約の接続先の resource である。トークンの宛先、提示の
	// 証明、承認は集約の接続先で確かめ、割当は集約と上流の両方で確かめる (REQ-OAUTH2-131)。内部の転送だけが設定する。
	AggregateResource string
	// AggregateToolName は集約で MCP クライアントが示したツール名で、承認の明細の識別子にする。
	AggregateToolName     string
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
	// GatewayRule は Gateway の規則の結果で、ツールの呼び出しでだけ持つ。
	GatewayRule *rules.Result
	// ApprovalRequired は承認専用の HTTP 入口で設定する。
	ApprovalRequired bool
	// LocalGateway は通常の直接呼び出しをトークンの段階で判定する。
	LocalGateway bool
	// AggregateListCaller は集約の一覧要求で既に検証したトークンである。同じ証明を各上流で再消費しない。
	AggregateListCaller *oauthports.IntrospectionResult
	// ToolImpact は Gateway の規則が宣言したツールの変更度で、ツールの呼び出しでだけ持つ。空は申告がないことを表す
	// (REQ-OAUTH2-083)。
	ToolImpact rules.Impact
	// Limits はマネージド型の Gateway が評価の途中で数える、そのツールの上限である (REQ-OAUTH2-092)。評価の入口は
	// 上限を受け取らないので、HTTP の要求からは設定しない。
	Limits []rules.Limit
	// ExchangeRequested はマネージド型が上流のトークン交換を行う操作を表す。
	ExchangeRequested bool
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
	// Caller は内部の代理転送だけが使う検証済みの事実。HTTP 応答へは変換しない。
	Caller               *oauthports.IntrospectionResult `json:"-"`
	Permitted            bool
	Reasons              []string
	Scope                string
	DelegationMode       oauthdomain.DelegationMode
	AuthorizationDetails []spec.AuthorizationDetail
	ApprovedOperation    *ApprovedOperationUse
	// Remediation は承認がないか使えないことで拒否したときだけ持つ、承認に求める明細である。
	// 要求と登録の写しであり、トークンのクレームを含まない (REQ-OAUTH2-065)。
	Remediation []spec.AuthorizationDetail
	// StartedApproval は理由が approval_pending のときだけ持つ、起票したか参照した承認リクエストである。
	StartedApproval *StartedApproval
}

// EvaluateResourceAccess は登録、規則、トークン、提示の証明、関係の判定の論理積で許可する。
// error は評価不能を表し、呼び出し側はこれを許可へ退避してはならない。
func EvaluateResourceAccess(ctx context.Context, deps ResourceAccessDeps, in ResourceAccessRequest, now time.Time) (ResourceAccessDecision, error) {
	if deps.Servers == nil || deps.Gateways == nil || deps.Tokens == nil || deps.Relations == nil {
		return ResourceAccessDecision{}, ErrResourceAccessNotConfigured
	}
	target, err := resolveGatewayTarget(ctx, deps, in)
	if err != nil {
		return ResourceAccessDecision{}, err
	}
	server := target.server
	decision, audit, err := evaluateForServer(ctx, deps, target, in, now)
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
		event.GatewayRuleVersion, event.GatewayRuleOutcome = audit.gatewayRuleVersion, string(audit.gatewayRuleOutcome)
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
	// 以下は適用した Gateway の規則の相関。割当の判定まで届いた評価だけが持つ。
	gatewayRuleVersion string
	gatewayRuleOutcome rules.Outcome
	// exceededLimit は不許可の原因になった上限である。
	exceededLimit *rules.Limit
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

// evaluationTarget は評価の対象である。server は規則、上限、交換先を持つ接続先で、presented はトークンが
// 宛てられた接続先である。集約を経た要求でだけ二つは異なる (REQ-OAUTH2-131)。
type evaluationTarget struct {
	server    *oauthdomain.McpResourceServer
	presented *oauthdomain.McpResourceServer
}

func (t evaluationTarget) viaAggregate() bool { return t.presented.ID != t.server.ID }

// resolveGatewayTarget は Gateway のクライアントに束縛した Gateway の上流か集約のうち、接続先の resource が要求の
// resource と一致する有効な接続先と、その上流の交換先を返す。集約を経た要求では、上流が集約に載っていることも
// 求める。見つからなければ ErrResourceServerNotRegistered を返す。
func resolveGatewayTarget(ctx context.Context, deps ResourceAccessDeps, in ResourceAccessRequest) (evaluationTarget, error) {
	gateway, err := deps.Gateways.FindByClientID(ctx, in.TenantID, in.ClientID)
	if err != nil {
		return evaluationTarget{}, err
	}
	if gateway == nil || in.Resource == "" {
		return evaluationTarget{}, ErrResourceServerNotRegistered
	}
	server, err := activeGatewayServer(ctx, deps, gateway, in.TenantID, in.Resource)
	if err != nil || server == nil {
		return evaluationTarget{}, err
	}
	target := evaluationTarget{server: server, presented: server}
	upstream, isUpstream := gateway.UpstreamForResourceServer(server.ID)
	if in.AggregateResource == "" {
		return target, nil
	}
	aggregate, err := activeGatewayServer(ctx, deps, gateway, in.TenantID, in.AggregateResource)
	if err != nil || aggregate == nil {
		return evaluationTarget{}, err
	}
	for _, aggregation := range gateway.Aggregations {
		if aggregation.ResourceServerID != aggregate.ID || !isUpstream {
			continue
		}
		if _, ok := aggregation.Member(upstream.Path); ok {
			target.presented = aggregate
			return target, nil
		}
	}
	return evaluationTarget{}, ErrResourceServerNotRegistered
}

// activeGatewayServer は Gateway の上流か集約の、resource が一致する有効な接続先を返す。なければ
// ErrResourceServerNotRegistered を返す。
func activeGatewayServer(ctx context.Context, deps ResourceAccessDeps, gateway *oauthdomain.McpGateway, tenantID, resource string) (*oauthdomain.McpResourceServer, error) {
	server, err := deps.Servers.FindByResource(ctx, tenantID, resource)
	if err != nil {
		return nil, err
	}
	if server == nil || !server.IsActive() || !slices.Contains(gateway.ResourceServerIDs(), server.ID) {
		return nil, ErrResourceServerNotRegistered
	}
	return server, nil
}

func evaluateForServer(
	ctx context.Context, deps ResourceAccessDeps, target evaluationTarget, in ResourceAccessRequest, now time.Time,
) (ResourceAccessDecision, evaluationAudit, error) {
	server, presented := target.server, target.presented
	// 承認は MCP クライアントが見た接続先とツール名で扱う。集約では上流ごとのツール名を区別するため、
	// 名前空間付きの名前を識別子にする (REQ-OAUTH2-131)。
	approvalIn := in
	if target.viaAggregate() && in.AggregateToolName != "" {
		approvalIn.ResourceID = in.AggregateToolName
	}
	if in.ToolImpact != "" && (!in.ToolImpact.Valid() || in.ResourceType != spec.ResourceTypeMcpOperation || in.Relation != spec.RelationMcpInvoke) {
		return ResourceAccessDecision{}, evaluationAudit{}, ErrInvalidToolImpact
	}
	if in.GatewayRule != nil {
		if in.ResourceType != spec.ResourceTypeMcpOperation || in.Relation != spec.RelationMcpInvoke {
			return ResourceAccessDecision{}, evaluationAudit{}, ErrInvalidGatewayRule
		}
		if err := validateGatewayRule(*in.GatewayRule); err != nil {
			return ResourceAccessDecision{}, evaluationAudit{}, err
		}
	}
	operation := resolveResourceOperation(server, in)
	registered := operation.Registered
	// 規則にない操作も試行者を記録するためにトークンを確かめるが、理由は語り分けない。
	reasonFor := func(reason string) string {
		if !registered {
			return oauthdomain.ReasonOperationNotRegistered
		}
		return reason
	}
	token := in.AggregateListCaller
	proofVerified := in.LocalGateway && target.viaAggregate() && in.ResourceType == spec.ResourceTypeMcpMethod && in.ResourceID == "tools/list" && token != nil
	if !proofVerified {
		var err error
		token, err = deps.Tokens.IntrospectAccessToken(ctx, in.Token)
		if err != nil {
			return ResourceAccessDecision{}, evaluationAudit{}, err
		}
	}
	if token == nil || !token.Active || !slices.Contains(token.Aud, presented.Resource) || (in.LocalGateway && token.Exp <= now.Unix()) {
		return denyResourceAccess(reasonFor(oauthdomain.ReasonTokenRejected)), evaluationAudit{}, nil
	}
	audit := evaluationAudit{tokenID: token.JTI}
	if !proofVerified {
		proved, err := senderProofHolds(ctx, deps, presented, token, in, now)
		if err != nil {
			return ResourceAccessDecision{}, audit, err
		}
		if !proved {
			return denyResourceAccess(reasonFor(oauthdomain.ReasonSenderProofInvalid)), audit, nil
		}
	}
	approvalRequired := in.ApprovalRequired || (in.GatewayRule != nil && in.GatewayRule.Outcome == rules.RequireApproval)
	var subject accessports.PrincipalRef
	var actors []accessports.PrincipalRef
	var resolved bool
	var err error
	if in.LocalGateway && !approvalRequired && !target.viaAggregate() {
		subject, actors, resolved = principalsFromClaims(token)
	} else {
		subject, actors, resolved, err = principalsFromToken(ctx, deps, in.TenantID, token)
	}
	if err != nil {
		return ResourceAccessDecision{}, audit, err
	}
	if resolved {
		audit = newEvaluationAudit(token, subject, actors)
	}
	if !registered {
		return denyResourceAccess(oauthdomain.ReasonOperationNotRegistered), audit, nil
	}
	// 承認を承認リクエストの識別子で扱う評価では、承認の明細をトークンに求めない (REQ-OAUTH2-093)。
	byReference := referencesStartedApproval(in, token)
	if !resolved {
		return denyResourceAccess(oauthdomain.ReasonPrincipalUnresolved), audit, nil
	}
	scope := token.Scope
	// 集約を経た要求は、集約の接続先と上流の接続先の両方の割当を求める (REQ-OAUTH2-131)。
	var assigned []*oauthdomain.McpResourceServer
	if !in.LocalGateway || approvalRequired {
		assigned = append(assigned, server)
		if target.viaAggregate() {
			assigned = append(assigned, presented)
		}
	} else if target.viaAggregate() {
		assigned = append(assigned, server)
	}
	if in.LocalGateway {
		scopes := strings.Fields(scope)
		if (operation.Tool && !spec.McpScopeHolds(scopes, spec.McpRequiredScope(string(in.ToolImpact)))) ||
			(operation.Preparation && !slices.ContainsFunc(scopes, spec.IsMcpTierScope)) {
			return denyResourceAccess(reasonInsufficientScope), audit, nil
		}
	}
	for _, checked := range assigned {
		if operation.Preparation {
			satisfied, reason, prepErr := preparationScopes(ctx, deps.Relations, checked, subject, actors, strings.Fields(scope))
			if prepErr != nil {
				return ResourceAccessDecision{}, audit, prepErr
			}
			if reason != "" {
				return denyResourceAccess(reason), audit, nil
			}
			scope = satisfied
			continue
		}
		relation, err := operationPermission(ctx, deps, checked, operation, in, subject, actors, strings.Fields(token.Scope))
		if err != nil {
			return ResourceAccessDecision{}, audit, err
		}
		if !relation.Permitted {
			return ResourceAccessDecision{Reasons: relation.Reasons}, audit, nil
		}
	}
	// Gateway の規則の結果は、トークンと割当が許可した評価にだけ適用し、記録する (REQ-OAUTH2-062)。
	// 権限のない呼び出し元には、規則の結果も承認の要否も知らせない。
	if gatewayRule := in.GatewayRule; gatewayRule != nil {
		audit.gatewayRuleVersion, audit.gatewayRuleOutcome = gatewayRule.Version, gatewayRule.Outcome
		switch gatewayRule.Outcome {
		case rules.Deny:
			return denyResourceAccess(oauthdomain.ReasonConditionDenied), audit, nil
		case rules.Indeterminate:
			return denyResourceAccess(oauthdomain.ReasonConditionIndeterminate), audit, nil
		case rules.RequireApproval:
			approvalRequired = true
		}
	}
	if approvalRequired {
		holds := oauthdomain.HoldsApprovedOperationDetail(token.AuthorizationDetails, presented.Resource, approvalIn.Relation, approvalIn.ResourceID)
		if !byReference && (token.ApprovalRequestID == "" || !holds) {
			return denyApproval(presented, approvalIn, oauthdomain.ReasonApprovalRequired), audit, nil
		}
		if in.OperationKey == "" {
			return ResourceAccessDecision{}, audit, ErrOperationKeyRequired
		}
	}
	// 承認の使用権と上限の回数を減らす前に断る。交換先は登録が一つだけ決める (REQ-OAUTH2-079)。
	// 交換の派生は承認を引き継がないので、承認の操作には出さない。
	// 外部ワークロードを subject にした交換は定めていないので、許可を出さない (REQ-OAUTH2-115)。
	if in.ExchangeRequested && (approvalRequired || token.PrincipalType == oauthdomain.PrincipalTypeExternalWorkload) {
		return denyResourceAccess(oauthdomain.ReasonTokenExchangeNotPermitted), audit, nil
	}
	var approval *matchedApproval
	if approvalRequired && byReference {
		outcome, err := resolveStartedApproval(ctx, deps, presented, token, subject, approvalIn, now)
		if err != nil {
			return ResourceAccessDecision{}, audit, err
		}
		if outcome.deny != nil {
			return *outcome.deny, audit, nil
		}
		approval = outcome.matched
	} else if approvalRequired {
		matched, reason, err := matchApprovedOperation(ctx, deps, presented, token, approvalIn, now)
		if err != nil {
			return ResourceAccessDecision{}, audit, err
		}
		if reason != "" {
			return denyApproval(presented, approvalIn, reason), audit, nil
		}
		approval = matched
	}
	// 上限は照合の後に数え、不一致の要求に予算を減らさせない。
	limit, exceeded, err := enforceResourceAccessLimits(ctx, deps, server, audit, in, now)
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
			return denyApproval(presented, approvalIn, reason), audit, nil
		}
		approved = use
	}
	return ResourceAccessDecision{
		Permitted:         true,
		Caller:            token,
		ApprovedOperation: approved,
		Scope:             scope,
		DelegationMode: oauthdomain.DeriveDelegationMode(oauthdomain.DelegationSubject{
			Sub: token.Sub, ClientID: token.ClientID, PrincipalType: token.PrincipalType, Act: token.Act,
		}),
		AuthorizationDetails: token.AuthorizationDetails,
	}, audit, nil
}

// principalsFromClaims は Gateway の監査と上限に使う主体を検証済みのクレームから導く。
func principalsFromClaims(token *oauthports.IntrospectionResult) (accessports.PrincipalRef, []accessports.PrincipalRef, bool) {
	if token.PrincipalType == oauthdomain.PrincipalTypeExternalWorkload {
		if token.WAG == nil || len(token.Act) > 0 {
			return accessports.PrincipalRef{}, nil, false
		}
		return accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeWAGPolicy, ID: token.WAG.PolicySubjectID()}, nil, true
	}
	subject := accessports.PrincipalRef{Type: "user", ID: token.Sub}
	if token.PrincipalType == oauthdomain.PrincipalTypeAgent && token.AgentID != "" {
		subject = accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeAgent, ID: token.AgentID}
	} else if token.Sub == "" || token.Sub == token.ClientID {
		return accessports.PrincipalRef{}, nil, false
	}
	var actors []accessports.PrincipalRef
	for _, agentID := range oauthdomain.MergeAgentChain([]string{token.AgentID}, token.AgentChain) {
		if subject.Type != oauthdomain.PrincipalTypeAgent || agentID != subject.ID {
			actors = append(actors, accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeAgent, ID: agentID})
		}
	}
	return subject, actors, true
}

// enforceResourceAccessLimits は、マネージド型の Gateway が渡した上限を数える順に数え、超えた上限を返す
// (REQ-OAUTH2-092、REQ-MCPGATEWAY-021)。超えた上限より後は数えない。
func enforceResourceAccessLimits(
	ctx context.Context, deps ResourceAccessDeps, server *oauthdomain.McpResourceServer,
	audit evaluationAudit, in ResourceAccessRequest, now time.Time,
) (rules.Limit, bool, error) {
	if len(in.Limits) == 0 {
		return rules.Limit{}, false, nil
	}
	if deps.Limiter == nil {
		return rules.Limit{}, false, ErrResourceAccessNotConfigured
	}
	// 外部ワークロードは自律して振る舞う主体なので、Agent の単位の上限をその不透明な主体で数える。
	agentID := audit.agentID
	if audit.externalSubject != "" {
		agentID = audit.externalSubject
	}
	subject := rules.LimitSubject{AgentID: agentID, UserID: audit.userID}
	for _, counted := range rules.CountedLimits(in.ResourceID, in.Limits, subject) {
		// 回数は接続先ごとに分ける。鍵は識別子を含むので、応答とログへ出さない。
		key := fmt.Sprintf("%q:%q:%s", in.TenantID, server.ID, counted.Key)
		result, err := deps.Limiter.AllowWithin(ctx, resourceAccessLimitPolicyID, key,
			rlports.RateLimitPolicyConfig{MaxRequests: counted.Limit.MaxRequests, WindowSeconds: counted.Limit.WindowSeconds}, now)
		if err != nil {
			return rules.Limit{}, false, err
		}
		if !result.Allowed {
			return counted.Limit, true, nil
		}
	}
	return rules.Limit{}, false, nil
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
	gateway, err := deps.Gateways.FindByClientID(ctx, tenantID, clientID)
	if err != nil {
		return false, err
	}
	return gateway != nil, nil
}
