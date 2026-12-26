// Token Exchange Grant (RFC 8693) のユースケース。
//
// 本実装は に忠実に、以下に限定する (fail-closed):
//   - SELF-ISSUED トークンのみ: subject_token / actor_token は本 IdP が発行し、
//     /introspect と同じ失効判定を重ねた Introspector (RevocationCheckingIntrospector)
//     で active と判定したものに限る。
//     外部/フェデレーショントークンは対象外 (workload identity federation が別経路で扱う)。ID-JAG の発行は
//     issue_id_jag.go が扱い、この交換とは入力も検証も共有しない。
//   - DELEGATION ONLY: 発行トークンの sub は subject_token.sub を維持し、必ず act を
//     設定する。impersonation (act 省略 / sub 差し替え) は対象外 (将来、gated)。
//   - MAX DELEGATION DEPTH: act の入れ子はテナントが定める上限まで。超過は invalid_request。
//     上限はテナントが下げられるが、システム既定を超えて上げることはできない。
//     テナントのポリシーを解決できない場合は既定へ退避せず拒否する。
//   - may_act 強制: subject_token に may_act があれば現在アクター sub が may_act.sub と
//     一致しなければ拒否。
//   - RESOURCE INDICATORS (RFC 8707): resource を必須・1 個のみとし、登録済み
//     Active な McpResourceServer に限定する。未登録・Disabled は invalid_target で
//     fail-closed 拒否する。発行トークン aud = [resource]。audience は invalid_target で拒否する。
//     例外は許可を伴う、要求したクライアントの登録の上流の宛先への交換で、宛先のスコープを発行する。
//   - SENDER CONSTRAINT: 束縛した subject_token は同じ方式の同じ鍵の証明があるときだけ
//     交換し、同じ cnf を引き継ぐ。別の鍵への再束縛と制約の除去は invalid_grant。
//     例外は評価が発行した一回限りの許可 (REQ-OAUTH2-079) を伴う要求で、示した鍵へ束縛する。
//   - REFRESH TOKEN は発行しない。
package usecases

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"

	agentdomain "github.com/ambi/idmagic/backend/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/backend/idmanagement/agent/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
	workloaddomain "github.com/ambi/idmagic/backend/workloadidentity/domain"
)

// DefaultMaxDelegationDepth は発行トークンの act 入れ子の最大深さの既定であり、
// テナント上書きが超えられない上限でもある。値は Tenant 集約が所有し、ここは
// 解決器が組み立てられていない配線 (テストや軽量な組み立て) のための退避先として
// 参照するだけである。定数を二重に持つとどちらかが古くなる。
const DefaultMaxDelegationDepth = tenancydomain.DefaultMaxDelegationDepth

const (
	tokenTypeAccessTokenURN = "urn:ietf:params:oauth:token-type:access_token"
	// tokenTypeJWTURN は外部 workload attestation token (JWT-SVID / Kubernetes
	// projected ServiceAccount token / クラウド instance identity token) を表す
	// subject_token_type (RFC 8693 §3)。
	tokenTypeJWTURN = "urn:ietf:params:oauth:token-type:jwt"
)

type ExchangeTokenInput struct {
	ClientID         string
	SubjectToken     string
	SubjectTokenType string
	ActorToken       string
	ActorTokenType   string
	Resource         []string // form の resource (複数指定され得るため slice で受ける)
	// Audience は form の audience である。対象は resource だけで受けるので、値があれば
	// 拒否する (RFC8693-TARGET)。
	Audience             []string
	Scope                string
	RequestedTokenType   string
	ProofJKT             string
	ProofX5TS256         string
	AuthorizationDetails []spec.AuthorizationDetail // RFC 9396 — 交換で要求する縮小詳細 (任意)
}

type ExchangeTokenResult struct {
	AccessToken          string
	IssuedTokenType      string
	TokenType            string
	ExpiresIn            int
	Scope                string
	AuthorizationDetails []spec.AuthorizationDetail
}

