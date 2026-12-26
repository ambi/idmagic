// Package http は WsFederation モジュールの HTTP アダプタ。
//
// WS-Federation passive requestor profile のブラウザエンドポイントを所有する。
// 共有基盤 support.Deps を受け取り、shared/handlers_http/server から tenant 解決済みグループに登録される。
package handlers_http

import (
	"context"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"
	claimports "github.com/ambi/idmagic/idmagic/claimmapping/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	samltoken "github.com/ambi/idmagic/idmagic/shared/security/tokens_saml"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"

	"github.com/labstack/echo/v5"
)

// Deps は WS-Federation HTTP ハンドラが必要とする依存。
type Deps struct {
	support.Deps
	*support.Authenticator
	ApplicationGate
	Sessions
	SecondFactors SecondFactorSteps

	WsFedRPRepo       wsfedports.WsFedRelyingPartyRepository
	EntraObservations wsfedports.EntraFederationObservationRepository
	// EntraRealms は、ドメインの解除の前に Entra の送り先を確かめる。nil なら探索を無効として扱う。
	EntraRealms          wsfedports.EntraRealmDiscovery
	UserRepo             userports.UserRepository
	FederationSigner     samltoken.SignerProvider
	MessageIDReplayStore wsfedports.MessageIDReplayStore
	// Passwords は UsernameToken を、対話のログインと同じ試行の制限と監査で認証する。
	// Authentication が所有し、組み立て地点が結ぶ。
	Passwords           signinports.PasswordAuthenticator
	AttrSchemaRepo      claimports.TenantAttributeSchemaRepo
	IdentifierValidator func(context.Context, string, wsfeddomain.UsernameTokenIdentifier) (bool, error)
	// SourceOwnership は取り込み元の管理下の User を選ぶ。Sourcing が所有し、組み立て地点が結ぶ。
	// 取り込み元のない構成では nil であり、Entra の構成は取り込み元の User を示さない。
	SourceOwnership userports.UserSourceOwnershipGuard
}

// Sessions は、パッシブサインインが読み、サインアウトが失効させるログインセッションである。
// Authentication が所有し、組み立て地点が結ぶ。
type Sessions struct {
	AuthnResolver  authdomain.AuthenticationContextResolver
	SessionManager SessionRevoker
	// NegotiatePassive は Authentication の任意の認証方式を試す。未構成なら nil である。
	NegotiatePassive func(*echo.Context, string, bool) (bool, error)
}

// SecondFactorSteps は、Entra が MFA を求めた要求で、既存のセッションに第二要素の照合を求める操作である。
// 対話のログインを所有する Authentication が満たし、組み立て地点が結ぶ。
type SecondFactorSteps interface {
	SecondFactorMethods(c *echo.Context, sub string) []string
	// RequireSecondFactor はセッションを第二要素の照合の待ちにして Cookie を発行する。
	// セッションが失効していれば nil を返す。
	RequireSecondFactor(ctx context.Context, c *echo.Context, sessionID string) (*authdomain.AuthenticationContext, error)
	PendingPath(c *echo.Context, authn *authdomain.AuthenticationContext) string
}

// SessionRevoker はログアウトで、cookie が指すログインセッションを失効させる。Authentication の
// SessionManager が満たし、組み立て地点が渡す。
type SessionRevoker interface {
	Revoke(ctx context.Context, cookieHeader string) error
}

// RegisterRoutes は WS-Federation passive のエンドポイントを登録する。
func RegisterRoutes(g *echo.Group, d Deps) {
	g.GET("/wsfed", d.handleWsFed)
	g.GET("/federationmetadata/2007-06/federationmetadata.xml", d.handleFederationMetadata)
	g.GET("/trust/mex", d.handleTrustMEX)
	g.POST("/trust/usernamemixed", d.handleWsTrustUsernameMixed)
	// Entra はどのテナントでも同じ realm を送るので、Microsoft 365 のアプリごとのエンドポイントで区別する。
	g.GET("/wsfed/entra/:application_id", d.handleWsFed)
	g.POST("/wsfed/entra/:application_id/trust/usernamemixed", d.handleWsTrustUsernameMixed)
	g.GET("/wsfed/entra/:application_id/trust/mex", d.handleEntraTrustMEX)
	g.GET("/api/admin/v1/wsfed/relying-parties", d.handleListRelyingParties)
	g.POST("/api/admin/v1/wsfed/relying-parties", d.handleUpsertRelyingParty)
	g.DELETE("/api/admin/v1/wsfed/relying-parties", d.handleDeleteRelyingParty)
	g.POST("/api/admin/v1/wsfed/entra-federations/:application_id/domains", d.handleConfigureEntraFederation)
	g.GET("/api/admin/v1/wsfed/entra-federations/:application_id/domains", d.handleListEntraFederationDomains)
	g.GET("/api/admin/v1/wsfed/entra-federations/:application_id/domains/:domain_name", d.handleGetEntraFederationDomain)
	g.POST("/api/admin/v1/wsfed/entra-federations/:application_id/domains/:domain_name/observations", d.handleRecordEntraFederationObservation)
	g.DELETE("/api/admin/v1/wsfed/entra-federations/:application_id/domains/:domain_name", d.handleRemoveEntraFederationDomain)
}
