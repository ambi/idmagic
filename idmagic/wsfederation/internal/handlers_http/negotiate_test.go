package handlers_http_test

import (
	"crypto/x509"
	"net/http"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
)

//spec:covers REQ-WSFEDERATION-002: Kerberos の認証事実を WIA の要求と署名済み Assertion の認証方式へ渡す。
func TestPassiveWIAIssuesKerberosAssertion(t *testing.T) {
	e, events, signer := newServerWithSigner(t, &authdomain.AuthenticationContext{UserID: rows.ID("user-1"), AuthTime: clock.Now().Unix(), AMR: []string{"wia"}})
	response := get(e, "/wsfed?wa=wsignin1.0&wtrealm=urn:idmagic:demo-rp&wauth=urn:federation:authentication:windows")
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromString(wresultFromPassiveForm(t, response.Body.String())); err != nil {
		t.Fatal(err)
	}
	assertion := doc.FindElement("//Assertion")
	if assertion == nil {
		t.Fatal("assertion missing")
	}
	statement := assertion.FindElement("./AuthenticationStatement")
	if statement == nil || statement.SelectAttrValue("AuthenticationMethod", "") != "urn:ietf:rfc:1510" {
		t.Fatal("assertion does not report Kerberos")
	}
	validation := dsig.NewDefaultValidationContext(&dsig.MemoryX509CertificateStore{Roots: []*x509.Certificate{signer.Certificate()}})
	validation.IdAttribute = idAttributeForAssertion(assertion)
	if _, err := validation.Validate(assertion); err != nil {
		t.Fatalf("signature invalid: %v", err)
	}
	if !hasEvent(*events, "WsFedSignInIssued") {
		t.Fatal("issuance event missing")
	}
}
