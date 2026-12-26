package metadata_saml_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/beevik/etree"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	metadata "github.com/ambi/idmagic/idmagic/saml/internal/metadata_saml"
)

func selfSignedCert(t *testing.T) *x509.Certificate {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "idmagic saml signing"},
		NotBefore:    time.Now().Add(-1 * time.Hour),
		NotAfter:     time.Now().Add(1 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}
	return cert
}

func TestBuildIDPMetadataAdvertisesEndpoints(t *testing.T) {
	cert := selfSignedCert(t)
	now := time.Date(2026, 6, 25, 12, 0, 0, 0, time.UTC)
	out, err := metadata.BuildIDPMetadataWithCertificates(
		"https://idp.example.com/saml",
		[]*x509.Certificate{cert},
		metadata.Endpoints{
			SSOURL: "https://idp.example.com/saml/sso",
			SLOURL: "https://idp.example.com/saml/slo",
		},
		now,
	)
	if err != nil {
		t.Fatalf("build metadata: %v", err)
	}

	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(out); err != nil {
		t.Fatalf("parse metadata: %v", err)
	}
	root := doc.Root()
	if root == nil || root.Tag != "EntityDescriptor" {
		t.Fatalf("root=%v", root)
	}
	if got := root.SelectAttrValue("entityID", ""); got != "https://idp.example.com/saml" {
		t.Errorf("entityID=%q", got)
	}
	if doc.FindElement("//IDPSSODescriptor") == nil {
		t.Fatal("IDPSSODescriptor missing")
	}
	if doc.FindElement("//KeyDescriptor//X509Certificate") == nil {
		t.Fatal("signing certificate missing")
	}

	var ssoBindings, sloBindings []string
	for _, e := range doc.FindElements("//SingleSignOnService") {
		ssoBindings = append(ssoBindings, e.SelectAttrValue("Binding", ""))
	}
	for _, e := range doc.FindElements("//SingleLogoutService") {
		sloBindings = append(sloBindings, e.SelectAttrValue("Binding", ""))
	}
	if !slices.Contains(ssoBindings, samldomain.SamlBindingHTTPRedirect) || !slices.Contains(ssoBindings, samldomain.SamlBindingHTTPPOST) {
		t.Errorf("SSO bindings=%v", ssoBindings)
	}
	if !slices.Contains(sloBindings, samldomain.SamlBindingHTTPRedirect) || !slices.Contains(sloBindings, samldomain.SamlBindingHTTPPOST) {
		t.Errorf("SLO bindings=%v", sloBindings)
	}
}

func TestBuildIDPMetadataAdvertisesActiveAndVerifyingCertificates(t *testing.T) {
	xml, err := metadata.BuildIDPMetadataWithCertificates(
		"https://idp.example/realms/acme",
		[]*x509.Certificate{selfSignedCert(t), selfSignedCert(t)},
		metadata.Endpoints{SSOURL: "https://idp.example/realms/acme/saml/sso"},
		time.Now().UTC(),
	)
	if err != nil {
		t.Fatal(err)
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(xml); err != nil {
		t.Fatal(err)
	}
	if got := len(doc.FindElements("//md:KeyDescriptor")); got != 2 {
		t.Fatalf("KeyDescriptor count=%d want 2", got)
	}
}

func TestBuildIDPMetadataOmitsSLOWhenUnset(t *testing.T) {
	cert := selfSignedCert(t)
	out, err := metadata.BuildIDPMetadataWithCertificates(
		"https://idp.example.com/saml",
		[]*x509.Certificate{cert},
		metadata.Endpoints{SSOURL: "https://idp.example.com/saml/sso"},
		time.Now(),
	)
	if err != nil {
		t.Fatalf("build metadata: %v", err)
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(out); err != nil {
		t.Fatalf("parse metadata: %v", err)
	}
	if doc.FindElement("//SingleLogoutService") != nil {
		t.Fatal("SingleLogoutService should be omitted when SLOURL is empty")
	}
}

func TestBuildIDPMetadataRequiresEssentials(t *testing.T) {
	cert := selfSignedCert(t)
	endpoints := metadata.Endpoints{SSOURL: "https://idp.example.com/saml/sso"}
	if _, err := metadata.BuildIDPMetadataWithCertificates("", []*x509.Certificate{cert}, endpoints, time.Now()); err == nil {
		t.Error("expected missing entityID to be rejected")
	}
	if _, err := metadata.BuildIDPMetadataWithCertificates("https://idp", nil, endpoints, time.Now()); err == nil {
		t.Error("expected missing certificate to be rejected")
	}
	if _, err := metadata.BuildIDPMetadataWithCertificates("https://idp", []*x509.Certificate{cert}, metadata.Endpoints{}, time.Now()); err == nil {
		t.Error("expected missing SSO endpoint to be rejected")
	}
}
