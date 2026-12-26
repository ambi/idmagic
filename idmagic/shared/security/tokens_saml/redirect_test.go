package tokens_saml

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
)

//spec:covers SAML2BINDINGS-REDIRECT-SIGNING, SAML2BINDINGS-REDIRECT-SIGNING-ALGORITHM: 渡したクエリに rsa-sha256 の SigAlg を足した綴りのままの連結へ署名し、Signature を末尾に付ける。
func TestSignRedirectQuerySignsTheQueryWithSigAlgAsSent(t *testing.T) {
	cert, key := selfSignedCert(t)
	signer, err := NewSigner(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	query := "SAMLResponse=" + url.QueryEscape("fZ+/a b=") + "&RelayState=" + url.QueryEscape("relay state/1")

	signed, err := signer.SignRedirectQuery(query)
	if err != nil {
		t.Fatal(err)
	}

	wantSigned := query + "&SigAlg=http%3A%2F%2Fwww.w3.org%2F2001%2F04%2Fxmldsig-more%23rsa-sha256"
	prefix := wantSigned + "&Signature="
	if !strings.HasPrefix(signed, prefix) {
		t.Fatalf("signed query=%q, want prefix %q", signed, prefix)
	}
	signature, err := url.QueryUnescape(strings.TrimPrefix(signed, prefix))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(wantSigned))
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], raw); err != nil {
		t.Fatalf("signature does not verify: %v", err)
	}
}

func TestSignRedirectQueryRefusesANonRSAKey(t *testing.T) {
	cert, _ := selfSignedCert(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := NewSigner(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	if signed, err := signer.SignRedirectQuery("SAMLResponse=x"); err == nil {
		t.Fatalf("signed query=%q, want an error", signed)
	}
}
