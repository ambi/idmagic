// WS-Federation relying party の管理 API。RequireAdmin で保護し、テナント境界に閉じる。
// wtrealm は URI (スラッシュを含みうる) のため、取得・削除は path param ではなくボディ/クエリで指定する。
package handlers_http

import (
	"errors"
	"net/http"
	"strings"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	wsfedusecases "github.com/ambi/idmagic/idmagic/wsfederation/internal/usecases"

	"github.com/labstack/echo/v5"
)

type relyingPartyRequest struct {
	Wtrealm                 string                               `json:"wtrealm"`
	DisplayName             string                               `json:"display_name"`
	ReplyURLs               []string                             `json:"reply_urls"`
	Audience                string                               `json:"audience"`
	ClaimPolicy             claimdomain.ClaimMappingPolicy       `json:"claim_policy"`
	UsernameTokenIdentifier *wsfeddomain.UsernameTokenIdentifier `json:"username_token_identifier"`
}

func (r relyingPartyRequest) validate() error {
	switch {
	case strings.TrimSpace(r.Wtrealm) == "":
		return errBadRequest("wtrealm is required")
	case len(r.ReplyURLs) == 0:
		return errBadRequest("reply_urls must not be empty")
	case strings.TrimSpace(r.ClaimPolicy.NameID.Format) == "":
		return errBadRequest("claim_policy.name_id.format is required")
	case strings.TrimSpace(r.ClaimPolicy.NameID.SourceAttribute) == "":
		return errBadRequest("claim_policy.name_id.source_attribute is required")
	}
	return nil
}

type badRequest struct{ msg string }

func (e badRequest) Error() string   { return e.msg }
func errBadRequest(msg string) error { return badRequest{msg: msg} }

func (d Deps) handleListRelyingParties(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	parts, err := d.WsFedRPRepo.ListAll(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return err
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"relying_parties": toRelyingPartyResponses(parts)})
}

func (d Deps) handleUpsertRelyingParty(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	r := contract.RegisterWsFedRelyingParty{}
	var req relyingPartyRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON body is invalid."))
	}
	if err := req.validate(); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", err.Error()))
	}
	if req.UsernameTokenIdentifier != nil {
		if d.IdentifierValidator == nil {
			return r.Status400(c, contract.Problem("invalid_request", "The UsernameToken identifier is unavailable."))
		}
		valid, err := d.IdentifierValidator(c.Request().Context(), support.RequestTenantID(c), *req.UsernameTokenIdentifier)
		if err != nil {
			return err
		}
		if !valid {
			return r.Status400(c, contract.Problem("invalid_request", "The UsernameToken identifier or directory connector is invalid."))
		}
	}

	rp, created, err := d.relyingParties().Register(c.Request().Context(), wsfedusecases.RegisterRelyingPartyInput{
		TenantID: support.RequestTenantID(c), Wtrealm: req.Wtrealm, DisplayName: req.DisplayName,
		ReplyURLs: req.ReplyURLs, Audience: req.Audience, ClaimPolicy: req.ClaimPolicy, Now: clock.Now(),
		UsernameTokenIdentifier: req.UsernameTokenIdentifier,
	})
	if body, ok := entraRealmReserved(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := applicationOwned(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		// 長さの上限の違反はそのまま返し、大域のエラー写像に 422 を作らせる。
		return err
	}
	if created {
		return r.Status201(c, contract.JSON(toRelyingPartyResponse(rp)))
	}
	return r.Status200(c, contract.JSON(toRelyingPartyResponse(rp)))
}

// relyingParties は、管理 API の登録と削除が通る RP の管理操作を組み立てる。
func (d Deps) relyingParties() wsfedusecases.RelyingPartyAdministration {
	return wsfedusecases.RelyingPartyAdministration{RPRepo: d.WsFedRPRepo}
}

// entraRealmReserved は、Entra の realm を通常の RP として登録しようとしていれば、その本文を返す。
func entraRealmReserved(err error) (contract.Body, bool) {
	if errors.Is(err, wsfedusecases.ErrEntraRealmReserved) {
		return contract.Problem("invalid_request", "Configure Microsoft Entra ID federation from a Microsoft 365 application."), true
	}
	return contract.Body{}, false
}

// applicationOwned は、Application に属する RP を変えようとしていれば、その本文を返す。
func applicationOwned(err error) (contract.Body, bool) {
	if errors.Is(err, wsfedusecases.ErrApplicationOwned) {
		return contract.Problem("application_owned_protocol", "Change or delete the Application to change its associated relying party."), true
	}
	return contract.Body{}, false
}

func (d Deps) handleDeleteRelyingParty(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	r := contract.DeleteWsFedRelyingParty{}
	wtrealm := strings.TrimSpace(c.QueryParam("wtrealm"))
	if wtrealm == "" {
		return r.Status400(c, contract.Problem("invalid_request", "wtrealm query parameter is required"))
	}
	err := d.relyingParties().DeleteStandalone(c.Request().Context(), support.RequestTenantID(c), wtrealm)
	if body, ok := applicationOwned(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}
