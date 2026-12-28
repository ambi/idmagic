package usecases

import (
	"context"
	"errors"
	"time"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	agentusecases "github.com/ambi/idmagic/idmagic/idmanagement/agent/usecases"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// AgentIssuanceDeps holds what ResolveIssuableAgent needs. Either repository
// being nil skips the corresponding gate, mirroring this codebase's other
// nil-skips-enforcement ports (lightweight wiring that never composes
// IdManagement).
type AgentIssuanceDeps struct {
	AgentRepo agentports.AgentRepository
	UserRepo  userports.UserRepository
	// GroupRepo は所有者の Group のメンバーを読む先である。nil の配線では、Group が所有する Agent への発行を拒否する。
	GroupRepo groupports.GroupRepository
	// Emit は区分を根拠とした拒否を監査へ流す。nil の配線では拒否そのものは変わらず、
	// 記録だけが落ちる。
	Emit func(spec.DomainEvent)
}

// ResolveIssuableAgent は clientID に束縛された Agent を、新しいトークンを発行して
// よい場合にだけ返す (REQ-OAUTH2-046)。束縛が無い client では (nil, nil) を返し、
// 所有者の解決も行わない。
//
// 発行を止める条件は 2 つある。Agent 自身が Active でない (kill-switch / 無効化) 場合と、
// 所有者がオフボードされている場合である。後者は Agent の status を書き換える一度きりの
// 状態遷移ではなく、発行のたびの評価として実装する。所有者の停止に伴う Agent の無効化
// (REQ-IDMANAGEMENT-081) を行う反応が届かなかった配備でも、ガードを失わないための安全網で
// ある。所有者が復帰しても、無効化した Agent は Disabled のまま発行を再開しない。所有者を
// 解決できない場合 (ハード削除) も fail-closed で拒否する。
//
// 既に発行済みのトークンはこの評価では止まらない。それは発行時の Agent の状態と
// SharedSignals の失効エポックが受け持つ (AccessTokenIsRevoked)。
func ResolveIssuableAgent(ctx context.Context, deps AgentIssuanceDeps, clientID string) (*agentdomain.Agent, error) {
	if deps.AgentRepo == nil {
		return nil, nil
	}
	tenantID := tenantports.TenantID(ctx)
	agent, err := deps.AgentRepo.FindByClientID(ctx, tenantID, clientID)
	if err != nil || agent == nil {
		return nil, err
	}
	if !agent.IsActive() {
		return nil, NewOAuthError("invalid_client", "agent is disabled or killed")
	}
	active, err := AgentOwnerIsActive(ctx, deps.UserRepo, deps.GroupRepo, agent)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, NewOAuthError("invalid_client", "agent owner is offboarded")
	}
	return agent, nil
}

// RejectAgentClientWithoutKeyProof は、client が Agent に束縛されていて、その認証方式とグラントの
// 組が Agent のクライアントに許すものでない場合に invalid_client を返す (REQ-OAUTH2-055)。
// 共有シークレットはどのグラントも、公開クライアントはユーザーの代理以外を拒否する。
// 束縛が無い client では何もしない。
//
// 束縛の作成時にも同じ条件で拒否しているが、束縛の後でクライアントの認証方式を
// 変えられるので、トークン要求ごとのこの判定を正とする。Agent を解決しないグラント
// (認可コード、リフレッシュトークン、device_code) も Agent のクライアントの認証である
// ことは変わらないため、呼び出し元はグラントの分岐より前で一度だけ呼ぶ。
//
// 応答は Agent の状態や所有者による拒否と同じ invalid_client にし、束縛の有無を外部へ
// 区別させない。区別は AgentClientAuthenticationRejected にだけ残す。
func RejectAgentClientWithoutKeyProof(
	ctx context.Context, deps AgentIssuanceDeps, client *oauthdomain.OAuth2Client, grantType string, now time.Time,
) error {
	if deps.AgentRepo == nil || client.AgentGrantAllowed(spec.GrantType(grantType)) {
		return nil
	}
	tenantID := tenantports.TenantID(ctx)
	agent, err := deps.AgentRepo.FindByClientID(ctx, tenantID, client.ClientID)
	var agentID string
	if unknown, ok := errors.AsType[*agentdomain.UnknownStoredKindError](err); ok {
		agentID = unknown.AgentID
	} else {
		if err != nil || agent == nil {
			return err
		}
		agentID = agent.ID
	}
	emit(deps.Emit, &oauthdomain.AgentClientAuthenticationRejected{
		At: now, TenantID: tenantID, AgentID: agentID, ClientID: client.ClientID,
		TokenEndpointAuthMethod: string(client.TokenEndpointAuthMethod), GrantType: grantType,
	})
	return NewOAuthError("invalid_client", "agent clients must authenticate with private_key_jwt, tls_client_auth, spiffe_jwt, or federated_jwt")
}

