package handlers_http

import (
	"errors"
	"net/http"
	"strings"

	"github.com/ambi/idmagic/idmagic/applicationcatalog/internal/templates"
	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	samlports "github.com/ambi/idmagic/idmagic/saml/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

// applicationTemplateResponse は統合テンプレートのカタログの一項目の表示である（REQ-APPLICATION-020）。
type applicationTemplateResponse struct {
	ID           string                       `json:"id"`
	Kind         templates.Kind               `json:"kind"`
	Name         string                       `json:"name"`
	Publisher    string                       `json:"publisher"`
	Description  templateTextResponse         `json:"description"`
	Protocol     string                       `json:"protocol,omitempty"`
	Inputs       []templateInputResponse      `json:"inputs"`
	SAML         *applicationTemplateSAMLView `json:"saml,omitempty"`
	VerifiedAt   string                       `json:"verified_at"`
	Verification string                       `json:"verification"`
	Sources      []string                     `json:"sources"`
}

type applicationTemplateSAMLView struct {
	EntityID     string                     `json:"entity_id"`
	ACSURL       string                     `json:"acs_url"`
	LaunchURL    string                     `json:"launch_url,omitempty"`
	NameIDFormat string                     `json:"name_id_format"`
	NameIDSource string                     `json:"name_id_source"`
	SignResponse bool                       `json:"sign_response"`
	Rules        []claimMappingRuleResponse `json:"rules"`
}

func toApplicationTemplateResponse(item templates.Item) applicationTemplateResponse {
	out := applicationTemplateResponse{
		ID: item.ID, Kind: item.Kind, Name: item.Name, Publisher: item.Publisher,
		Description: toTemplateTextResponse(item.Description), Protocol: item.Protocol,
		Inputs: toTemplateInputResponses(item.Inputs), VerifiedAt: item.VerifiedAt, Verification: item.Verification,
		Sources: item.Sources,
	}
	if saml := item.SAML; saml != nil {
		out.SAML = &applicationTemplateSAMLView{
			EntityID: saml.EntityID, ACSURL: saml.ACSURL, LaunchURL: saml.LaunchURL,
			NameIDFormat: saml.NameIDFormat, NameIDSource: saml.NameIDSource, SignResponse: saml.SignResponse,
			Rules: nonNilRules(saml.Rules),
		}
	}
	return out
}

func (d Deps) handleListApplicationTemplates(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	items := templates.Bundled().Items()
	out := make([]applicationTemplateResponse, len(items))
	for i, item := range items {
		out[i] = toApplicationTemplateResponse(item)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"templates": out})
}

type createApplicationFromTemplateRequest struct {
	TemplateID string            `json:"template_id"`
	Name       string            `json:"name"`
	Inputs     map[string]string `json:"inputs"`
}

// handleCreateApplicationFromTemplate は、テンプレートと連携先の値から SAML の SP と Application を作る
// （REQ-APPLICATION-021）。入力の形式とクレームの開示の下限は作成の前に検査し、拒否では何も作らない。
func (d Deps) handleCreateApplicationFromTemplate(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return support.WithIdempotency(c, d.Deps, actor.ID, func(c *echo.Context) error {
		var req createApplicationFromTemplateRequest
		if err := support.DecodeJSON(c.Request(), &req); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
		}
		item, ok := templates.Bundled().Find(req.TemplateID)
		if !ok {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The template does not exist.")
		}
		settings, err := item.Expand(req.Inputs)
		if errors.Is(err, templates.ErrNotTemplate) {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "This integration has its own registration.")
		}
		if err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
		}
		ctx := c.Request().Context()
		tenantID := support.RequestTenantID(c)
		defs, err := d.resolveClaimAttributeDefs(ctx, tenantID)
		if err != nil {
			return err
		}
		if err := claimdomain.ValidateClaimReleaseRules(settings.Rules, defs); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = item.Name
		}
		return d.createSAMLApplication(c, contract.CreateApplicationFromTemplate{}, actor.ID, settings.LaunchURL, samlports.CreateApplicationServiceProviderInput{
			TenantID: tenantID, EntityID: settings.EntityID, DisplayName: name,
			ACSURLs: []string{settings.ACSURL}, NameIDFormat: settings.NameIDFormat, NameIDSource: settings.NameIDSource,
			SignResponse: settings.SignResponse, Rules: settings.Rules, Now: clock.Now(),
		})
	})
}
