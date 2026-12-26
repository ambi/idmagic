// Package domain は SAML 2.0 Web Browser SSO Profile の純粋なドメイン判定を所有する。
//
// 本ファイルは SP-initiated の <samlp:AuthnRequest> の復号・解析・検証を担う。HTTP や XML 署名・
// assertion 直列化には依存しない:
//
//   - DecodeRedirect / DecodePost: HTTP-Redirect (deflate+base64) / HTTP-POST (base64) を復号する。
//   - ParseAuthnRequest: ID / Issuer / AssertionConsumerServiceURL / Destination / NameIDPolicy を取り出す。
//   - ValidateSignIn: 要求を登録済み SP に解決し、ACS URL を許可集合に限定する (open redirect 防止, fail-closed)。
//
// 判定不能・不一致はすべて拒否側へ倒す。
package domain

import (
	"bytes"
	"compress/flate"
	"crypto"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // SAML legacy interop: RSA-SHA1 is accepted only for verification of configured SP signatures.
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"

	"github.com/ambi/idmagic/idmagic/shared/textlimit"
)

const (
	// maxAuthnRequestBytes は復号後 AuthnRequest XML の上限 (deflate 爆弾・巨大 POST の防御)。
	maxAuthnRequestBytes = 256 * 1024
	// freshAuthGrace は ForceAuthn=true のログイン往復直後に再リダイレクトループを避ける猶予。
	freshAuthGrace = 30 * time.Second
	// maxAuthnRequestAge は受信してよい AuthnRequest の最大経過時間。
	maxAuthnRequestAge = 10 * time.Minute
	// maxAuthnRequestFutureSkew は送信者と IdP の時計差として許容する未来時刻。
	maxAuthnRequestFutureSkew = 30 * time.Second
)

// AuthnRequest は SP-initiated SSO の要求から取り出した検証対象の値。
type AuthnRequest struct {
	ID                string    // 要求 ID。SAMLResponse の InResponseTo に往復させる。
	Issuer            string    // SP の entityID。
	Version           string    // 必須。SAML 2.0 だけを受理する。
	IssueInstant      time.Time // 必須。許容時間窓内でなければならない。
	ACSURL            string    // 任意。AssertionConsumerServiceURL (許可集合に対して検証する)。
	ACSIndex          int       // 任意。AssertionConsumerServiceIndex (初期実装では非対応)。
	ACSIndexSpecified bool      // ACSIndex=0 と属性省略を区別する。
	ProtocolBinding   string    // 任意。省略または HTTP-POST のみを受理する。
	Destination       string    // 任意。要求が宛てた IdP endpoint URL。
	NameIDFormat      string    // 任意。NameIDPolicy/@Format。
	ForceAuthn        bool      // 任意。再認証の要求。
	IsPassive         bool      // 任意。対話を禁止する要求。
}

type LogoutRequest struct {
	ID          string
	Issuer      string
	Destination string
	NameID      string
}

type Binding string

const (
	BindingRedirect Binding = "redirect"
	BindingPOST     Binding = "post"
)

// DecodeRedirect は HTTP-Redirect binding の SAMLRequest を復号する。
// base64 デコード後、raw DEFLATE で展開する (SAML deflate encoding)。
func DecodeRedirect(samlRequest string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(samlRequest))
	if err != nil {
		return nil, fmt.Errorf("saml: decode redirect SAMLRequest base64: %w", err)
	}
	reader := flate.NewReader(bytes.NewReader(raw))
	defer func() { _ = reader.Close() }()
	out, err := io.ReadAll(io.LimitReader(reader, maxAuthnRequestBytes+1))
	if err != nil {
		return nil, fmt.Errorf("saml: inflate redirect SAMLRequest: %w", err)
	}
	if len(out) > maxAuthnRequestBytes {
		return nil, fmt.Errorf("saml: AuthnRequest exceeds %d bytes", maxAuthnRequestBytes)
	}
	return out, nil
}

