package tokens_saml

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
)

// redirectSigAlgRSASHA256 は、HTTP-Redirect binding で送るメッセージの署名アルゴリズムである。
const redirectSigAlgRSASHA256 = "http://www.w3.org/2001/04/xmldsig-more#rsa-sha256"

// SignRedirectQuery は、HTTP-Redirect binding（saml-bindings-2.0-os 3.4.4.1）の署名をクエリに付ける。
// query は URL エンコード済みの `SAMLResponse=値[&RelayState=値]` であり、送る綴りのまま署名の
// 入力にする。`&SigAlg=値` を足した文字列へ署名し、`&Signature=値` まで付けたクエリを返す。
// 鍵が RSA でなければ、名乗れる SigAlg がないのでエラーにする。
func (s *Signer) SignRedirectQuery(query string) (string, error) {
	if s == nil || s.key == nil {
		return "", fmt.Errorf("samltoken: signer is required")
	}
	if _, ok := s.key.Public().(*rsa.PublicKey); !ok {
		return "", fmt.Errorf("samltoken: redirect signing requires an RSA key, got %T", s.key.Public())
	}
	signed := query + "&SigAlg=" + url.QueryEscape(redirectSigAlgRSASHA256)
	sum := sha256.Sum256([]byte(signed))
	signature, err := s.key.Sign(rand.Reader, sum[:], crypto.SHA256)
	if err != nil {
		return "", fmt.Errorf("samltoken: sign redirect query: %w", err)
	}
	return signed + "&Signature=" + url.QueryEscape(base64.StdEncoding.EncodeToString(signature)), nil
}