// IssuerForRequestingAgent は、トークンを要求したクライアントに束縛された Agent を、発行する
// すべてのアクセストークンの agent_chain へ加える発行器を返す (REQ-OAUTH2-012)。束縛した
// Agent のないクライアント (agentID == "") には issuer をそのまま返す。
//
// グラントごとのユースケースではなく発行器で加えるのは、送信者制約と同じく、グラントを
// 足すたびに同じ記録を書き写さずに済ませ、書き忘れた経路だけ解除後の失効を見落とすことを
// 防ぐためである。
func IssuerForRequestingAgent(issuer oauthports.TokenIssuer, agentID string) oauthports.TokenIssuer {
	if agentID == "" {
		return issuer
	}
	return requestingAgentIssuer{TokenIssuer: issuer, agentID: agentID}
}

type requestingAgentIssuer struct {
	oauthports.TokenIssuer
	agentID string
}

func (i requestingAgentIssuer) SignAccessToken(ctx context.Context, in oauthports.AccessTokenInput) (string, string, error) {
	in.AgentChain = oauthdomain.MergeAgentChain([]string{i.agentID}, in.AgentChain)
	return i.TokenIssuer.SignAccessToken(ctx, in)
}

// EmitForRequestingAgent は、トークンを要求したクライアントに束縛された Agent を、アクセストークンの発行の
// 監査へ加える発行先を返す (REQ-OAUTH2-122)。ユースケースが Agent を記録済みならそのまま流す。
// IssuerForRequestingAgent と同じ理由で、グラントごとに書き写さない。
func EmitForRequestingAgent(emit func(spec.DomainEvent), agentID string) func(spec.DomainEvent) {
	if emit == nil || agentID == "" {
		return emit
	}
	return func(event spec.DomainEvent) {
		if issued, ok := event.(*oauthdomain.AccessTokenIssued); ok && issued.AgentID == "" {
			recorded := *issued
			recorded.AgentID = agentID
			event = &recorded
		}
		emit(event)
	}
}

// AgentOwnerIsActive は agent の所有者がオフボードされていないかを返す。所有者を
// 解決できない場合 (ハード削除、別テナント) は false で、fail-closed に倒す。
// userRepo が nil の配線では判定を行わず true を返す。
//
// ResolveIssuableAgent が client_id から Agent を引く経路とは別に、既に Agent を
// 手元に持っている発行経路 (CIBA の auth_req_id 交換など) が、自身の段に合った
// OAuth error code を選べるように分けてある。
func AgentOwnerIsActive(ctx context.Context, userRepo userports.UserRepository, groupRepo groupports.GroupRepository, agent *agentdomain.Agent) (bool, error) {
	if userRepo == nil || agent == nil {
		return true, nil
	}
	return agentusecases.AgentOwners{Users: userRepo, Groups: groupRepo}.Active(ctx, agent)
}

