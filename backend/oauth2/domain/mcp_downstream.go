package domain

import (
	"errors"
	"net/url"
	"slices"
	"strings"
)

// maxDownstreamScopes は上流の宛先に登録できるスコープの数の上限である (REQ-OAUTH2-117)。
const maxDownstreamScopes = 32

// McpDownstream は、セルフホスト型のゲートウェイが許可を伴う交換で得るトークンの宛先である。
// 上流を別の登録にせず、交換の可否と、発行するトークンの aud とスコープをここから導く (REQ-OAUTH2-079)。
type McpDownstream struct {
	Resource string   `json:"resource"`
	Scopes   []string `json:"scopes"`
}

// TokenExchangeResource は、評価が交換の許可を出せる唯一の宛先を返す。交換先がなければ空を返す。
func (m McpResourceServer) TokenExchangeResource() string {
	switch {
	case m.Downstream != nil:
		return m.Downstream.Resource
	case m.Hosting != nil && m.Hosting.Authentication == "token_exchange":
		return m.Hosting.UpstreamURL
	}
	return ""
}

// DownstreamFor は、client に束縛した有効な登録の上流の宛先が resource であれば、その宛先を返す。
func (m McpResourceServer) DownstreamFor(clientID, resource string) *McpDownstream {
	if !m.IsActive() || m.ClientID == "" || m.ClientID != clientID || m.Downstream == nil || m.Downstream.Resource != resource {
		return nil
	}
	return m.Downstream
}

func (m McpResourceServer) validateDownstream() error {
	d := m.Downstream
	if d == nil {
		return nil
	}
	if m.Hosting != nil {
		return errors.New("downstream is only valid for a self-hosted gateway")
	}
	if m.ClientID == "" {
		return errors.New("downstream requires an evaluation client")
	}
	parsed, err := url.Parse(d.Resource)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.Fragment != "" || strings.Contains(d.Resource, "#") {
		return errors.New("downstream resource must be an https URL without a fragment")
	}
	if d.Resource == m.Resource {
		return errors.New("downstream resource must differ from the resource server")
	}
	if len(d.Scopes) == 0 || len(d.Scopes) > maxDownstreamScopes {
		return errors.New("downstream scopes must contain between 1 and 32 scopes")
	}
	for i, scope := range d.Scopes {
		switch {
		case scope == "" || strings.ContainsFunc(scope, isScopeSeparator):
			return errors.New("downstream scopes must be single scope tokens")
		case scope == OfflineAccessScope || strings.HasPrefix(scope, "account:"):
			return errors.New("downstream scopes must not include offline_access or account scopes")
		case slices.Contains(d.Scopes[:i], scope):
			return errors.New("downstream scopes must not repeat")
		}
	}
	return nil
}

// isScopeSeparator は RFC 6749 の scope-token に使えない文字を判定する。
func isScopeSeparator(r rune) bool {
	return r <= ' ' || r == '"' || r == '\\' || r > '~'
}
