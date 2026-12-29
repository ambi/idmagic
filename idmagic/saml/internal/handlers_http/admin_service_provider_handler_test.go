package handlers_http_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"

	"github.com/ambi/idmagic/idmagic/saml"

	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

//spec:covers REQ-SAML-005: AuthnRequest の署名を求め、読める証明書を持たない SP の登録は 400 の invalid_request で拒否し、SP を保存しない。
func TestRegisterServiceProviderRequiresSigningCertificate(t *testing.T) {
	const entityID = "https://signed-sp.example.com"
	for name, pem := range map[string]string{"missing": "", "unreadable": "-----BEGIN CERTIFICATE-----\nnot base64\n-----END CERTIFICATE-----"} {
		t.Run(name, func(t *testing.T) {
			e := newAdminServer(t)
			body := `{"entity_id":"` + entityID + `","acs_urls":["https://signed-sp.example.com/acs"],` +
				`"want_authn_requests_signed":true,"authn_request_signing_certificate_pem":` + jsonString(pem) + `,` +
				`"claim_policy":{"name_id":{"format":"urn:oasis:names:tc:SAML:2.0:nameid-format:persistent","source_attribute":"user_id"}}}`
			rec := doJSON(e, http.MethodPost, serviceProvidersPath, body)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_request") {
				t.Fatalf("status=%d body=%s, want 400 invalid_request", rec.Code, rec.Body.String())
			}
			if list := get(e, serviceProvidersPath); strings.Contains(list.Body.String(), entityID) {
				t.Fatalf("rejected service provider was stored: %s", list.Body.String())
			}
		})
	}
}

//spec:covers REQ-SAML-005: Application に属する SP と同じ entityID の登録は 409 の application_owned_protocol で拒否し、SP を変えない。
func TestRegisterServiceProviderRefusesApplicationOwnedProvider(t *testing.T) {
	const entityID = "https://owned-sp.example.com"
	repo := samlStores(t).SPRepo
	owned := &samldomain.SamlServiceProvider{
		TenantID: tenancydomain.DefaultTenantID, EntityID: entityID, DisplayName: "Owned",
		ApplicationID: rows.ID("app-1"), IDPProfileID: samldomain.DefaultIDPProfileID,
		ACSURLs: []string{"https://owned-sp.example.com/acs"}, SignAssertion: true,
		ClaimPolicy: claimdomain.ClaimMappingPolicy{NameID: claimdomain.NameIdConfiguration{
			Format: samldomain.SamlNameIDFormatPersistent, SourceAttribute: "user_id",
		}},
		CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	// SP が参照する Application を先に置く。
	if err := testapps.Module(rows.Isolated(t)).Repo.Save(t.Context(), &appdomain.Application{
		TenantID: tenancydomain.DefaultTenantID, ID: rows.ID("app-1"), Name: "owned",
		Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolSAML, EntityID: entityID},
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(context.Background(), owned); err != nil {
		t.Fatal(err)
	}
	// PostgreSQL の保存先は所属を Save で書かないので、本番と同じ結び付けを使う。
	tx, err := rows.Isolated(t).Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := saml.LinkApplicationInTx(t.Context(), tx, tenancydomain.DefaultTenantID, rows.ID("app-1"), entityID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	e := newAdminServerWith(t, repo)

	body := `{"entity_id":"` + entityID + `","display_name":"Replaced","acs_urls":["https://attacker.example.com/acs"],` +
		`"claim_policy":{"name_id":{"format":"urn:oasis:names:tc:SAML:2.0:nameid-format:persistent","source_attribute":"user_id"}}}`
	rec := doJSON(e, http.MethodPost, serviceProvidersPath, body)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "application_owned_protocol") {
		t.Fatalf("status=%d body=%s, want 409 application_owned_protocol", rec.Code, rec.Body.String())
	}
	stored, err := repo.FindByEntityID(context.Background(), tenancydomain.DefaultTenantID, entityID)
	if err != nil || stored == nil {
		t.Fatalf("stored=%v err=%v", stored, err)
	}
	if stored.ApplicationID != rows.ID("app-1") || stored.DisplayName != "Owned" || stored.ACSURLs[0] != "https://owned-sp.example.com/acs" {
		t.Fatalf("refused registration changed the service provider: %+v", stored)
	}
}

func jsonString(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), "\n", `\n`) + `"`
}
