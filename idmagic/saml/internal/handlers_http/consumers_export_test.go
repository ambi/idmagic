//go:build samlconsumers

package handlers_http_test

import (
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/beevik/etree"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// consumerExpectations は、独立した SP に出力を判定させるための入力である。値はこのテストが
// SP の登録と要求に与えたものであり、IdMagic の定数や出力から写していない。
type consumerExpectations struct {
	IdPEntityID     string             `json:"idp_entity_id"`
	SPEntityID      string             `json:"sp_entity_id"`
	ACSURL          string             `json:"acs_url"`
	SLOURL          string             `json:"slo_url"`
	RelayState      string             `json:"relay_state"`
	NameID          string             `json:"name_id"`
	NameIDFormat    string             `json:"name_id_format"`
	Certificate     string             `json:"certificate"`
	Responses       []consumerResponse `json:"responses"`
	LogoutRequestID string             `json:"logout_request_id"`
	LogoutResponse  string             `json:"logout_response_query"`
	GeneratedAt     string             `json:"generated_at"`
}

// consumerResponse は、一つの AuthnRequest に IdMagic が返した SAMLResponse の書き出し先である。
type consumerResponse struct {
	File           string `json:"file"`
	Label          string `json:"label"`
	SignedResponse bool   `json:"signed_response"`
	AuthnRequestID string `json:"authn_request_id"`
}

// TestExportOutputsForSAMLConsumers は、IdMagic の HTTP ハンドラーが SP へ渡す SAML の出力を
// SAML_CONSUMERS_OUT のディレクトリへ書き出す。mise run test-saml-consumers が、書き出した出力を
// IdMagic と XML の正規化と署名の実装を共有しない SP に判定させる。このテストは出力を作るだけで、
// 受理の判定はしない。判定を Go の側に置くと、発行と検証が同じ goxmldsig を共有するためである。
func TestExportOutputsForSAMLConsumers(t *testing.T) {
	out := os.Getenv("SAML_CONSUMERS_OUT")
	if out == "" {
		t.Fatal("SAML_CONSUMERS_OUT must name the directory to write the outputs to")
	}
	const (
		idpEntityID = "https://idp.example/realms/default"
		spEntityID  = "https://sp.example.com"
		acsURL      = "https://sp.example.com/acs"
		sloURL      = "https://sp.example.com/logout"
		relayState  = "https://sp.example.com/~alice/start page"
	)
	e, _, repo := newServerWithRepository(t, &authdomain.AuthenticationContext{UserID: rows.ID("user-1"), AuthTime: time.Now().Unix()})
	expectations := consumerExpectations{
		IdPEntityID:  idpEntityID,
		SPEntityID:   spEntityID,
		ACSURL:       acsURL,
		SLOURL:       sloURL,
		RelayState:   relayState,
		NameID:       rows.ID("user-1"),
		NameIDFormat: "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent", // newServerWithKeys の SP の登録
		Certificate:  "signing-certificate.pem",
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
	}

	// SP の管理者が IdP の署名の証明書を得る入口。SP はこの証明書で署名を検証する。
	certificate := get(e, "/saml/signing-certificate.pem")
	if certificate.Code != http.StatusOK {
		t.Fatalf("certificate status=%d body=%s", certificate.Code, certificate.Body.String())
	}
	writeConsumerOutput(t, out, expectations.Certificate, certificate.Body.Bytes())

	sp, err := repo.FindByEntityID(context.Background(), tenancydomain.DefaultTenantID, spEntityID)
	if err != nil || sp == nil {
		t.Fatalf("SP=%v err=%v", sp, err)
	}
	sp.SLOURL = sloURL

	// 既定の登録は Assertion だけに署名する。二つ目の出力は Response だけに署名し、SP が
	// 署名の置き場所のどちらも受け付けるかを確かめる。
	for _, variant := range []struct {
		file          string
		label         string
		signAssertion bool
		signResponse  bool
	}{
		{"response-assertion-signed.b64", "Assertion に署名", true, false},
		{"response-response-signed.b64", "Response に署名", false, true},
	} {
		if _, err := repo.Update(context.Background(), sp.TenantID, sp.EntityID, func(sp *samldomain.SamlServiceProvider) error {
			sp.SignAssertion, sp.SignResponse = variant.signAssertion, variant.signResponse
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		request := buildAuthnRequestXML(authnRequestOptions{acsURL: acsURL, destination: idpEntityID + "/saml/sso"})
		requestDocument := etree.NewDocument()
		if err := requestDocument.ReadFromString(request); err != nil {
			t.Fatal(err)
		}
		expectations.Responses = append(expectations.Responses, consumerResponse{
			File:           variant.file,
			Label:          variant.label,
			SignedResponse: variant.signResponse,
			AuthnRequestID: requestDocument.Root().SelectAttrValue("ID", ""),
		})
		rec := samlContractRequest(e, http.MethodGet, "/saml/sso", url.Values{
			"SAMLRequest": {samlContractEncoded(t, http.MethodGet, request)},
			"RelayState":  {relayState},
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("SSO status=%d body=%s", rec.Code, rec.Body.String())
		}
		writeConsumerOutput(t, out, variant.file, []byte(postFormValue(t, rec.Body.String(), "SAMLResponse")))
	}

	const logoutRequestID = "_logout-consumer"
	expectations.LogoutRequestID = logoutRequestID
	expectations.LogoutResponse = "logout-response.query"
	logoutRequest := `<samlp:LogoutRequest xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion" ID="` + logoutRequestID + `" Version="2.0" IssueInstant="` + time.Now().UTC().Format(time.RFC3339) + `" Destination="` + idpEntityID + `/saml/slo"><saml:Issuer>` + spEntityID + `</saml:Issuer><saml:NameID>` + rows.ID("user-1") + `</saml:NameID></samlp:LogoutRequest>`
	logout := samlContractRequest(e, http.MethodGet, "/saml/slo", url.Values{
		"SAMLRequest": {samlContractEncoded(t, http.MethodGet, logoutRequest)},
		"RelayState":  {relayState},
	})
	if logout.Code != http.StatusSeeOther {
		t.Fatalf("SLO status=%d body=%s", logout.Code, logout.Body.String())
	}
	location, err := url.Parse(logout.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	writeConsumerOutput(t, out, expectations.LogoutResponse, []byte(location.RawQuery))

	encoded, err := json.MarshalIndent(expectations, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeConsumerOutput(t, out, "expectations.json", append(encoded, '\n'))
}

// postFormValue は自動 POST フォームの hidden の値を、ブラウザーが送る形（HTML の実体参照を戻した値）で返す。
func postFormValue(t *testing.T, body, name string) string {
	t.Helper()
	marker := `name="` + name + `" value="`
	_, after, ok := strings.Cut(body, marker)
	if !ok {
		t.Fatalf("%s hidden input missing: %s", name, body)
	}
	value, _, ok := strings.Cut(after, `"`)
	if !ok {
		t.Fatalf("%s value is not terminated: %s", name, body)
	}
	return html.UnescapeString(value)
}

func writeConsumerOutput(t *testing.T, dir, name string, content []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
		t.Fatal(err)
	}
}