type ExchangeTokenDeps struct {
	// Narrower は接続先のスコープを主体と行為者の割当に絞る (REQ-OAUTH2-124)。
	Narrower              ScopeNarrower
	ClientRepo            oauthports.OAuth2ClientRepository
	Introspector          oauthports.TokenIntrospector
	TokenIssuer           oauthports.TokenIssuer
	Authorizer            accessports.Authorizer
	AuthzDetailTypeRepo   oauthports.AuthorizationDetailTypeRepository
	McpResourceServerRepo oauthports.McpResourceServerRepository
	// McpGatewayRepo は許可を伴う交換の上流の宛先を引く (REQ-OAUTH2-079)。
	McpGatewayRepo oauthports.McpGatewayRepository
	// AgentRepo は交換に関与する Agent の自律性区分を引く (REQ-OAUTH2-050)。nil の
	// 配線ではこのゲートを行わない。Agent を持たない構成の軽量な配線に合わせた、
	// 本コードベース共通の nil-skips-enforcement に倣う。
	AgentRepo agentports.AgentRepository
	// Consents は、関わる Agent への本人の代行の付与を引く (REQ-OAUTH2-060)。関わる Agent が
	// ある交換で nil なら拒否する。
	Consents oauthports.ConsentRepository
	// WorkloadVerifier verifies external workload attestation tokens
	// (subject_token_type=JWT URN) and maps them to a bound Agent's client.
	// nil rejects
	// workload subject_token_type as unsupported.
	WorkloadVerifier oauthports.WorkloadTokenVerifier
	// DelegationPolicy はテナントの act チェーン深さ上限を解決する。nil なら
	// テナント上書きの上限でもある DefaultMaxDelegationDepth を使うため、未配線でも
	// 製品既定より広い許可にはならない。解決器が error を返した場合は交換を拒否する。
	DelegationPolicy oauthports.DelegationPolicyResolver
	Emit             func(spec.DomainEvent)
}

