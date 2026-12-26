package verification_http

import (
	"slices"
	"strings"

	mcpgatewaydomain "github.com/ambi/idmagic/backend/mcpgateway/internal/domain"
)

// 受け付けるトークンの種類である。TokenTypeNone は JOSE ヘッダーに typ がないことを表す。
const (
	TokenTypeAccessToken = "at+jwt"
	TokenTypeJWT         = "JWT"
	TokenTypeNone        = "none"
)

// TokenConditions は IdMagic 以外の IdP のトークンを受け付ける条件である (REQ-MCPGATEWAY-025)。
// 発行者は Verifier.RealmURL が持つ。
type TokenConditions struct {
	Audience   string
	TokenTypes []string
	Algorithms []string
	ScopeClaim string
	// SubjectClaim は外部サービスの接続の本人を表すクレームで、空なら sub である (REQ-MCPGATEWAY-036)。
	SubjectClaim string
}

// tokenType は JOSE ヘッダーの種類を返す。知らない種類は空にする。
func tokenType(header map[string]any) string {
	raw, present := header["typ"]
	if !present {
		return TokenTypeNone
	}
	typ, _ := raw.(string)
	switch strings.TrimPrefix(strings.ToLower(typ), "application/") {
	case "at+jwt":
		return TokenTypeAccessToken
	case "jwt":
		return TokenTypeJWT
	}
	return ""
}

// accept は署名と標準のクレームの検証を通ったトークンから、判定に使う値を読む。ID トークンは同じ発行者の署名と
// 宛先を持ち得るので、at+jwt でないトークンにはスコープのクレームを求める。
func (c *TokenConditions) accept(typ string, claims map[string]any) (Verified, bool) {
	raw, present := claims[c.ScopeClaim]
	scopes, valid := scopeValues(raw)
	if (present && !valid) || (!present && typ != TokenTypeAccessToken) {
		return Verified{}, false
	}
	// 確かめられない束縛を持つトークンを Bearer として通さない。
	if raw, bound := claims["cnf"]; bound {
		confirmation, _ := raw.(map[string]any)
		if jkt, _ := confirmation["jkt"].(string); jkt == "" {
			return Verified{}, false
		}
	}
	subject, _ := claims["sub"].(string)
	if subject == "" {
		return Verified{}, false
	}
	connectionSubject := subject
	if c.SubjectClaim != "" {
		connectionSubject, _ = claims[c.SubjectClaim].(string)
	}
	return Verified{Scopes: scopes, Principal: mcpgatewaydomain.Principal{Subject: subject, ConnectionSubject: connectionSubject}}, true
}

func (c *TokenConditions) acceptsType(typ string) bool {
	return typ != "" && slices.Contains(c.TokenTypes, typ)
}

// scopeValues は空白で区切った文字列か文字列の配列のスコープを読む。
func scopeValues(raw any) ([]string, bool) {
	switch value := raw.(type) {
	case string:
		return strings.Fields(value), true
	case []any:
		scopes := make([]string, 0, len(value))
		for _, item := range value {
			scope, ok := item.(string)
			if !ok {
				return nil, false
			}
			scopes = append(scopes, scope)
		}
		return scopes, true
	}
	return nil, false
}
