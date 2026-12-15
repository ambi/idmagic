package usecases

import (
	"context"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
)

// ApplicationUse は、発行済みのトークンの利用者が、クライアントに関連付いた Application を使い
// 続けてよいかを答える (REQ-APPLICATION-022)。判定は Application が所有し、組み立て地点が結ぶ。
type ApplicationUse interface {
	AllowsContinuedUse(ctx context.Context, tenantID string, bindingType appdomain.ApplicationProtocolType, bindingKey, sub string) (bool, error)
}

// applicationUseWithdrawn は、利用者をサブジェクトとするトークンのクライアントの Application が
// 無効か、利用者の割り当てがないかを判定する (REQ-OAUTH2-116)。対象は認可エンドポイントの割り当ての
// 関門と同じにし、サブジェクトがクライアントのトークンと first-party のクライアントは確かめない。
// 停止をイベントで失効へ写さず使用のたびに読むので、再び有効にすれば同じトークンが通る。
func applicationUseWithdrawn(ctx context.Context, apps ApplicationUse, clients oauthports.OAuth2ClientRepository, tenantID, clientID, sub string) (bool, error) {
	if apps == nil || clientID == "" {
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
	return clientApplicationWithdrawn(ctx, apps, tenantID, clientID, sub)
}

// clientApplicationWithdrawn は、利用者とクライアントが確定した後の Application の問い合わせである。
func clientApplicationWithdrawn(ctx context.Context, apps ApplicationUse, tenantID, clientID, sub string) (bool, error) {
	allowed, err := apps.AllowsContinuedUse(ctx, tenantID, appdomain.ApplicationProtocolOIDC, clientID, sub)
	if err != nil {
		return false, err
	}
	return !allowed, nil
}

// refreshApplicationWithdrawn は、リフレッシュの対象の利用者がクライアントの Application を使い
// 続けられないかを判定する。リフレッシュトークンは利用者のグラントでだけ発行するので、サブジェクトの
// 種類は確かめない。
func refreshApplicationWithdrawn(ctx context.Context, apps ApplicationUse, tenantID string, client *oauthdomain.OAuth2Client, sub string) (bool, error) {
	if apps == nil || client.FirstParty {
		return false, nil
	}
	return clientApplicationWithdrawn(ctx, apps, tenantID, client.ClientID, sub)
}
