package handlers_http

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"uuid"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/labstack/echo/v5"
)

type idpProfileRequest struct {
	Name string                    `json:"name"`
	Mode samldomain.IDPProfileMode `json:"mode"`
}

type idpProfileAdminResponse struct {
	Profile                             *idpProfileResponseBody `json:"profile"`
	EntityID                            string                  `json:"entity_id"`
	MetadataURL                         string                  `json:"metadata_url"`
	SSOURL                              string                  `json:"sso_url"`
	SLOURL                              string                  `json:"slo_url"`
	SigningCertificateURL               string                  `json:"signing_certificate_url"`
	SigningCertificateFingerprintSHA256 string                  `json:"signing_certificate_fingerprint_sha256"`
	ServiceProviderCount                int                     `json:"service_provider_count"`
}

func (d Deps) idpProfileResponse(c *echo.Context, profile *samldomain.SamlIdentityProviderProfile, count int) (idpProfileAdminResponse, error) {
	if d.FederationSigner == nil {
		return idpProfileAdminResponse{}, errors.New("SAML signing credentials are unavailable")
	}
	signer, err := d.FederationSigner.Resolve(idpProfileSigningContext(c, profile.ProfileID))
	if err != nil {
		return idpProfileAdminResponse{}, err
	}
	certificate := signer.Certificate()
	if certificate == nil {
		return idpProfileAdminResponse{}, errors.New("SAML signing certificate is unavailable")
	}
	digest := sha256.Sum256(certificate.Raw)
	fingerprintParts := make([]string, len(digest))
	for i, value := range digest {
		fingerprintParts[i] = fmt.Sprintf("%02X", value)
	}
	return idpProfileAdminResponse{
		Profile:                             toIDPProfileResponseBody(profile),
		EntityID:                            d.idpProfileEntityID(c, profile.ProfileID),
		MetadataURL:                         d.idpProfileURL(c, profile.ProfileID, "metadata"),
		SSOURL:                              d.idpProfileURL(c, profile.ProfileID, "sso"),
		SLOURL:                              d.idpProfileURL(c, profile.ProfileID, "slo"),
		SigningCertificateURL:               d.idpProfileURL(c, profile.ProfileID, "signing-certificate.pem"),
		SigningCertificateFingerprintSHA256: strings.Join(fingerprintParts, ":"),
		ServiceProviderCount:                count,
	}, nil
}

func (d Deps) profileBindingCounts(c *echo.Context) (map[string]int, error) {
	counts := map[string]int{}
	if d.SamlSPRepo == nil {
		return counts, nil
	}
	sps, err := d.SamlSPRepo.ListAll(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return nil, err
	}
	for _, sp := range sps {
		counts[sp.EffectiveIDPProfileID()]++
	}
	return counts, nil
}

func (d Deps) handleListIDPProfiles(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	if d.IDPProfileRepo == nil {
		return support.NoStoreJSON(c, http.StatusOK, map[string]any{"profiles": []any{}})
	}
	profiles, err := d.IDPProfileRepo.ListIDPProfilesByTenant(c.Request().Context(), support.RequestTenantID(c), clock.Now())
	if err != nil {
		return err
	}
	counts, err := d.profileBindingCounts(c)
	if err != nil {
		return err
	}
	out := make([]idpProfileAdminResponse, 0, len(profiles))
	for _, profile := range profiles {
		response, err := d.idpProfileResponse(c, profile, counts[profile.ProfileID])
		if err != nil {
			return err
		}
		out = append(out, response)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"profiles": out})
}