func ExchangeToken(ctx context.Context, deps ExchangeTokenDeps, in ExchangeTokenInput, now time.Time) (*ExchangeTokenResult, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	tenantID := tenantports.TenantID(ctx)

	reject := func(actorUserID string, err *OAuthError) (*ExchangeTokenResult, error) {
		emit(deps.Emit, &oauthdomain.TokenExchangeRejected{At: now, TenantID: tenantID, ActorUserID: actorUserID, Reason: err.Code})
		return nil, err
	}

	// --- 対象 (RFC8693-TARGET): audience は解決せず、読まずに捨てもしない ---
	if len(nonEmpty(in.Audience)) > 0 {
		return reject("", NewOAuthError("invalid_target", "audience is not supported; specify the target with resource"))
	}
	// --- resource (RFC 8707): 必須・1 個のみ・登録済み Active な McpResourceServer に限定 ---
	if len(nonEmpty(in.Resource)) == 0 {
		return reject("", NewOAuthError("invalid_request", "resource parameter is required"))
	}
	// 許可を伴う交換は、要求したクライアントの登録の上流の宛先を名指せる (REQ-OAUTH2-079)。
	// 宛先は登録済みのリソースではないので、宛先のスコープを対象のスコープにする。
	downstream, _, err := gatewayDownstream(ctx, deps.McpGatewayRepo, deps.McpResourceServerRepo, tenantID, in, nil, "")
	if err != nil {
		return nil, err
	}
	var resource string
	var resourceScopes []string
	var maxLifetimeSeconds int32
	var resourceServer *oauthdomain.McpResourceServer
	if downstream != nil {
		resource, resourceScopes = downstream.Resource, downstream.Scopes
	} else {
		if deps.McpGatewayRepo != nil {
			gateway, err := deps.McpGatewayRepo.FindByClientID(ctx, tenantID, in.ClientID)
			if err != nil {
				return nil, err
			}
			if gateway != nil {
				return reject("", NewOAuthError("invalid_target", "The resource is not a registered gateway exchange destination."))
			}
		}
		mcpResourceServer, err := ResolveResourceIndicator(ctx, deps.McpResourceServerRepo, tenantID, in.Resource, nil)
		if err != nil {
			if oe, ok := errors.AsType[*OAuthError](err); ok {
				return reject("", oe)
			}
			return nil, err
		}
		resource, resourceScopes = mcpResourceServer.Resource, mcpResourceServer.Scopes
		maxLifetimeSeconds = mcpResourceServer.TokenLifetimeSeconds()
		resourceServer = mcpResourceServer
	}
	if in.RequestedTokenType != "" && in.RequestedTokenType != tokenTypeAccessTokenURN {
		return reject("", NewOAuthError("invalid_request", "unsupported requested_token_type"))
	}

	// 行為者の出所を増やすと、許可が根拠にした連鎖と発行する連鎖が食い違う。
	rebinding := downstream != nil
	if rebinding && (in.ActorToken != "" || in.SubjectTokenType == tokenTypeJWTURN) {
		return reject("", NewOAuthError("invalid_request", "gateway exchange cannot be combined with actor_token or a workload subject_token"))
	}

	// --- subject_token (必須) ---
	if in.SubjectToken == "" {
		return reject("", NewOAuthError("invalid_request", "subject_token is required"))
	}
	var subject *oauthports.IntrospectionResult
	var workloadGrant *workloaddomain.WorkloadIdentityGrant
	switch in.SubjectTokenType {
	case "", tokenTypeAccessTokenURN:
		// SELF-ISSUED access_token: 本 IdP が発行し IntrospectAccessToken を通過した
		// トークンの委任。
		subject, err = deps.Introspector.IntrospectAccessToken(ctx, in.SubjectToken)
		if err != nil {
			return nil, err
		}
		if subject == nil || !subject.Active || subject.PrincipalType == oauthdomain.PrincipalTypeExternalWorkload {
			return reject("", NewOAuthError("invalid_grant", "The subject_token is invalid or expired."))
		}
		if rebinding {
			if subject.Exp <= now.Unix() || len(subject.Aud) != 1 {
				return reject("", NewOAuthError("invalid_grant", "subject_token is not addressed to the gateway resource for this exchange"))
			}
			matched, allowed, err := gatewayDownstream(ctx, deps.McpGatewayRepo, deps.McpResourceServerRepo, tenantID, in, subject.Aud, subject.Scope)
			if err != nil {
				return nil, err
			}
			if !allowed {
				return reject("", NewOAuthError("invalid_grant", "subject_token is not addressed to the gateway resource for this exchange"))
			}
			downstream, resourceScopes = matched, matched.Scopes
		}
	case tokenTypeJWTURN:
		// 外部 workload attestation (JWT-SVID 等) — WorkloadIdentity の
		// VerifyWorkloadAttestation を経由し、要求のクライアントが対応先 Agent に
		// 束縛されていることを確かめて、そのクライアントへ写す。
		// 専用の資格情報経路は新設せず、以降のロジックは introspection
		// 結果と同じ形へ正規化して再利用する。
		if deps.WorkloadVerifier == nil {
			return reject("", NewOAuthError("invalid_request", "unsupported subject_token_type"))
		}
		grant, werr := deps.WorkloadVerifier.VerifyWorkloadToken(ctx, tenantID, in.ClientID, in.SubjectToken, now)
		if werr != nil {
			return reject("", NewOAuthError("invalid_grant", "The subject_token is invalid or expired."))
		}
		workloadClient, cerr := deps.ClientRepo.FindByID(ctx, tenantID, grant.ClientID)
		if cerr != nil {
			return nil, cerr
		}
		if workloadClient == nil {
			return reject("", NewOAuthError("invalid_grant", "workload identity is not bound to a usable client"))
		}
		workloadGrant = grant
		// 接続先のスコープはクライアントの登録の外でも要求でき、割当で絞る (REQ-OAUTH2-124)。
		subject = &oauthports.IntrospectionResult{Active: true, Sub: workloadClient.ClientID, Scope: strings.Join(resourceScopes, " ")}
	default:
		return reject("", NewOAuthError("invalid_request", "unsupported subject_token_type"))
	}

	// --- actor_token (任意) ---
	currentActorSub := in.ClientID
	var actorAgents []string
	if in.ActorToken != "" {
		if in.ActorTokenType != "" && in.ActorTokenType != tokenTypeAccessTokenURN {
			return reject("", NewOAuthError("invalid_request", "unsupported actor_token_type"))
		}
		actor, err := deps.Introspector.IntrospectAccessToken(ctx, in.ActorToken)
		if err != nil {
			return nil, err
		}
		if actor == nil || !actor.Active || actor.PrincipalType == oauthdomain.PrincipalTypeExternalWorkload {
			return reject("", NewOAuthError("invalid_grant", "actor_token is invalid or revoked"))
		}
		currentActorSub = actor.Sub
		actorAgents = oauthdomain.MergeAgentChain([]string{actor.AgentID}, actor.AgentChain)
	}
	if currentActorSub == "" {
		return reject("", NewOAuthError("invalid_request", "The current actor cannot be determined."))
	}

	// --- Agent の自律性区分 (REQ-OAUTH2-050) ---
	actingAgentID, agentErr := rejectSupervisedAgents(ctx, deps, in, subject, workloadGrant, now)
	if agentErr != nil {
		return reject(currentActorSub, agentErr)
	}

	// --- may_act 強制 (fail-closed) ---
	if subject.MayAct != nil {
		mayActSub, _ := subject.MayAct["sub"].(string)
		if mayActSub == "" || mayActSub != currentActorSub {
			return reject(currentActorSub, NewOAuthError("invalid_grant", "current actor is not allowed by may_act"))
		}
	}

	// --- act チェーン構築 (RFC 8693 §4.1) ---
	// act = {"sub": currentActor}; subject_token に act があれば入れ子で連結する。
	act := map[string]any{"sub": currentActorSub}
	if subject.Act != nil {
		act["act"] = subject.Act
	} else if rebinding && subject.ClientID != "" && subject.ClientID != subject.Sub {
		// 元のトークンの持ち主を連鎖に残す。ゲートウェイだけでは、代行した Agent を act から辿れない。
		act["act"] = map[string]any{"sub": subject.ClientID}
	}
	depth := actDepth(act)
	maxDepth, err := resolveMaxDelegationDepth(ctx, deps.DelegationPolicy, tenantID)
	if err != nil {
		// テナントのポリシーを読めないまま既定へ退避すると、テナントが下げたはずの
		// 上限が黙って戻る。拒否は監査へ残るので、設定不備は運用側から見える。
		return reject(currentActorSub, NewOAuthError("invalid_request", "The delegation policy could not be resolved."))
	}
	if depth > maxDepth {
		return reject(currentActorSub, NewOAuthError("invalid_request", "The delegation depth exceeds the limit."))
	}

	// --- scope ダウンスコープ (拡大不可) ---
	// 上流の宛先への交換だけは、宛先のスコープを発行する。広げる根拠は管理者が登録した宛先と、
	// 呼び出しごとの評価の許可である。代行の付与は元のトークンのスコープで確かめる (REQ-OAUTH2-079)。
	subjectScopes := strings.Fields(subject.Scope)
	grantedScopes := subjectScopes
	delegatedScopes := subjectScopes
	if downstream != nil {
		grantedScopes = downstream.Scopes
		if requested := strings.Fields(in.Scope); len(requested) > 0 {
			if slices.ContainsFunc(requested, func(s string) bool { return !slices.Contains(downstream.Scopes, s) }) {
				return reject(currentActorSub, NewOAuthError("invalid_scope", "The requested scope exceeds the downstream scopes."))
			}
			grantedScopes = requested
		}
	} else if requested := strings.Fields(in.Scope); len(requested) > 0 {
		subset := map[string]bool{}
		for _, s := range subjectScopes {
			subset[s] = true
		}
		for _, s := range requested {
			if !subset[s] {
				return reject(currentActorSub, NewOAuthError("invalid_scope", "The requested scope exceeds the subject_token scope."))
			}
		}
		grantedScopes = requested
		delegatedScopes = requested
	}
	for _, s := range grantedScopes {
		if !slices.Contains(resourceScopes, s) {
			return reject(currentActorSub, NewOAuthError("invalid_scope", "request exceeds allowed scope of the resource"))
		}
	}
	if slices.ContainsFunc(grantedScopes, func(scope string) bool { return strings.HasPrefix(scope, "account:") }) &&
		(subject.Sub == "" || subject.Sub == subject.ClientID) {
		return reject(currentActorSub, NewOAuthError("invalid_scope", "account scope requires user subject"))
	}

	// --- authorization_details ダウンスコープ (拡大不可, RFC 9396) ---
	// 要求があれば登録 type に対し検証し、subject_token の詳細の部分集合に限る。
	// 要求が無ければ subject の詳細を保持する (縮小のみ、決して拡張しない)。
	grantedDetails := subject.AuthorizationDetails
	if len(in.AuthorizationDetails) > 0 {
		if err := ValidateAuthorizationDetails(ctx, deps.AuthzDetailTypeRepo, in.AuthorizationDetails); err != nil {
			return reject(currentActorSub, NewOAuthError("invalid_authorization_details", err.Error()))
		}
		types, err := LoadAuthorizationDetailTypes(ctx, deps.AuthzDetailTypeRepo, in.AuthorizationDetails)
		if err != nil {
			return nil, err
		}
		if err := oauthdomain.DetailsSubsetOf(in.AuthorizationDetails, subject.AuthorizationDetails, types); err != nil {
			return reject(currentActorSub, NewOAuthError("invalid_authorization_details", "request exceeds authorization_details of subject_token"))
		}
		grantedDetails = in.AuthorizationDetails
	}

	// --- client の解決 (AuthZEN gate は token_handler 側の grant 宣言チェックで担保) ---
	client, err := deps.ClientRepo.FindByID(ctx, tenantID, in.ClientID)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return reject(currentActorSub, NewOAuthError("invalid_client", "unknown client_id"))
	}
	if downstream != nil {
		if client.ClientType != spec.ClientConfidential {
			return reject(currentActorSub, NewOAuthError("invalid_client", "gateway exchange requires a confidential client"))
		}
		client = gatewayExchangeClient(client, downstream.Scopes)
	}
	policyClient := client
	if resourceServer != nil {
		// 接続先のスコープはクライアントの登録の外でも要求できる (REQ-OAUTH2-124)。
		exchanging := *client
		exchanging.Scope = strings.Join(append(strings.Fields(client.Scope), resourceServer.Scopes...), " ")
		policyClient = &exchanging
	}
	d, err := evaluateTokenExchangePolicy(ctx, deps.Authorizer, policyClient, currentActorSub, subject.Sub, resource, grantedScopes, depth, now)
	if err != nil {
		return nil, err
	}
	if !d.Permit {
		return reject(currentActorSub, NewOAuthError("invalid_grant", "Token exchange was rejected: "+strings.Join(d.Reasons, ", ")))
	}

	// --- sender constraint (DPoP / mTLS, REQ-OAUTH2-056) ---
	// 束縛した subject_token は同じ鍵の証明があるときだけ交換でき、同じ制約を引き継ぐ。
	// 外部 workload の subject は introspection を通らないため制約を持たない。
	proof := oauthdomain.ExchangeProof{JKT: in.ProofJKT, X5TS256: in.ProofX5TS256}
	sc, bound := oauthdomain.DecideExchangeBinding(subject.SenderConstraint, proof)
	if rebinding {
		sc, bound = oauthdomain.ReboundExchangeBinding(proof)
	}
	if !bound {
		return reject(currentActorSub, NewOAuthError("invalid_grant", "The proof does not match the key bound to the subject_token."))
	}

	if resourceServer != nil && !resourceServer.RequiresDPoP() && subject.SenderConstraint != nil && subject.SenderConstraint.Type == spec.SenderConstraintDPoP {
		return reject(currentActorSub, NewOAuthError("invalid_grant", "The subject_token sender constraint cannot be removed."))
	}
	constraint, bindingErr := ResourceAccessTokenConstraint(resourceServer, client, sc)
	if bindingErr != nil {
		return reject(currentActorSub, bindingErr)
	}
	sc = constraint

	// --- 本人の代行の付与 (REQ-OAUTH2-060) ---
	var delegatingAgents []string
	if agents := oauthdomain.MergeAgentChain([]string{subject.AgentID}, subject.AgentChain, actorAgents, []string{actingAgentID}); workloadGrant == nil && len(agents) > 0 {
		user, err := isUserSubject(ctx, deps.ClientRepo, tenantID, subject.Sub)
		if err != nil {
			return nil, err
		}
		if user {
			delegatingAgents = agents
		}
	}
	// 交換を経ていないトークンは、本人が認可画面で Agent のクライアントに同意して得たものである。
	var direct agentConsent
	if len(delegatingAgents) > 0 && subject.Act == nil {
		if direct, err = consentToAgentClient(ctx, deps.Consents, deps.AgentRepo, tenantID, subject.Sub, subject.ClientID); err != nil {
			return nil, err
		}
	}
	granted, err := delegationsPermit(ctx, deps.Consents, direct, tenantID, subject.Sub, delegatingAgents, delegatedScopes, now)
	if err != nil {
		return nil, err
	}
	if !granted {
		return reject(currentActorSub, NewOAuthError("invalid_grant", "The user has not granted delegation to the agent."))
	}

	// --- 発行の主体 (DELEGATION ONLY: sub = subject.sub, aud = [resource], act 必須) ---
	var agentID string
	if workloadGrant != nil {
		agentID = workloadGrant.AgentID
	}
	// 交換は主体を変えないので、主体が Agent であることも保つ。保たなければ、次の交換と評価が主体の割当を引けない。
	if subject.PrincipalType == oauthdomain.PrincipalTypeAgent {
		agentID = subject.AgentID
	}
	// 入力のトークンが持っていた発行時の Agent を引き継ぎ、連鎖のどの Agent を止めても
	// 交換後のトークンが無効になるようにする (REQ-OAUTH2-012)。要求したクライアントの Agent は、
	// 全グラントに共通して token ハンドラーが発行器で加える。
	agentChain := oauthdomain.MergeAgentChain([]string{subject.AgentID}, subject.AgentChain, actorAgents, []string{agentID})
	input := oauthports.AccessTokenInput{
		Client: client, Sub: subject.Sub, Scopes: grantedScopes,
		SenderConstraint: sc, AuthTime: now.Unix(),
		Audiences: []string{resource}, Act: act,
		AuthorizationDetails: grantedDetails, AgentID: agentID, AgentChain: agentChain,
	}
	// 接続先のスコープを主体と行為者の割当に絞る (REQ-OAUTH2-124)。
	// 上流の宛先のスコープは、管理者が登録した宛先が決めるので絞らない。
	if downstream == nil {
		if err := deps.Narrower.NarrowIssuance(ctx, &input, "invalid_scope"); err != nil {
			return nil, err
		}
	}
	input.ScopesNarrowed = true
	grantedScopes = input.Scopes
	input.MaxLifetimeSeconds = maxLifetimeSeconds

	// --- 再束縛の許可 (REQ-OAUTH2-079) ---
	// 消費は最後の判定にする。ほかの理由で拒否する要求に許可を失わせない。
	expiresIn := deps.TokenIssuer.AccessTokenTTLSeconds()
	if rebinding {
		input.ExpiresAt = min(now.Add(60*time.Second).Unix(), subject.Exp)
		expiresIn = int(input.ExpiresAt - now.Unix())
	}

	access, jti, err := deps.TokenIssuer.SignAccessToken(ctx, input)
	if err != nil {
		return nil, err
	}
	expiresIn = min(expiresIn, input.LifetimeSeconds(deps.TokenIssuer.AccessTokenTTLSeconds()))
	for _, delegatingAgent := range delegatingAgents {
		if err := deps.Consents.TouchAgentDelegation(ctx, tenantID, subject.Sub, delegatingAgent, now); err != nil {
			return nil, err
		}
	}

	emit(deps.Emit, &oauthdomain.AccessTokenIssued{
		At: now, TenantID: tenantID, JTI: jti, ClientID: client.ClientID,
		UserID: subject.Sub, Scopes: grantedScopes, SenderConstraint: senderConstraintTag(sc),
		AgentID: actingAgentID,
	})
	// 委譲モードは introspection と同じ導出関数を通す。ここで別の規則を書くと、
	// 監査とリソースサーバーの見え方が食い違い、しかもその不整合は調査のときに
	// 最も見つけにくい形で現れる。
	principalType := ""
	if agentID != "" {
		principalType = oauthdomain.PrincipalTypeAgent
	}
	emit(deps.Emit, &oauthdomain.TokenExchanged{
		At: now, TenantID: tenantID, ActorUserID: currentActorSub, SubjectUserID: subject.Sub,
		Audience: resource, DelegationDepth: depth, MaxDelegationDepth: maxDepth,
		DelegationMode: oauthdomain.DeriveDelegationMode(oauthdomain.DelegationSubject{
			Sub: subject.Sub, ClientID: client.ClientID, PrincipalType: principalType, Act: act,
		}),
		// チェーンの参加者を残す。深さと両端だけでは、中間の行為者を後から辿れない。
		// AgentID は交換を行った側の Agent であり、トークンへ載せる主体の agentID とは
		// 別である。監査は資格情報の束縛による代行も
		// Agent の操作として区別する必要がある。
		AgentID: actingAgentID, ActorChain: oauthdomain.ActorChainParticipants(act, subject.Sub),
		SenderConstraintRebound: rebinding,
	})
	if workloadGrant != nil {
		emit(deps.Emit, &workloaddomain.WorkloadTokenExchanged{
			At: now, TenantID: tenantID, TrustBundleID: workloadGrant.TrustBundleID,
			BindingID: workloadGrant.BindingID, AgentID: workloadGrant.AgentID, Audience: resource,
		})
	}

	tokenType := oauthdomain.PresentationTokenType(sc)
	return &ExchangeTokenResult{
		AccessToken:          access,
		IssuedTokenType:      tokenTypeAccessTokenURN,
		TokenType:            tokenType,
		ExpiresIn:            expiresIn,
		Scope:                strings.Join(grantedScopes, " "),
		AuthorizationDetails: grantedDetails,
	}, nil
}

