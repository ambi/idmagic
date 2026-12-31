// /introspect (RFC 7662) の中核。access_token (JWT) と refresh_token (ストア) の両方を処理。
package usecases

import (
	"context"
	"slices"
	"strings"
	"time"

	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type IntrospectInput struct {
	Token         string
	TokenTypeHint string // "access_token" | "refresh_token" | ""
}

type IntrospectionResponse struct {
	Active        bool              `json:"active"`
	Scope         string            `json:"scope,omitempty"`
	ClientID      string            `json:"client_id,omitempty"`
	Sub           string            `json:"sub,omitempty"`
	PrincipalType string            `json:"principal_type,omitempty"`
	AgentID       string            `json:"agent_id,omitempty"`
	Aud           []string          `json:"aud,omitempty"`
	TokenType     string            `json:"token_type,omitempty"`
	Exp           int64             `json:"exp,omitempty"`
	Iat           int64             `json:"iat,omitempty"`
	JTI           string            `json:"jti,omitempty"`
	CNF           map[string]string `json:"cnf,omitempty"`
	Act           map[string]any    `json:"act,omitempty"`
	// Workload は、検証した信頼設定が示すことを許したワークロードである (REQ-OAUTH2-148)。
	Workload *oauthdomain.WorkloadSubject `json:"workload,omitempty"`
	// AuthorizationDetails は RFC 9396 — RS が信頼する検証点。
	AuthorizationDetails []spec.AuthorizationDetail `json:"authorization_details,omitempty"`
	// DelegationMode は自律実行と利用者の代理の区別。リソースサーバーが act と
	// principal 種別から各自で導出し直さずに済むよう、導出済みの値を返す。
	DelegationMode oauthdomain.DelegationMode `json:"delegation_mode,omitempty"`
	// FromWAG は、WAG から発行したトークンの応答を宛先の登録のクライアントにだけ返すための標識で、応答に載せない。
	FromWAG bool `json:"-"`
}

type IntrospectDeps struct {
	Introspector        oauthports.TokenIntrospector
	RefreshStore        oauthports.RefreshTokenStore
	AccessTokenDenylist oauthports.AccessTokenDenylist
	// AgentRepo は、トークンが発行時に記録した Agent の存在と状態、およびクライアントに
	// 現在束縛された Agent を引く (REQ-OAUTH2-012)。nil なら Agent の判定を行わない。
	AgentRepo agentports.AgentRepository
	// RevocationEpochRepo provides the revocation epoch of the Agent
	// (docs/modules/sharedsignals/): an access token issued before the
	// Agent's revocation epoch (kill-switch, owner offboard, inbound SET) is
	// fail-closed reported as inactive. nil skips the check.
	RevocationEpochRepo ssports.AgentRevocationEpochRepository
	// Consents は、代行のトークンの発行時の Agent への本人の付与を引く (REQ-OAUTH2-061)。
	// AgentRepo がある配線で nil なら、代行のトークンを失効として扱う。
	Consents oauthports.ConsentRepository
	// Clients は、サブジェクトが利用者かクライアントかを見分ける。
	Clients oauthports.OAuth2ClientRepository
	// Users と UserEpochs は、サブジェクトの User の状態と失効エポックを引く (REQ-SHAREDSIGNALS-012)。
	// Users か Clients が nil なら User の判定を行わない。
	Users      userports.UserRepository
	UserEpochs ssports.UserRevocationEpochRepository
	// WAG は、WAG から発行したトークンが記録した発行元の現在の状態を引く (REQ-OAUTH2-114)。
	// nil なら WAG から発行したトークンを失効として扱う。
	WAG oauthports.WAGTrust
	// Applications は、トークンのクライアントの Application の状態と利用者の割り当てを引く
	// (REQ-OAUTH2-116)。nil なら Application の判定を行わない。
	Applications ApplicationUse
	// Delegation は、Agent に束縛したクライアントのトークンを MCP サーバーの割当で確かめる (REQ-OAUTH2-122)。
	Delegation AgentDelegation
}

// AccessTokenIsRevoked は署名検証を通過済みの access token が、その後に失効させられて
// いないかを判定する。主な判定は次のとおりである。
//
//   - jti が AccessTokenDenylist に載っている (RFC 7009 の明示的な失効)。
//   - WAG から発行したトークンの発行元が無効か、発行元か対応付けが発行の後に変わった (REQ-OAUTH2-114)。
//   - クライアントの Application が無効か、利用者の割り当てがない (REQ-OAUTH2-116)。
//   - 発行時の Agent (agent_chain と agent_id) のどれかが削除済みか Active でないか、その
//     revocation epoch が issued_at より後へ前進している (REQ-OAUTH2-012)。
//   - クライアントに現在束縛された Agent の revocation epoch が issued_at より後にある。
//     agent_chain を持たない以前のトークンに、従来の保証を残すための判定である。
//
// 束縛は解除と再束縛で変わるので、発行時の Agent はトークン自身から読む。状態も読むのは、
// 削除した Agent がエポックを残さず、発行の判定と署名の間に止めた Agent では署名の時刻が
// エポックより後になりうるからである。どの読み取りの失敗も error として返し、有効へ倒さない。
// repository が nil の判定は行わない。
//
// IntrospectToken から切り出してあるのは、Bearer を受ける資源サーバー側の経路
// (shared/http/support_http.Authenticator) とトークン交換の入力の検証が、同じ規則を
// 二度実装せずに通すためである (REQ-OAUTH2-047、REQ-OAUTH2-048)。
func AccessTokenIsRevoked(ctx context.Context, deps IntrospectDeps, r *oauthports.IntrospectionResult, now time.Time) (bool, error) {
	if r == nil || !r.Active {
		return false, nil
	}
	if r.JTI != "" && deps.AccessTokenDenylist != nil {
		revoked, err := deps.AccessTokenDenylist.IsRevoked(ctx, r.JTI, now)
		if err != nil || revoked {
			return revoked, err
		}
	}
	tenantID := tenantports.TenantID(ctx)
	issuedAt := time.Unix(r.Iat, 0)
	if r.WAG != nil {
		// sub は外部主体の不透明な識別子なので、User とクライアントの判定へ渡さない。
		return wagTokenRevoked(ctx, deps, tenantID, r, issuedAt)
	}
	if revoked, err := userRevoked(ctx, deps, tenantID, r.Sub, issuedAt); err != nil || revoked {
		return revoked, err
	}
	if withdrawn, err := applicationUseWithdrawn(ctx, deps.Applications, deps.Delegation, deps.Clients, tenantID, r.ClientID, r.Sub, tokenResource(r.Aud)); err != nil || withdrawn {
		return withdrawn, err
	}
	if deps.AgentRepo == nil {
		return false, nil
	}
	if revoked, err := issuingAgentsRevoked(ctx, deps, tenantID, r, issuedAt); err != nil || revoked {
		return revoked, err
	}
	if withdrawn, err := delegationWithdrawn(ctx, deps, tenantID, r, issuedAt); err != nil || withdrawn {
		return withdrawn, err
	}
	if r.ClientID == "" {
		return false, nil
	}
	bound, err := deps.AgentRepo.FindByClientID(ctx, tenantID, r.ClientID)
	if err != nil || bound == nil {
		return false, err
	}
	return epochSupersedes(ctx, deps, tenantID, bound.ID, issuedAt)
}

// wagTokenRevoked は、発行元と対応付けが発行の時から変わらず、対応先の Agent が止まっていないかを
// 確かめる (REQ-OAUTH2-114)。どちらかを確かめられない配線では失効として扱う。
func wagTokenRevoked(ctx context.Context, deps IntrospectDeps, tenantID string, r *oauthports.IntrospectionResult, issuedAt time.Time) (bool, error) {
	if deps.WAG == nil || deps.AgentRepo == nil || r.AgentID == "" || !r.WAG.Valid() {
		return true, nil
	}
	current, err := deps.WAG.WAGTokenCurrent(ctx, tenantID, r.WAG.ProviderID, r.WAG.ProviderRevision)
	if err != nil || !current {
		return !current, err
	}
	return issuingAgentsRevoked(ctx, deps, tenantID, r, issuedAt)
}

// issuingAgentsRevoked は、発行時の Agent のどれかが削除済みか Active でないか、その失効エポックが発行より
// 後にあるかを判定する (REQ-OAUTH2-012)。
func issuingAgentsRevoked(ctx context.Context, deps IntrospectDeps, tenantID string, r *oauthports.IntrospectionResult, issuedAt time.Time) (bool, error) {
	for _, agentID := range oauthdomain.MergeAgentChain([]string{r.AgentID}, r.AgentChain) {
		agent, err := deps.AgentRepo.FindByID(ctx, tenantID, agentID)
		if err != nil {
			return false, err
		}
		if agent == nil || !agent.IsActive() {
			return true, nil
		}
		if revoked, err := epochSupersedes(ctx, deps, tenantID, agentID, issuedAt); err != nil || revoked {
			return revoked, err
		}
	}
	return false, nil
}

// userRevoked は、サブジェクトの User がいないか Active でないか、失効エポックが発行より後にあるかを
// 判定する (REQ-SHAREDSIGNALS-012)。物理削除はエポックの行も消すので、不在を失効として扱う。
func userRevoked(ctx context.Context, deps IntrospectDeps, tenantID, sub string, issuedAt time.Time) (bool, error) {
	if deps.Users == nil || deps.Clients == nil {
		return false, nil
	}
	isUser, err := isUserSubject(ctx, deps.Clients, tenantID, sub)
	if err != nil || !isUser {
		return false, err
	}
	user, err := deps.Users.FindBySub(ctx, sub)
	if err != nil {
		return false, err
	}
	if user == nil || user.TenantID != tenantID || !user.IsActive() {
		return true, nil
	}
	if deps.UserEpochs == nil {
		return false, nil
	}
	epoch, err := deps.UserEpochs.FindByUser(ctx, tenantID, sub)
	if err != nil {
		return false, err
	}
	return epoch != nil && epoch.Supersedes(issuedAt), nil
}

// delegationWithdrawn は、利用者を代行するトークンの発行時の Agent のどれかについて、本人の
// 付与がもうトークンを許さないかを判定する (REQ-OAUTH2-061)。失効エポックは Agent 単位で、
// 進めると他の利用者の代行まで止まるので使わない。granted_at より前の発行を無効にするのは、
// 撤回の後の再付与で古いトークンを復活させないためである。
func delegationWithdrawn(ctx context.Context, deps IntrospectDeps, tenantID string, r *oauthports.IntrospectionResult, issuedAt time.Time) (bool, error) {
	agents := oauthdomain.MergeAgentChain([]string{r.AgentID}, r.AgentChain)
	if len(r.Act) == 0 || len(agents) == 0 {
		return false, nil
	}
	user, err := isUserSubject(ctx, deps.Clients, tenantID, r.Sub)
	if err != nil || !user {
		return false, err
	}
	if deps.Consents == nil {
		return true, nil
	}
	now := clock.Now()
	scopes := strings.Fields(r.Scope)
	// Agent 自身が交換して得たトークンは付与だけで確かめ、Gateway が引き継いだトークンだけ同意も見る。
	var direct agentConsent
	if original := originalActor(r.Act); original != r.ClientID {
		if direct, err = consentToAgentClient(ctx, deps.Consents, deps.AgentRepo, tenantID, r.Sub, original); err != nil {
			return false, err
		}
	}
	for _, agentID := range agents {
		grant, err := deps.Consents.FindAgentDelegation(ctx, tenantID, r.Sub, agentID)
		if err != nil {
			return false, err
		}
		if !slices.ContainsFunc(direct.grants(grant, agentID), func(c *oauthdomain.Consent) bool {
			return c.PermitsDelegation(scopes, now) && !issuedAt.Before(c.GrantedAt.Truncate(time.Second))
		}) {
			return true, nil
		}
	}
	return false, nil
}

// isUserSubject は、トークンのサブジェクトが代行される利用者かを判定する。client_credentials の
// トークンのサブジェクトはクライアント自身で、交換の後は別のクライアントのトークンになるので、
// sub と client_id の比較では見分けられない。登録されたクライアントでなければ利用者として扱い、
// 付与を求める側に倒す。
func isUserSubject(ctx context.Context, clients oauthports.OAuth2ClientRepository, tenantID, sub string) (bool, error) {
	if sub == "" {
		return false, nil
	}
	if clients == nil {
		return true, nil
	}
	client, err := clients.FindByID(ctx, tenantID, sub)
	if err != nil {
		return false, err
	}
	return client == nil, nil
}

func epochSupersedes(ctx context.Context, deps IntrospectDeps, tenantID, agentID string, issuedAt time.Time) (bool, error) {
	if deps.RevocationEpochRepo == nil {
		return false, nil
	}
	epoch, err := deps.RevocationEpochRepo.FindByAgent(ctx, tenantID, agentID)
	if err != nil {
		return false, err
	}
	return epoch != nil && epoch.Supersedes(issuedAt), nil
}

// RevocationCheckingIntrospector は、署名と期限だけを確かめる TokenIntrospector に
// AccessTokenIsRevoked を重ね、失効したトークンを Active=false として返す。トークン交換の
// subject_token と actor_token は、この形で /introspect と同じ判定を通る (RFC8693-SUBJECT-TOKEN)。
type RevocationCheckingIntrospector struct {
	Deps IntrospectDeps
}

func (i RevocationCheckingIntrospector) IntrospectAccessToken(ctx context.Context, token string) (*oauthports.IntrospectionResult, error) {
	r, err := i.Deps.Introspector.IntrospectAccessToken(ctx, token)
	if err != nil || r == nil || !r.Active {
		return r, err
	}
	revoked, err := AccessTokenIsRevoked(ctx, i.Deps, r, clock.Now())
	if err != nil {
		return nil, err
	}
	if revoked {
		return &oauthports.IntrospectionResult{Active: false}, nil
	}
	return r, nil
}

// IntrospectToken はアクセストークンとリフレッシュトークンの両方を探す。ヒントは探す
// 順序だけを決め、ヒントの種類で見つからなければ残りの種類も探す (RFC7662-HINT-MISS)。
// `access_token` 以外のヒント (省略、`refresh_token`、未知の値) はリフレッシュトークンから
// 探す (RFC7662-HINT-UNKNOWN)。
func IntrospectToken(ctx context.Context, deps IntrospectDeps, in IntrospectInput, now time.Time) (*IntrospectionResponse, error) {
	if now.IsZero() {
		now = clock.Now()
	}
	if in.TokenTypeHint == "access_token" {
		resp, err := introspectAccessToken(ctx, deps, in.Token, now)
		if err != nil || resp.Active {
			return resp, err
		}
		refresh, found, err := introspectRefreshToken(ctx, deps, in.Token, now)
		if err != nil || found {
			return refresh, err
		}
		return resp, nil
	}
	resp, found, err := introspectRefreshToken(ctx, deps, in.Token, now)
	if err != nil || found {
		return resp, err
	}
	return introspectAccessToken(ctx, deps, in.Token, now)
}

// introspectRefreshToken は、ストアにレコードがあれば found=true とその応答を返す。
// レコードがあれば無効でも found=true にし、アクセストークンとしては探させない。
func introspectRefreshToken(ctx context.Context, deps IntrospectDeps, token string, now time.Time) (*IntrospectionResponse, bool, error) {
	rec, err := deps.RefreshStore.FindByHash(ctx, oauthdomain.HashRefreshToken(token))
	if err != nil {
		return nil, false, err
	}
	if rec == nil {
		return nil, false, nil
	}
	if rec.TenantID != tenantports.TenantID(ctx) {
		return &IntrospectionResponse{Active: false}, true, nil
	}
	active := !rec.Revoked && !rec.Rotated && now.Before(rec.AbsoluteExpiresAt)
	if !active {
		return &IntrospectionResponse{Active: false}, true, nil
	}
	withdrawn, err := applicationUseWithdrawn(ctx, deps.Applications, deps.Delegation, deps.Clients, rec.TenantID, rec.ClientID, rec.UserID, optionalResource(rec.Resource))
	if err != nil {
		return nil, false, err
	}
	if withdrawn {
		return &IntrospectionResponse{Active: false}, true, nil
	}
	resp := &IntrospectionResponse{
		Active:   true,
		Scope:    strings.Join(rec.Scopes, " "),
		ClientID: rec.ClientID,
		Sub:      rec.UserID,
		Iat:      rec.IssuedAt.Unix(),
		Exp:      rec.ExpiresAt.Unix(),
		JTI:      rec.ID,
		// リフレッシュトークンは act を持たないので direct か autonomous になる。
		// 同じ導出関数を通し、トークン種別ごとに規則が分かれないようにする。
		DelegationMode: oauthdomain.DeriveDelegationMode(oauthdomain.DelegationSubject{
			Sub: rec.UserID, ClientID: rec.ClientID,
		}),
	}
	if rec.SenderConstraint != nil {
		resp.CNF = map[string]string{}
		if rec.SenderConstraint.JKT != "" {
			resp.CNF["jkt"] = rec.SenderConstraint.JKT
		}
		if rec.SenderConstraint.X5TS256 != "" {
			resp.CNF["x5t#S256"] = rec.SenderConstraint.X5TS256
		}
	}
	return resp, true, nil
}

func introspectAccessToken(ctx context.Context, deps IntrospectDeps, token string, now time.Time) (*IntrospectionResponse, error) {
	r, err := deps.Introspector.IntrospectAccessToken(ctx, token)
	if err != nil {
		return nil, err
	}
	revoked, err := AccessTokenIsRevoked(ctx, deps, r, now)
	if err != nil {
		return nil, err
	}
	if revoked {
		return &IntrospectionResponse{Active: false}, nil
	}
	resp := &IntrospectionResponse{
		Active:               r.Active,
		Scope:                r.Scope,
		ClientID:             r.ClientID,
		Sub:                  r.Sub,
		Aud:                  r.Aud,
		Exp:                  r.Exp,
		Iat:                  r.Iat,
		JTI:                  r.JTI,
		Act:                  r.Act,
		AuthorizationDetails: r.AuthorizationDetails,
	}
	// 立場を語るのは active なトークンだけにする。失効したトークンにモードが付くと、
	// リソースサーバーが active の確認を飛ばして立場だけを読む余地ができる。
	if r.Active {
		// 提示形式は送信者制約から導く。active でないトークンには何も付けない
		// (RFC 7662 §2.2)。制約なしの提示形式は Bearer なので、無条件に代入すると
		// 失効したトークンの応答まで値を運んでしまう。
		resp.TokenType = oauthdomain.PresentationTokenType(r.SenderConstraint)
		resp.Workload = r.Workload
		if r.WAG != nil {
			resp.PrincipalType, resp.AgentID, resp.FromWAG = r.PrincipalType, r.AgentID, true
		}
		resp.DelegationMode = oauthdomain.DeriveDelegationMode(oauthdomain.DelegationSubject{
			Sub: r.Sub, ClientID: r.ClientID, PrincipalType: r.PrincipalType, Act: r.Act,
		})
	}
	if r.SenderConstraint != nil {
		resp.CNF = map[string]string{}
		if r.SenderConstraint.JKT != "" {
			resp.CNF["jkt"] = r.SenderConstraint.JKT
		}
		if r.SenderConstraint.X5TS256 != "" {
			resp.CNF["x5t#S256"] = r.SenderConstraint.X5TS256
		}
	}
	return resp, nil
}
