// クライアント認証 (federated_jwt、IdMagic 独自の方式)
package handlers_http

import (
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"

	"github.com/labstack/echo/v5"
)

// authenticateFederatedClient は、外部の OIDC の発行者がワークロードに発行したトークンを
// jwt-bearer のクライアントアサーションとして受け、federated_jwt のクライアントを認証する
// (REQ-OAUTH2-108)。トークンの検証と、主体から Agent への対応付けは WorkloadIdentity が行う。
//
// jti の再生は確かめない。Kubernetes の投影 ServiceAccount トークンは同じものを有効期限の
// 8 割まで使い回すためであり、漏えいしたトークンを使える範囲は、aud を発行者識別子だけに
// 限ることと信頼設定の最大 TTL で抑える。
func (d Deps) authenticateFederatedClient(c *echo.Context, client *oauthdomain.OAuth2Client, assertion string) (authedClient, error) {
	if client.TokenEndpointAuthMethod != oauthdomain.AuthMethodFederatedJwt || d.WorkloadVerifier == nil {
		return authedClient{}, invalidClientError()
	}
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	now := clock.Now()
	result, err := d.WorkloadVerifier.VerifyClientAssertion(
		ctx, tenantID, workloaddomain.WorkloadTrustBundleProfileOIDC, client.ClientID, assertion,
		support.RequestIssuer(c, d.Issuer), now,
	)
	if err != nil {
		return authedClient{}, invalidClientError()
	}
	d.emit(&workloaddomain.WorkloadClientAuthenticated{
		At: now, TenantID: tenantID, TrustBundleID: result.TrustBundleID, BindingID: result.BindingID,
		AgentID: result.AgentID, ClientID: client.ClientID,
		AuthMethod: string(oauthdomain.AuthMethodFederatedJwt), Subject: result.Subject, Issuer: result.Issuer,
	})
	return authedWorkloadClient(client.ClientID, result), nil
}
