package handlers_http

import (
	"errors"
	"net/url"
	"strings"
	"time"

	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	rlports "github.com/ambi/idmagic/backend/shared/ratelimit/ports"
	upstreamoauthdomain "github.com/ambi/idmagic/backend/upstreamoauth/internal/domain"
	upstreamoauthusecases "github.com/ambi/idmagic/backend/upstreamoauth/internal/usecases"

	"github.com/labstack/echo/v5"
)

// 流量の上限は REQ-UPSTREAMOAUTH-020 が定める。
const discoveryRatePolicy = "upstream_oauth_discovery"

var discoveryRate = rlports.RateLimitPolicyConfig{MaxRequests: 20, WindowSeconds: 60}

// limiterUnavailableRetryAfterSeconds は、流量を数えられないときに求める待ち時間である。
const limiterUnavailableRetryAfterSeconds = 30

type discoveryResponse struct {
	Authentication      upstreamoauthdomain.DiscoveredAuthentication `json:"authentication"`
	AuthorizationServer *discoveredServerResponse                    `json:"authorization_server,omitempty"`
	Failure             upstreamoauthdomain.DiscoveryFailure         `json:"failure,omitempty"`
}

type discoveredServerResponse struct {
	Issuer                string                                 `json:"issuer"`
	Resource              string                                 `json:"resource"`
	AuthorizationEndpoint string                                 `json:"authorization_endpoint"`
	TokenEndpoint         string                                 `json:"token_endpoint"`
	RevocationEndpoint    string                                 `json:"revocation_endpoint,omitempty"`
	Scopes                []string                               `json:"scopes"`
	RegistrationMethod    upstreamoauthdomain.RegistrationMethod `json:"registration_method"`
}

// handleDiscover は中継先の URL から認証と認可サーバーを検出する (REQ-UPSTREAMOAUTH-020)。
func (d Deps) handleDiscover(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.DiscoverUpstreamOAuth{}
	principal, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req struct {
		URL string `json:"url"`
	}
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	if retryAfter := d.discoveryRetryAfter(c, principal.ID); retryAfter > 0 {
		return support.WriteRateLimited(c, retryAfter)
	}
	issuer := support.RequestIssuer(c, d.Issuer)
	discovery, err := upstreamoauthusecases.Discover(c.Request().Context(), d.UseCases.Discovery, req.URL, issuer)
	if errors.Is(err, upstreamoauthusecases.ErrInvalidDiscoveryTarget) {
		return r.Status400(c, contract.Problem("invalid_request", "The upstream URL must be a public HTTPS URL."))
	}
	if err != nil {
		return err
	}
	response := discoveryResponse{Authentication: discovery.Authentication, Failure: discovery.Failure}
	if server := discovery.Server; server != nil {
		response.AuthorizationServer = &discoveredServerResponse{
			Issuer: server.Issuer, Resource: server.Resource, AuthorizationEndpoint: server.AuthorizationEndpoint, TokenEndpoint: server.TokenEndpoint,
			RevocationEndpoint: server.RevocationEndpoint, Scopes: server.Scopes, RegistrationMethod: server.Registration(issuer),
		}
	}
	return r.Status200(c, contract.JSON(response))
}

// discoveryRetryAfter は上限を超えたときの待ち時間を返す。数えられなければ、外へ接続させずに待たせる。
// 流量の部品を結線しない組み立てでは制限しない。
func (d Deps) discoveryRetryAfter(c *echo.Context, adminID string) int {
	if d.RateLimiter == nil {
		return 0
	}
	key := support.RequestTenantID(c) + ":" + adminID
	result, err := d.RateLimiter.AllowWithin(c.Request().Context(), discoveryRatePolicy, key, discoveryRate, time.Now().UTC())
	switch {
	case err != nil:
		return limiterUnavailableRetryAfterSeconds
	case !result.Allowed:
		return max(result.RetryAfterSeconds, 1)
	default:
		return 0
	}
}

// ClientURLs は、テナントの issuer の下に置くコネクタごとの URL を返す。
func ClientURLs(tenantIssuer string) upstreamoauthusecases.ClientURLs {
	base := strings.TrimRight(tenantIssuer, "/") + "/api/upstream-oauth/v1"
	return upstreamoauthusecases.ClientURLs{
		Public:   tenantIssuer,
		Callback: func(id string) string { return base + "/callback/" + url.PathEscape(id) },
		Document: func(id string) string { return base + "/clients/" + url.PathEscape(id) },
	}
}

// handleClientDocument は認可サーバーへクライアント ID の文書を返す (REQ-UPSTREAMOAUTH-022)。
func (d Deps) handleClientDocument(c *echo.Context) error {
	r := contract.GetUpstreamOAuthClientMetadataDocument{}
	document, err := upstreamoauthusecases.GetClientDocument(c.Request().Context(), d.UseCases, support.RequestTenantID(c), ClientURLs(support.RequestIssuer(c, d.Issuer)), c.Param("connector_id"))
	if body, ok := connectorMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(document))
}