func (d Deps) handleCreateIDPProfile(c *echo.Context) error {
	r := contract.CreateSamlIdentityProviderProfile{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return support.WithIdempotency(c, d.Deps, actor.ID, func(c *echo.Context) error {
		if d.IDPProfileRepo == nil {
			return r.Status400(c, problemSamlUnavailable)
		}
		var req idpProfileRequest
		if err := support.DecodeJSON(c.Request(), &req); err != nil {
			return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
		}
		now := clock.Now()
		profile := &samldomain.SamlIdentityProviderProfile{
			TenantID: support.RequestTenantID(c), ProfileID: uuid.NewV4().String(),
			Name: strings.TrimSpace(req.Name), Mode: req.Mode, CreatedAt: now, UpdatedAt: now,
		}
		// 新しいプロファイルに関連付けた SP はない。不正な入力では鍵を作らない。
		if err := profile.Validate(0); err != nil {
			if body, ok := invalidIDPProfile(err); ok {
				return r.Status400(c, body)
			}
			return err
		}
		// プロファイルの鍵の集合は、保存する前に始める。最初の署名とメタデータの取得は鍵を作らない
		// (REQ-SIGNINGKEYS-016)。保存が失敗すると、どこからも参照されない集合が残る。
		if d.FederationSigner == nil {
			return r.Status503(c, contract.Problem("key_store_unavailable", "The signing key store is not configured."))
		}
		if err := d.FederationSigner.Provision(idpProfileSigningContext(c, profile.ProfileID), now); err != nil {
			return r.Status503(c, contract.Problem("key_store_unavailable", "The signing key provider could not create the profile's signing key."))
		}
		err := d.IDPProfileRepo.SaveIDPProfile(c.Request().Context(), profile)
		if body, ok := invalidIDPProfile(err); ok {
			return r.Status400(c, body)
		}
		if body, ok := idpProfileInUse(err); ok {
			return r.Status409(c, body)
		}
		if err != nil {
			return err
		}
		response, err := d.idpProfileResponse(c, profile, 0)
		if err != nil {
			return err
		}
		return r.Status201(c, contract.JSON(response))
	})
}

func (d Deps) handleUpdateIDPProfile(c *echo.Context) error {
	r := contract.UpdateSamlIdentityProviderProfile{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	if d.IDPProfileRepo == nil {
		return r.Status400(c, problemSamlUnavailable)
	}
	var req idpProfileRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	profile, err := d.IDPProfileRepo.FindIDPProfileByID(c.Request().Context(), support.RequestTenantID(c), c.Param("profile_id"))
	if err != nil {
		return err
	}
	if profile == nil {
		return r.Status404(c, contract.Problem("not_found", "The SAML identity provider profile does not exist."))
	}
	profile.Name, profile.Mode, profile.UpdatedAt = strings.TrimSpace(req.Name), req.Mode, clock.Now()
	err = d.IDPProfileRepo.SaveIDPProfile(c.Request().Context(), profile)
	if body, ok := invalidIDPProfile(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := idpProfileInUse(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	counts, err := d.profileBindingCounts(c)
	if err != nil {
		return err
	}
	response, err := d.idpProfileResponse(c, profile, counts[profile.ProfileID])
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(response))
}

func (d Deps) handleDeleteIDPProfile(c *echo.Context) error {
	r := contract.DeleteSamlIdentityProviderProfile{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	if d.IDPProfileRepo == nil {
		return r.Status400(c, problemSamlUnavailable)
	}
	err := d.IDPProfileRepo.DeleteIDPProfile(c.Request().Context(), support.RequestTenantID(c), c.Param("profile_id"))
	if body, ok := invalidIDPProfile(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := idpProfileInUse(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

var problemSamlUnavailable = contract.Problem("invalid_request", "SAML is unavailable.")

// idpProfileInUse は、既定のプロファイルか、SP が使っているプロファイルを変えようとしていれば、その本文を返す。
func idpProfileInUse(err error) (contract.Body, bool) {
	if errors.Is(err, samldomain.ErrDefaultIDPProfile) || errors.Is(err, samldomain.ErrIDPProfileInUse) {
		return contract.Problem("profile_in_use", err.Error()), true
	}
	return contract.Body{}, false
}

// invalidIDPProfile は、プロファイルの内容か、専用のプロファイルに束ねる SP の数が規則に反していれば、その本文を返す。
func invalidIDPProfile(err error) (contract.Body, bool) {
	if errors.Is(err, samldomain.ErrInvalidIDPProfile) || errors.Is(err, samldomain.ErrDedicatedIDPProfileCardinality) {
		return contract.Problem("invalid_request", err.Error()), true
	}
	return contract.Body{}, false
}
