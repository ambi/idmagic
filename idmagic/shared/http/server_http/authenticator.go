package server_http

import (
	"github.com/ambi/idmagic/idmagic/apitoken"
	apitokenports "github.com/ambi/idmagic/idmagic/apitoken/ports"
	"github.com/ambi/idmagic/idmagic/oauth2"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
)

// newAuthenticator は、管理 API と account API の認証を、各モジュールのアダプターを結んで
// 組み立てる。apiTokens が nil なら、管理発行の API アクセストークンを無効として扱う。
func newAuthenticator(d Deps, apiTokens apitokenports.Authenticator) *support.Authenticator {
	authenticator := &support.Authenticator{
		Sessions: d.Authentication.SessionAuthentications(),
		// 制御面の操作の認証の保証 (REQ-SYSTEM-033)。配線を欠くと制御面の要求をすべて拒否する。
		Privileged: d.Authentication.PrivilegedAuthentications(),
	}
	if d.OAuth2.TokenIntrospector != nil {
		// admin / account portal の Bearer にも /introspect と同じ失効判定を通す (REQ-OAUTH2-047)。
		authenticator.AccessTokens = d.OAuth2.ResourceAccessTokens(
			d.IdManagement.AgentRepo, d.SharedSignals.RevocationEpochRepo,
			d.IdManagement.UserRepo, d.SharedSignals.UserRevocationEpochRepo,
			applicationUse(d),
		)
	}
	if apiTokens != nil {
		authenticator.ApiTokens = apitoken.ResourceAuthenticator(apiTokens)
	}
	if d.IdManagement.UserRepo != nil {
		authenticator.Principals = d.IdManagement.Principals()
	}
	return authenticator
}

// applicationUse は、発行済みのトークンの使用時に、クライアントの Application の状態と利用者の
// 割り当てを確かめる判定を返す (REQ-OAUTH2-116)。使用時にはサインインポリシーを評価しないので、
// ポリシーの保存先は結ばない。
func applicationUse(d Deps) oauth2.ApplicationUse {
	return d.Application.Gate(d.IdManagement.GroupRepo, nil, nil, nil)
}