// delegationsPermit は、agents のすべてに sub の付与があり、scopes の代行を許すかを判定する。
func delegationsPermit(
	ctx context.Context, consents oauthports.ConsentRepository, direct agentConsent, tenantID, sub string, agents, scopes []string, now time.Time,
) (bool, error) {
	if len(agents) == 0 {
		return true, nil
	}
	if consents == nil {
		return false, nil
	}
	for _, agentID := range agents {
		grant, err := consents.FindAgentDelegation(ctx, tenantID, sub, agentID)
		if err != nil {
			return false, err
		}
		if !slices.ContainsFunc(direct.grants(grant, agentID), func(c *oauthdomain.Consent) bool { return c.PermitsDelegation(scopes, now) }) {
			return false, nil
		}
	}
	return true, nil
}

func evaluateTokenExchangePolicy(
	ctx context.Context,
	authorizer accessports.Authorizer,
	client *oauthdomain.OAuth2Client,
	actorUserID, subjectUserID, resource string,
	scopes []string,
	delegationDepth int,
	now time.Time,
) (spec.AuthZResponse, error) {
	req := spec.AuthZRequest{
		Subject: spec.AuthZSubject{
			Type: "Client",
			ID:   client.ClientID,
			Properties: spec.AuthZSubjectProps{
				ClientType: client.ClientType,
				GrantTypes: slices.Clone(client.GrantTypes),
				Scopes:     strings.Fields(client.Scope),
				TenantID:   client.TenantID,
			},
		},
		Action: spec.ActionTokenGrantTokenExchange,
		Resource: spec.AuthZResource{
			Type: "TokenExchange",
			ID:   resource,
			Properties: spec.AuthZResourceProps{
				Scopes:   slices.Clone(scopes),
				TenantID: client.TenantID,
			},
		},
		Context: spec.AuthZContext{
			ActorUserID: actorUserID, SubjectUserID: subjectUserID, Audience: resource,
			DelegationDepth: delegationDepth, Now: now,
		},
	}
	if authorizer == nil {
		return spec.Evaluate(req), nil
	}
	return authorizer.Authorize(ctx, req)
}