// AgentRequiresHumanApproval は agent が人間の承認を記録する経路からしかトークンを
// 得られない区分かを返す (REQ-OAUTH2-050)。承認を記録するのは現在 CIBA だけで、
// client_credentials・トークン交換・ワークロード ID による交換は true の Agent
// に対して拒否する。束縛された Agent がない client (agent == nil) は対象外。
//
// 判定は Supervised との一致ではなく Autonomous の否定で書く。区分に既知でない値が
// 入った場合 (データ破損、将来の区分追加) に、承認不要側へ倒れないためである。
//
// ResolveIssuableAgent には含めない。CIBA の StartApproval も同じ関数を通っており、
// そこは Supervised を通してよい唯一の経路だからである。
func AgentRequiresHumanApproval(agent *agentdomain.Agent) bool {
	return agent != nil && agent.Kind != idmdomain.AgentKindAutonomous
}

// ResolveIssuableAgentWithoutApproval は ResolveIssuableAgent の判定に区分のゲートを
// 重ね、人間の承認を記録しない発行経路 (client_credentials、トークン交換、ワークロード
// ID 連携による交換) が使ってよい Agent だけを返す。
func ResolveIssuableAgentWithoutApproval(
	ctx context.Context, deps AgentIssuanceDeps, clientID, grantType string, now time.Time,
) (*agentdomain.Agent, error) {
	agent, err := ResolveIssuableAgent(ctx, deps, clientID)
	if err != nil {
		if refusal := RejectUnknownAgentKind(ctx, deps.Emit, err, clientID, grantType, now); refusal != nil {
			return nil, refusal
		}
		return nil, err
	}
	if err := RejectAgentIssuanceWithoutApproval(ctx, deps.Emit, agent, clientID, grantType, now); err != nil {
		return nil, err
	}
	return agent, nil
}

// RejectAgentIssuanceWithoutApproval は既に手元にある Agent へ同じ区分のゲートを適用する。
// client_id から Agent を引かない経路 (ワークロード ID の grant、subject_token が
// 名指す Agent) のためにある。
//
// 拒否は RFC 6749 の unauthorized_client (認証済みクライアントがその grant type を使う
// 権限を持たない) とする。この事実そのものであり、Agent 自身の状態や所有者を理由とする
// invalid_client (REQ-OAUTH2-046) と監査上も区別できる。
func RejectAgentIssuanceWithoutApproval(
	ctx context.Context, emitFn func(spec.DomainEvent), agent *agentdomain.Agent, clientID, grantType string, now time.Time,
) error {
	if !AgentRequiresHumanApproval(agent) {
		return nil
	}
	return rejectApprovalRequired(ctx, emitFn, agent.ID, agent.Kind, clientID, grantType, now)
}

// RejectUnknownAgentKind は、保存済みの区分が未知だったトークン要求を承認が必要な側へ倒す。
// ほかの読み取りエラーの処理は呼び出し元に委ねる。
func RejectUnknownAgentKind(
	ctx context.Context, emitFn func(spec.DomainEvent), lookupErr error, clientID, grantType string, now time.Time,
) *OAuthError {
	unknown, ok := errors.AsType[*agentdomain.UnknownStoredKindError](lookupErr)
	if !ok {
		return nil
	}
	return rejectApprovalRequired(ctx, emitFn, unknown.AgentID, unknown.Kind, clientID, grantType, now)
}

func rejectApprovalRequired(
	ctx context.Context, emitFn func(spec.DomainEvent), agentID string, kind idmdomain.AgentKind, clientID, grantType string, now time.Time,
) *OAuthError {
	emit(emitFn, &oauthdomain.AgentApprovalRequired{
		At: now, TenantID: tenantports.TenantID(ctx), AgentID: agentID,
		ClientID: clientID, Kind: string(kind), GrantType: grantType,
	})
	return NewOAuthError("unauthorized_client", "supervised agent requires human approval")
}