// EncodeRedirect は AuthnRequest XML を HTTP-Redirect binding 形式 (raw DEFLATE + base64) に符号化する。
// 未認証時にログイン往復をまたいで SP-initiated 要求を保つための resume URL 構築に使う。
func EncodeRedirect(xml []byte) (string, error) {
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.DefaultCompression)
	if err != nil {
		return "", fmt.Errorf("saml: new deflate writer: %w", err)
	}
	if _, err := w.Write(xml); err != nil {
		return "", fmt.Errorf("saml: deflate AuthnRequest: %w", err)
	}
	if err := w.Close(); err != nil {
		return "", fmt.Errorf("saml: close deflate writer: %w", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// DecodePost は HTTP-POST binding の SAMLRequest を復号する (base64 のみ)。
func DecodePost(samlRequest string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(samlRequest))
	if err != nil {
		return nil, fmt.Errorf("saml: decode POST SAMLRequest base64: %w", err)
	}
	if len(raw) > maxAuthnRequestBytes {
		return nil, fmt.Errorf("saml: AuthnRequest exceeds %d bytes", maxAuthnRequestBytes)
	}
	return raw, nil
}

// ParseAuthnRequest は復号済み XML から AuthnRequest の検証対象値を取り出す。
func ParseAuthnRequest(xml []byte) (AuthnRequest, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(xml); err != nil {
		return AuthnRequest{}, fmt.Errorf("saml: parse AuthnRequest XML: %w", err)
	}
	root := doc.Root()
	if root == nil || root.Tag != "AuthnRequest" {
		return AuthnRequest{}, fmt.Errorf("saml: root element is not AuthnRequest")
	}

	req := AuthnRequest{
		ID:              strings.TrimSpace(root.SelectAttrValue("ID", "")),
		Version:         strings.TrimSpace(root.SelectAttrValue("Version", "")),
		ACSURL:          strings.TrimSpace(root.SelectAttrValue("AssertionConsumerServiceURL", "")),
		ProtocolBinding: strings.TrimSpace(root.SelectAttrValue("ProtocolBinding", "")),
		Destination:     strings.TrimSpace(root.SelectAttrValue("Destination", "")),
		ForceAuthn:      samlBool(root.SelectAttrValue("ForceAuthn", "")),
		IsPassive:       samlBool(root.SelectAttrValue("IsPassive", "")),
	}
	issueInstant := strings.TrimSpace(root.SelectAttrValue("IssueInstant", ""))
	if issueInstant != "" {
		parsed, err := time.Parse(time.RFC3339, issueInstant)
		if err != nil {
			return AuthnRequest{}, fmt.Errorf("saml: invalid AuthnRequest IssueInstant: %w", err)
		}
		req.IssueInstant = parsed.UTC()
	}
	if indexAttr := root.SelectAttr("AssertionConsumerServiceIndex"); indexAttr != nil {
		var index int
		if _, err := fmt.Sscanf(strings.TrimSpace(indexAttr.Value), "%d", &index); err != nil || index < 0 {
			return AuthnRequest{}, fmt.Errorf("saml: invalid AssertionConsumerServiceIndex")
		}
		req.ACSIndex = index
		req.ACSIndexSpecified = true
	}
	if issuer := childByTag(root, "Issuer"); issuer != nil {
		req.Issuer = strings.TrimSpace(issuer.Text())
	}
	if policy := childByTag(root, "NameIDPolicy"); policy != nil {
		req.NameIDFormat = strings.TrimSpace(policy.SelectAttrValue("Format", ""))
	}
	if req.ID == "" {
		return AuthnRequest{}, fmt.Errorf("saml: AuthnRequest is missing ID")
	}
	// ID は replay 表の主キーの成分になる。上限が無いと、相手が決めた長さのまま
	// btree の索引行上限で落ち、SAML の応答ではなく 500 が返る。型付きの
	// LengthError は包まない。この接点の応答形は SAML が決めており、
	// Problem Details を返しても相手は読めない。
	if err := textlimit.CheckKeyString("ID", req.ID, textlimit.LengthProtocolMessageID, textlimit.BytesProtocolMessageID); err != nil {
		return AuthnRequest{}, fmt.Errorf("saml: AuthnRequest %s", err.Error())
	}
	if req.Issuer == "" {
		return AuthnRequest{}, fmt.Errorf("saml: AuthnRequest is missing Issuer")
	}
	if req.Version == "" {
		return AuthnRequest{}, fmt.Errorf("saml: AuthnRequest is missing Version")
	}
	if req.IssueInstant.IsZero() {
		return AuthnRequest{}, fmt.Errorf("saml: AuthnRequest is missing IssueInstant")
	}
	return req, nil
}

func samlBool(value string) bool {
	return strings.EqualFold(value, "true") || strings.TrimSpace(value) == "1"
}

func ParseLogoutRequest(xml []byte) (LogoutRequest, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(xml); err != nil {
		return LogoutRequest{}, fmt.Errorf("saml: parse LogoutRequest XML: %w", err)
	}
	root := doc.Root()
	if root == nil || root.Tag != "LogoutRequest" {
		return LogoutRequest{}, fmt.Errorf("saml: root element is not LogoutRequest")
	}
	req := LogoutRequest{
		ID:          strings.TrimSpace(root.SelectAttrValue("ID", "")),
		Destination: strings.TrimSpace(root.SelectAttrValue("Destination", "")),
	}
	if issuer := childByTag(root, "Issuer"); issuer != nil {
		req.Issuer = strings.TrimSpace(issuer.Text())
	}
	if nameID := childByTag(root, "NameID"); nameID != nil {
		req.NameID = strings.TrimSpace(nameID.Text())
	}
	if req.ID == "" {
		return LogoutRequest{}, fmt.Errorf("saml: LogoutRequest is missing ID")
	}
	if req.Issuer == "" {
		return LogoutRequest{}, fmt.Errorf("saml: LogoutRequest is missing Issuer")
	}
	return req, nil
}

// childByTag は名前空間接頭辞を無視して指定ローカル名の最初の子要素を返す。
func childByTag(parent *etree.Element, tag string) *etree.Element {
	for _, child := range parent.ChildElements() {
		if child.Tag == tag {
			return child
		}
	}
	return nil
}

// ValidatedSignIn は検証を通った SP-initiated SSO 要求の確定結果。
type ValidatedSignIn struct {
	ServiceProvider SamlServiceProvider
	ACSURL          string // 実際に POST する ACS (許可集合内に確定済み)。
	InResponseTo    string // SAMLResponse に往復させる AuthnRequest ID。
	NameIDFormat    string // 発行 assertion の NameID format (要求 > SP 既定)。
}

// ValidateSignIn は要求を SP に解決し、ACS URL と Destination を許可集合に限定する (fail-closed)。
//
//   - Issuer は sp.EntityID と完全一致しなければならない。
//   - Destination 指定時は現在 realm の SSO endpoint と完全一致しなければならない。
//   - AssertionConsumerServiceURL 指定時は sp.ACSURLs の完全一致のみ受理する (open redirect 防止)。
//   - 省略時は sp.ACSURLs の先頭を既定の ACS とする。
//   - NameID format は要求の NameIDPolicy を尊重し、未指定なら SP の claim policy の format を用いる。
//   - IssueInstant は now を基準に検証する。
func ValidateSignIn(req AuthnRequest, sp SamlServiceProvider, expectedDestination string, now time.Time) (ValidatedSignIn, error) {
	// IdP-initiated SSO は AuthnRequest を持たない。ID がある経路は parser が生成する
	// SP-initiated request として全 semantic を必須にする。
	if req.ID != "" {
		if req.Version != "2.0" {
			return ValidatedSignIn{}, fmt.Errorf("saml: unsupported AuthnRequest Version %q", req.Version)
		}
		if req.IssueInstant.IsZero() {
			return ValidatedSignIn{}, fmt.Errorf("saml: AuthnRequest IssueInstant is required")
		}
		if req.IssueInstant.Before(now.Add(-maxAuthnRequestAge)) || req.IssueInstant.After(now.Add(maxAuthnRequestFutureSkew)) {
			return ValidatedSignIn{}, fmt.Errorf("saml: AuthnRequest IssueInstant is outside the accepted window")
		}
	}
	if req.Issuer != sp.EntityID {
		return ValidatedSignIn{}, fmt.Errorf("saml: issuer %q does not match service provider", req.Issuer)
	}
	if req.Destination != "" && req.Destination != expectedDestination {
		return ValidatedSignIn{}, fmt.Errorf("saml: destination %q does not match SSO endpoint", req.Destination)
	}
	if len(sp.ACSURLs) == 0 {
		return ValidatedSignIn{}, fmt.Errorf("saml: service provider %q has no assertion consumer service URL", sp.EntityID)
	}
	if req.ACSURL != "" && req.ACSIndexSpecified {
		return ValidatedSignIn{}, fmt.Errorf("saml: AssertionConsumerServiceURL and AssertionConsumerServiceIndex are mutually exclusive")
	}
	if req.ACSIndexSpecified {
		return ValidatedSignIn{}, fmt.Errorf("saml: AssertionConsumerServiceIndex is not supported")
	}
	if req.ProtocolBinding != "" && req.ProtocolBinding != SamlBindingHTTPPOST {
		return ValidatedSignIn{}, fmt.Errorf("saml: response ProtocolBinding %q is not supported", req.ProtocolBinding)
	}

	acsURL := sp.DefaultACSURL()
	if req.ACSURL != "" {
		if !sp.AllowsACSURL(req.ACSURL) {
			return ValidatedSignIn{}, fmt.Errorf("saml: assertion consumer service URL %q is not allowed", req.ACSURL)
		}
		acsURL = req.ACSURL
	}

	nameIDFormat := sp.ClaimPolicy.NameID.Format
	if req.NameIDFormat != "" && req.NameIDFormat != SamlNameIDFormatUnspecified {
		if !ValidSamlNameIDFormat(req.NameIDFormat) {
			return ValidatedSignIn{}, fmt.Errorf("saml: NameIDPolicy format %q is not supported", req.NameIDFormat)
		}
		nameIDFormat = req.NameIDFormat
	}
	if !ValidSamlNameIDFormat(nameIDFormat) {
		return ValidatedSignIn{}, fmt.Errorf("saml: service provider NameID format %q is not supported", nameIDFormat)
	}

	return ValidatedSignIn{
		ServiceProvider: sp,
		ACSURL:          acsURL,
		InResponseTo:    req.ID,
		NameIDFormat:    nameIDFormat,
	}, nil
}

// RequiresFreshAuth は ForceAuthn=true の要求に対して、既存認証を使ってよいかを判定する。
func RequiresFreshAuth(forceAuthn bool, authTime, now time.Time) bool {
	if !forceAuthn {
		return false
	}
	return now.Sub(authTime) > freshAuthGrace
}

func ParseCertificatePEM(pemText string) (*x509.Certificate, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemText)))
	if block == nil {
		return nil, fmt.Errorf("saml: signing certificate PEM is required")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("saml: parse signing certificate: %w", err)
	}
	return cert, nil
}