// resolveMaxDelegationDepth はテナントの委譲深さ上限を解決する。解決器が組み立てられて
// いない配線では既定 (= 上書きが超えられない上限) を使い、解決に失敗した場合は error を
// 返して呼び出し側に拒否させる。解決できた値が既定を超えていた場合も既定へ丸める:
// 上書きは厳しい方向にのみ働くという規則を、保存側と評価側の両方で守る。
func resolveMaxDelegationDepth(ctx context.Context, resolver oauthports.DelegationPolicyResolver, tenantID string) (int, error) {
	if resolver == nil {
		return DefaultMaxDelegationDepth, nil
	}
	resolved, err := resolver.MaxDelegationDepth(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	if resolved < 1 || resolved > DefaultMaxDelegationDepth {
		return DefaultMaxDelegationDepth, nil
	}
	return resolved, nil
}

// actDepth は act claim の入れ子の深さを数える。最も外側の act を 1 とする。
func actDepth(act map[string]any) int {
	depth := 0
	for act != nil {
		depth++
		nested, ok := act["act"].(map[string]any)
		if !ok {
			break
		}
		act = nested
	}
	return depth
}

func nonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	return out
}

// rejectSupervisedAgents は交換に関与する Agent を洗い出し、人間の承認を要する区分が
// 一つでもあれば交換を拒否する (REQ-OAUTH2-050)。関与するのは 3 者ある。ワークロード
// ID 連携の grant が名指す Agent、subject_token を持つ Agent、そして交換を行う
// クライアント自身に束縛された Agent である。
//
// 承認を経て発行済みのトークンからの派生も拒否する。トークン交換は承認を記録しないため、
// 継承を許すと audience と scope が hop ごとに変わりうる派生の連鎖へ、一度の承認が
// 無限に伸びる。一つの承認は一つのトークンに対応させる。
//
// 第 1 戻り値は交換を行った側の Agent の識別子で、監査の actor.type / agent.id が
// 使う (REQ-AUDIT-005)。ここで既に解決しているので、監査のために引き直さない。
func rejectSupervisedAgents(
	ctx context.Context, deps ExchangeTokenDeps, in ExchangeTokenInput,
	subject *oauthports.IntrospectionResult, workloadGrant *workloaddomain.WorkloadIdentityGrant, now time.Time,
) (string, *OAuthError) {
	if deps.AgentRepo == nil {
		return "", nil
	}
	tenantID := tenantports.TenantID(ctx)
	seen := map[string]bool{}
	// Agent を引けないまま交換を通すと区分の判定ごと失われるため、解決の失敗も拒否に倒す。
	unresolved := NewOAuthError("invalid_request", "The agent kind could not be resolved.")
	check := func(agent *agentdomain.Agent, clientID string) *OAuthError {
		if agent == nil || seen[agent.ID] {
			return nil
		}
		seen[agent.ID] = true
		err := RejectAgentIssuanceWithoutApproval(ctx, deps.Emit, agent, clientID, string(spec.GrantTokenExchange), now)
		if err == nil {
			return nil
		}
		oauthErr, _ := errors.AsType[*OAuthError](err)
		return oauthErr
	}
	byID := func(agentID, clientID string) *OAuthError {
		if agentID == "" {
			return nil
		}
		agent, err := deps.AgentRepo.FindByID(ctx, tenantID, agentID)
		if err != nil {
			return unresolved
		}
		return check(agent, clientID)
	}

	actingAgentID := ""
	if workloadGrant != nil {
		if rejection := byID(workloadGrant.AgentID, workloadGrant.ClientID); rejection != nil {
			return "", rejection
		}
		actingAgentID = workloadGrant.AgentID
	}
	if subject != nil {
		if rejection := byID(subject.AgentID, subject.ClientID); rejection != nil {
			return "", rejection
		}
	}
	acting, err := deps.AgentRepo.FindByClientID(ctx, tenantID, in.ClientID)
	if err != nil {
		return "", unresolved
	}
	if actingAgentID == "" && acting != nil {
		actingAgentID = acting.ID
	}
	return actingAgentID, check(acting, in.ClientID)
}

