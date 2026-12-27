package usecases

import (
	"context"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
)

// ApplicationUse は、発行済みのトークンの利用者が、クライアントに関連付いた Application を使い
// 続けてよいかを答える (REQ-APPLICATION-022)。判定は Application が所有し、組み立て地点が結ぶ。
type ApplicationUse interface {
	AllowsContinuedUse(ctx context.Context, tenantID string, bindingType appdomain.ApplicationProtocolType, bindingKey, sub string) (bool, error)
	oauthusecases.BoundApplicationStatus
}

// applicationUseWithdrawn は、利用者をサブジェクトとするトークンのクライアントの Application が
// 無効か、利用者の割り当てがないかを判定する (REQ-OAUTH2-116)。対象は認可エンドポイントの割り当ての
// 関門と同じにし、サブジェクトがクライアントのトークンと first-party のクライアントは確かめない。
// 停止をイベントで失効へ写さず使用のたびに読むので、再び有効にすれば同じトークンが通る。
// Agent に束縛したクライアントのトークンは、割り当ての代わりに、宛先 resource の MCP サーバーの割当で判定する。
func applicationUseWithdrawn(ctx context.Context, apps ApplicationUse, delegation AgentDelegation, clients oauthports.OAuth2ClientRepository, tenantID, clientID, sub, resource string) (bool, error) {
	if (apps == nil && delegation.Agents == nil) || clientID == "" {
		return false, nil
	}
	user, err := isUserSubject(ctx, clients, tenantID, sub)
	if err != nil || !user {
		return false, err
	}
	if clients != nil {
		client, err := clients.FindByID(ctx, tenantID, clientID)
		if err != nil {
			return false, err
		}
		if client != nil && client.FirstParty {
			return false, nil
		}
	}
	agent, err := delegation.Agent(ctx, tenantID, clientID)
	if err != nil {
		return false, err
	}
	if agent != nil {
		allowed, err := delegation.AllowsAccessTokenUse(ctx, agent, clientID, sub, resource)
		return err == nil && !allowed, err
	}
	return unboundUseWithdrawn(ctx, apps, delegation, tenantID, clientID, sub, resource)
}

// unboundUseWithdrawn は、Agent に束縛していないクライアントのトークンの使用を止めるかを、クライアントの結び付き
// (REQ-OAUTH2-147) と利用者の割り当てで判定する。
func unboundUseWithdrawn(ctx context.Context, apps ApplicationUse, delegation AgentDelegation, tenantID, clientID, sub, resource string) (bool, error) {
	if allowed, err := delegation.AllowsUnboundUse(ctx, tenantID, clientID, resource); err != nil || !allowed {
		return err == nil, err
	}
	return applicationWithdrawn(ctx, apps, tenantID, clientID, sub)
}

func applicationWithdrawn(ctx context.Context, apps ApplicationUse, tenantID, clientID, sub string) (bool, error) {
	if apps == nil {
		return false, nil
	}
	allowed, err := apps.AllowsContinuedUse(ctx, tenantID, appdomain.ApplicationProtocolOIDC, clientID, sub)
	return err == nil && !allowed, err
}

// refreshApplicationWithdrawn は、リフレッシュの対象の利用者がクライアントの Application を使い
// 続けられないかを判定する。リフレッシュトークンは利用者のグラントでだけ発行するので、サブジェクトの
// 種類は確かめない。
func refreshApplicationWithdrawn(ctx context.Context, apps ApplicationUse, delegation AgentDelegation, tenantID string, client *oauthdomain.OAuth2Client, sub, resource string) (bool, error) {
	if client.FirstParty {
		return false, nil
	}
	agent, err := delegation.Agent(ctx, tenantID, client.ClientID)
	if err != nil {
		return false, err
	}
	if agent != nil {
		allowed, err := delegation.AllowsRefresh(ctx, agent, client.ClientID, sub, resource)
		return err == nil && !allowed, err
	}
	return unboundUseWithdrawn(ctx, apps, delegation, tenantID, client.ClientID, sub, resource)
}

// tokenResource は、resource indicator で一つの接続先へ束縛したトークンの接続先を返す。
func tokenResource(aud []string) string {
	if len(aud) == 1 {
		return aud[0]
	}
	return ""
}

// optionalResource は保存した resource indicator を文字列で返す。
func optionalResource(resource *string) string {
	if resource == nil {
		return ""
	}
	return *resource
}