func ValidateRequestSignature(binding Binding, xml []byte, rawQuery string, sp SamlServiceProvider) error {
	if !sp.WantAuthnRequestsSigned {
		return nil
	}
	cert, err := ParseCertificatePEM(sp.AuthnRequestSigningCertificatePEM)
	if err != nil {
		return err
	}
	switch binding {
	case BindingRedirect:
		return validateRedirectSignature(rawQuery, cert)
	case BindingPOST:
		return validateXMLSignature(xml, cert)
	default:
		return fmt.Errorf("saml: unsupported binding for signature verification")
	}
}

// redirectSignatureParameters は、HTTP-Redirect の署名に関わる引数の、受け取ったままの値である。
type redirectSignatureParameters struct {
	samlRequest, relayState, sigAlg, signature string
	hasRelayState                              bool
}

// parseRedirectSignatureParameters は、名前だけをデコードして署名に関わる引数を探し、値は
// URL エンコードのまま返す。Bindings 3.4.4.1 は受け取った元の符号化で検証することを求め、
// URL エンコードは一意でないので、デコードして符号化し直した文字列は SP が署名した文字列と
// 一致するとは限らない。HTTP の入口は重複した引数の一つ目を処理に使うので、署名に関わる
// 引数の重複は、検証と処理が別の値を見ないよう拒否する。
func parseRedirectSignatureParameters(rawQuery string) (redirectSignatureParameters, error) {
	// HTTP の入口が捨てる組（`;` 区切り、不正な %XX）を検証だけが見る食い違いを作らない。
	if _, err := url.ParseQuery(rawQuery); err != nil {
		return redirectSignatureParameters{}, fmt.Errorf("saml: parse redirect query: %w", err)
	}
	var (
		params redirectSignatureParameters
		seen   = map[string]bool{}
	)
	for pair := range strings.SplitSeq(rawQuery, "&") {
		rawName, value, _ := strings.Cut(pair, "=")
		name, err := url.QueryUnescape(rawName)
		if err != nil {
			return redirectSignatureParameters{}, fmt.Errorf("saml: parse redirect query: %w", err)
		}
		var target *string
		switch name {
		case "SAMLRequest":
			target = &params.samlRequest
		case "RelayState":
			target = &params.relayState
			params.hasRelayState = true
		case "SigAlg":
			target = &params.sigAlg
		case "Signature":
			target = &params.signature
		default:
			continue
		}
		if seen[name] {
			return redirectSignatureParameters{}, fmt.Errorf("saml: signed Redirect binding repeats %s", name)
		}
		seen[name] = true
		*target = value
	}
	if params.samlRequest == "" || params.sigAlg == "" || params.signature == "" {
		return redirectSignatureParameters{}, fmt.Errorf("saml: signed Redirect binding requires SAMLRequest, SigAlg, and Signature")
	}
	return params, nil
}