// gatewayDownstream は、許可を伴う交換の resource が、要求したクライアントに束縛した Gateway の、接続先が
// 有効な上流の宛先であれば、その宛先と真を返す。許可のない交換と、ほかの resource には偽を返す (REQ-OAUTH2-079)。
func gatewayDownstream(ctx context.Context, gateways oauthports.McpGatewayRepository, servers oauthports.McpResourceServerRepository, tenantID string, in ExchangeTokenInput, audiences []string, subjectScope string) (*oauthdomain.McpDownstream, bool, error) {
	resources := nonEmpty(in.Resource)
	if len(resources) != 1 || gateways == nil || servers == nil {
		return nil, false, nil
	}
	gateway, err := gateways.FindByClientID(ctx, tenantID, in.ClientID)
	if err != nil || gateway == nil {
		return nil, false, err
	}
	var presented *oauthdomain.McpResourceServer
	if audiences != nil {
		if len(audiences) != 1 {
			return nil, false, nil
		}
		presented, err = servers.FindByResource(ctx, tenantID, audiences[0])
		if err != nil || presented == nil || !presented.IsActive() {
			return nil, false, err
		}
		if !presented.HoldsAnyScope(strings.Fields(subjectScope)) {
			return nil, false, nil
		}
	}
	for _, upstream := range gateway.Upstreams {
		if upstream.TokenExchangeResource() != resources[0] {
			continue
		}
		server, err := servers.FindByID(ctx, tenantID, upstream.ResourceServerID)
		if err != nil {
			return nil, false, err
		}
		if server == nil || !server.IsActive() || (presented != nil && !gatewayPresentsUpstream(gateway, presented.ID, upstream)) {
			continue
		}
		if upstream.Downstream != nil {
			return upstream.Downstream, true, nil
		}
		destination, err := servers.FindByResource(ctx, tenantID, resources[0])
		if err != nil || destination == nil || !destination.IsActive() {
			return nil, false, err
		}
		return &oauthdomain.McpDownstream{Resource: destination.Resource, Scopes: destination.Scopes}, true, nil
	}
	return nil, false, nil
}

