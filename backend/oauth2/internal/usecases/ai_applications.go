package usecases

import (
	"context"
	"errors"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	appdomain "github.com/ambi/idmagic/backend/application/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	policydomain "github.com/ambi/idmagic/backend/signinpolicy/domain"
)

// AIApplicationGate は、AI アプリとして許可したアプリケーションを、割り当ての代わりに接続先の割当で
// 判定するための Application の口である (REQ-OAUTH2-122、REQ-APPLICATION-011)。Application の
// AccessGate が実装し、組み立て地点が結ぶ。
type AIApplicationGate interface {
	// ApplicationIDForBinding は binding が属する Application の ID を返す。カタログ外なら空を返す。
	ApplicationIDForBinding(ctx context.Context, tenantID string, bindingType appdomain.ApplicationProtocolType, bindingKey string) (string, error)
	// OIDCApplicationIDs は、ids のうち同じテナントの OIDC のアプリケーションの ID を返す。
	OIDCApplicationIDs(ctx context.Context, tenantID string, ids []string) (map[string]bool, error)
	// EvaluateApplicationAccessWithoutAssignment は、アプリケーションの状態とサインインポリシーだけを評価する。
	EvaluateApplicationAccessWithoutAssignment(
		ctx context.Context, tenantID string, bindingType appdomain.ApplicationProtocolType, bindingKey, sub string,
		authn policydomain.SignInAuthentication, clientIP string,
	) (appdomain.ApplicationAccessDecision, error)
	// AllowsContinuedUseWithoutAssignment は、アプリケーションが有効かだけを答える。
	AllowsContinuedUseWithoutAssignment(ctx context.Context, tenantID string, bindingType appdomain.ApplicationProtocolType, bindingKey string) (bool, error)
}

// AIApplications は、クライアントが AI アプリかを見分け、AI アプリのトークンを接続先の割当で判定する。
// Gate か Servers か Relations のどれかがなければ、どのクライアントも AI アプリとして扱わない。その場合は
// 呼び出し側がアプリケーションの割り当てで判定するので、割当のない利用者へ退避して許可することはない。
type AIApplications struct {
	Gate      AIApplicationGate
	Servers   oauthports.McpResourceServerRepository
	Relations accessports.RelationChecker
}

// AIAccess は AI アプリの判定の結果である。Application が空なら AI アプリではない。
// Error が空でなければ、その OAuth のエラーで拒否する。
type AIAccess struct {
	Application string
	Error       string
}

// AI は AI アプリと判定したかを返す。
func (a AIAccess) AI() bool { return a.Application != "" }

var errAIApplicationsUnavailable = errors.New("ai application relations are unavailable")

func (a AIApplications) wired() bool {
	return a.Gate != nil && a.Servers != nil
}

// Application は、クライアントがどれかの接続先で AI アプリとして許可されたアプリケーションに属すれば、
// その ID と許可した接続先を返す。属さなければ空を返す。
func (a AIApplications) Application(ctx context.Context, tenantID, clientID string) (string, []*oauthdomain.McpResourceServer, error) {
	if !a.wired() || clientID == "" {
		return "", nil, nil
	}
	applicationID, err := a.Gate.ApplicationIDForBinding(ctx, tenantID, appdomain.ApplicationProtocolOIDC, clientID)
	if err != nil || applicationID == "" {
		return "", nil, err
	}
	servers, err := a.Servers.ListAll(ctx, tenantID)
	if err != nil {
		return "", nil, err
	}
	var allowing []*oauthdomain.McpResourceServer
	for _, server := range servers {
		if server.AllowsAIApplication(applicationID) {
			allowing = append(allowing, server)
		}
	}
	if len(allowing) == 0 {
		return "", nil, nil
	}
	return applicationID, allowing, nil
}

// Check は、AI アプリのクライアントについて、resource がそのアプリケーションを許可した Active な接続先を指し、
// 利用者がその接続先に割当を持つかを確かめる (REQ-OAUTH2-122)。AI アプリでなければ空の結果を返す。
// 段階は累積なので、use_read の判定はどの段階の割当も含む。読み取りの失敗は error として返し、許可へ倒さない。
func (a AIApplications) Check(ctx context.Context, tenantID, clientID, sub, resource string) (AIAccess, error) {
	applicationID, servers, err := a.Application(ctx, tenantID, clientID)
	if err != nil || applicationID == "" {
		return AIAccess{}, err
	}
	access := AIAccess{Application: applicationID}
	if resource == "" {
		access.Error = "invalid_target"
		return access, nil
	}
	var server *oauthdomain.McpResourceServer
	for _, candidate := range servers {
		if candidate.Resource == resource && candidate.IsActive() {
			server = candidate
			break
		}
	}
	if server == nil {
		access.Error = "access_denied"
		return access, nil
	}
	if a.Relations == nil {
		return AIAccess{}, errAIApplicationsUnavailable
	}
	decision, err := a.Relations.CheckRelation(ctx, accessports.RelationCheck{
		TenantID: tenantID, ResourceType: spec.ResourceTypeMcpOperation, ResourceID: server.ID, Relation: spec.RelationMcpUseRead,
		Subject: accessports.PrincipalRef{Type: "user", ID: sub},
	})
	if err != nil {
		return AIAccess{}, err
	}
	if !decision.Permitted {
		access.Error = "access_denied"
	}
	return access, nil
}
