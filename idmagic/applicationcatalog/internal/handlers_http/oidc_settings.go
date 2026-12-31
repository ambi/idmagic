package handlers_http

import (
	"context"
	"errors"
	"strings"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	appusecases "github.com/ambi/idmagic/idmagic/application/usecases"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/labstack/echo/v5"
)

// OIDCSettingsOwners は、同じ Tx に束縛した Application とクライアントの操作である。
type OIDCSettingsOwners struct {
	Applications appports.ApplicationRepository
	Clients      clientports.ClientAdministration
	ClientRepo   clientports.OAuth2ClientRepository
}

// OIDCSettingsTransaction は、run が成功したときだけ owners の更新を一つに確定する。emit は確定の前に
// 呼ばれるので、呼び出し側は確定を確かめてから外へ発行する。
type OIDCSettingsTransaction func(ctx context.Context, emit func(spec.DomainEvent), run func(OIDCSettingsOwners) error) error

type updateOIDCSettingsRequest struct {
	Application applicationUpdateRequest `json:"application"`
	OIDC        updateOIDCRequest        `json:"oidc"`
}

type invalidOIDCSettings struct {
	support.Problem
	Fields []string `json:"fields"`
}

func (d Deps) handleUpdateOIDCSettings(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	r := contract.UpdateOidcApplicationSettings{}
	app, err := d.requireApp(c)
	switch {
	case applicationMissing(err):
		return r.Status404(c, problemApplicationNotFound)
	case err != nil:
		return err
	}
	if bindingKeyOf(app, appdomain.ApplicationProtocolOIDC) == "" {
		return r.Status400(c, oidcSettingsProblem("The OIDC binding does not exist."))
	}
	var req updateOIDCSettingsRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, oidcSettingsProblem("The JSON request body is invalid."))
	}
	condition, err := support.ReadIfMatch(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	if err := d.checkOIDCClaimRules(ctx, app.TenantID, req.OIDC); err != nil {
		if refusal, ok := errors.AsType[*claimRulesRefusal](err); ok {
			return r.Status400(c, oidcSettingsProblem(refusal.Error(), "oidc.rules"))
		}
		return err
	}
	// 基本情報とクライアント以外の表示は Tx の前に読む。Tx の中で別の接続を待つと、接続の枯渇で互いに待ち合う。
	view, err := d.applicationDetail(c, app)
	if err != nil {
		return err
	}
	if err := d.saveOIDCSettings(ctx, actor.ID, app.ID, req, condition, *view); err != nil {
		if body, ok := refusedOIDCSettings(err); ok {
			return r.Status400(c, body)
		}
		if applicationMissing(err) {
			return r.Status404(c, problemApplicationNotFound)
		}
		return err
	}
	saved, err := d.requireApp(c)
	switch {
	case applicationMissing(err):
		return r.Status404(c, problemApplicationNotFound)
	case err != nil:
		return err
	}
	detail, err := d.applicationDetail(c, saved)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.ETagJSON(detail))
}

// saveOIDCSettings は、Application、クライアントの順に行を固定して両方を保存し、確定した後にイベントを発行する。
// condition は、両方を固定した時点の変更前の詳細に適用する。
func (d Deps) saveOIDCSettings(
	ctx context.Context, actorUserID, applicationID string, req updateOIDCSettingsRequest,
	condition support.MatchCondition, view applicationDetailResponse,
) error {
	var events []spec.DomainEvent
	record := func(event spec.DomainEvent) { events = append(events, event) }
	err := d.OIDCSettings(ctx, record, func(owners OIDCSettingsOwners) error {
		bound := d
		bound.ApplicationRepo, bound.Clients, bound.ClientRepo, bound.Emit = owners.Applications, owners.Clients, owners.ClientRepo, record
		var before appdomain.Application
		app, err := appusecases.UpdateApplication(ctx, bound.applicationDeps(), appusecases.UpdateApplicationInput{
			ActorUserID: actorUserID, ApplicationID: applicationID,
			Name: req.Application.Name, Status: req.Application.Status, LaunchURL: req.Application.LaunchURL, Now: clock.Now(),
			CheckCurrent: func(current *appdomain.Application) error {
				before = *current
				return nil
			},
		})
		if err != nil {
			return err
		}
		return bound.applyOIDCConfig(ctx, actorUserID, app, req.OIDC, func(client *oauthdomain.OAuth2Client) error {
			if !condition.Present() {
				return nil
			}
			oidc, err := bound.oidcConfiguration(ctx, app.TenantID, client.ClientID, clock.Now())
			if err != nil {
				return err
			}
			view.Application, view.OIDC = projectApplicationResponse(&before, view.Application), oidc
			return condition.Check(view)
		})
	})
	if err != nil {
		return err
	}
	for _, event := range events {
		d.Emit(event)
	}
	return nil
}

// oidcSettingsFields は、OAuth2 の検証の説明に現れる名前と、要求の項目の対応である。
var oidcSettingsFields = []struct{ mention, field string }{
	{"redirect_uris", "oidc.redirect_uris"},
	{"grant_types", "oidc.grant_types"},
	{"response_types", "oidc.response_types"},
	{"scope", "oidc.scope"},
	{"MCP entitlement", "oidc.mcp_entitlement_resource_ids"},
}

func refusedOIDCSettings(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, errCIMDScopeOnly):
		return oidcSettingsProblem(cimdScopeOnlyDetail), true
	case errors.Is(err, appdomain.ErrNameRequired):
		return oidcSettingsProblem(err.Error(), "application.name"), true
	case errors.Is(err, appdomain.ErrInvalidStatus):
		return oidcSettingsProblem(err.Error(), "application.status"), true
	}
	metadata, ok := errors.AsType[interface {
		error
		IsInvalidClientMetadata() bool
	}](err)
	if !ok || !metadata.IsInvalidClientMetadata() {
		return contract.Body{}, false
	}
	var fields []string
	for _, candidate := range oidcSettingsFields {
		if strings.Contains(metadata.Error(), candidate.mention) {
			fields = append(fields, candidate.field)
		}
	}
	return oidcSettingsProblem(metadata.Error(), fields...), true
}

func oidcSettingsProblem(detail string, fields ...string) contract.Body {
	return contract.ProblemWith("invalid_request", detail, func(base support.Problem) any {
		return invalidOIDCSettings{Problem: base, Fields: append([]string{}, fields...)}
	})
}