// gatewayPresentsUpstream は接続先が上流自身か、その上流を含む集約かを判定する。
func gatewayPresentsUpstream(gateway *oauthdomain.McpGateway, presentedID string, upstream oauthdomain.McpGatewayUpstream) bool {
	if upstream.ResourceServerID == presentedID {
		return true
	}
	for _, aggregate := range gateway.Aggregations {
		if aggregate.ResourceServerID == presentedID {
			_, ok := aggregate.Member(upstream.Path)
			return ok
		}
	}
	return false
}

// GatewayExchangeClient は、上流の宛先への許可を伴う交換なら、グラントの宣言を確かめる前の client に
// Token Exchange のグラントと宛先のスコープを導く。ほかの要求には client をそのまま返す (REQ-OAUTH2-079)。
func GatewayExchangeClient(ctx context.Context, gateways oauthports.McpGatewayRepository, servers oauthports.McpResourceServerRepository, tenantID string, client *oauthdomain.OAuth2Client, resources []string) (*oauthdomain.OAuth2Client, error) {
	downstream, found, err := gatewayDownstream(ctx, gateways, servers, tenantID, ExchangeTokenInput{ClientID: client.ClientID, Resource: resources}, nil, "")
	if err != nil || !found {
		return client, err
	}
	return gatewayExchangeClient(client, downstream.Scopes), nil
}

// gatewayExchangeClient は、上流の宛先への交換の発行条件を判定するために、ゲートウェイのクライアントへ
// Token Exchange のグラントと宛先のスコープを導いた写しを返す。保存したクライアントは変えない。
func gatewayExchangeClient(client *oauthdomain.OAuth2Client, scopes []string) *oauthdomain.OAuth2Client {
	derived := *client
	derived.GrantTypes = slices.Clone(client.GrantTypes)
	if !slices.Contains(derived.GrantTypes, spec.GrantTokenExchange) {
		derived.GrantTypes = append(derived.GrantTypes, spec.GrantTokenExchange)
	}
	registered := strings.Fields(client.Scope)
	for _, scope := range scopes {
		if !slices.Contains(registered, scope) {
			registered = append(registered, scope)
		}
	}
	derived.Scope = strings.Join(registered, " ")
	return &derived
}