// signedContent は Bindings 3.4.4.1 の順に、受け取ったままの値を連結する。
func (p redirectSignatureParameters) signedContent() string {
	signed := "SAMLRequest=" + p.samlRequest
	if p.hasRelayState {
		signed += "&RelayState=" + p.relayState
	}
	return signed + "&SigAlg=" + p.sigAlg
}

func validateRedirectSignature(rawQuery string, cert *x509.Certificate) error {
	params, err := parseRedirectSignatureParameters(rawQuery)
	if err != nil {
		return err
	}
	signed := params.signedContent()
	// クエリ全体が ParseQuery を通っているので、値のデコードは失敗しない。
	sigAlg, _ := url.QueryUnescape(params.sigAlg)
	signature, _ := url.QueryUnescape(params.signature)
	sig, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return fmt.Errorf("saml: decode redirect Signature: %w", err)
	}
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return fmt.Errorf("saml: signing certificate must contain an RSA public key")
	}
	switch sigAlg {
	case "http://www.w3.org/2001/04/xmldsig-more#rsa-sha256":
		sum := sha256.Sum256([]byte(signed))
		if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig); err != nil {
			return fmt.Errorf("saml: invalid redirect signature: %w", err)
		}
	case "http://www.w3.org/2000/09/xmldsig#rsa-sha1":
		sum := sha1.Sum([]byte(signed)) //nolint:gosec // SAML legacy interop: verify-only for configured SP signatures.
		if err := rsa.VerifyPKCS1v15(pub, crypto.SHA1, sum[:], sig); err != nil {
			return fmt.Errorf("saml: invalid redirect signature: %w", err)
		}
	default:
		return fmt.Errorf("saml: unsupported SigAlg %q", sigAlg)
	}
	return nil
}

func validateXMLSignature(xml []byte, cert *x509.Certificate) error {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(xml); err != nil {
		return fmt.Errorf("saml: parse signed XML: %w", err)
	}
	if doc.FindElement("//Signature") == nil {
		return fmt.Errorf("saml: XML signature is required")
	}
	store := &dsig.MemoryX509CertificateStore{Roots: []*x509.Certificate{cert}}
	vctx := dsig.NewDefaultValidationContext(store)
	vctx.IdAttribute = "ID"
	if _, err := vctx.Validate(doc.Root()); err != nil {
		return fmt.Errorf("saml: invalid XML signature: %w", err)
	}
	return nil
}
