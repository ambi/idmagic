package handlers_http

import (
	"net/http"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	metadata "github.com/ambi/idmagic/idmagic/wsfederation/internal/metadata_wsfederation"

	"github.com/labstack/echo/v5"
)

func (d Deps) handleFederationMetadata(c *echo.Context) error {
	endpoints := d.federationEndpoints(c)
	now := clock.Now()
	certs, err := d.FederationSigner.Certificates(c.Request().Context(), now)
	if err != nil {
		return c.String(http.StatusInternalServerError, "federation metadata unavailable")
	}
	out, err := metadata.BuildFederationMetadataWithCertificates(support.RequestIssuer(c, d.Issuer), certs, endpoints, now)
	if err != nil {
		return c.String(http.StatusInternalServerError, "federation metadata unavailable")
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.Blob(http.StatusOK, "application/xml; charset=utf-8", out)
}

func (d Deps) handleTrustMEX(c *echo.Context) error {
	out, err := metadata.BuildMEX(d.federationEndpoints(c))
	if err != nil {
		return c.String(http.StatusInternalServerError, "trust metadata unavailable")
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.Blob(http.StatusOK, "application/xml; charset=utf-8", out)
}

// handleEntraTrustMEX は、Microsoft 365 のアプリの MEX を返す。アプリの Entra の連携がなければ 404 にする。
func (d Deps) handleEntraTrustMEX(c *echo.Context) error {
	rp, err := d.WsFedRPRepo.FindEntra(c.Request().Context(), support.RequestTenantID(c), c.Param("application_id"))
	if err != nil {
		return err
	}
	if rp == nil {
		return c.String(http.StatusNotFound, "not a Microsoft 365 application")
	}
	return d.handleTrustMEX(c)
}

// federationEndpoints は、要求を受けたエンドポイントの集合を返す。Microsoft 365 のアプリのエンドポイントでは、
// WS-Trust の To と MEX が示す先をそのアプリのエンドポイントにする。
func (d Deps) federationEndpoints(c *echo.Context) metadata.EndpointSet {
	if applicationID := c.Param("application_id"); applicationID != "" {
		entra := entraEndpoints(c, d.Issuer, applicationID)
		return metadata.EndpointSet{
			PassiveURL: entra.passive, ActiveURL: entra.active, MEXURL: entra.mex,
			FederationMetaURL: support.TenantURL(c, "/federationmetadata/2007-06/federationmetadata.xml", d.Issuer),
		}
	}
	return metadata.EndpointSet{
		PassiveURL:        support.TenantURL(c, "/wsfed", d.Issuer),
		ActiveURL:         support.TenantURL(c, "/trust/usernamemixed", d.Issuer),
		MEXURL:            support.TenantURL(c, "/trust/mex", d.Issuer),
		FederationMetaURL: support.TenantURL(c, "/federationmetadata/2007-06/federationmetadata.xml", d.Issuer),
	}
}
