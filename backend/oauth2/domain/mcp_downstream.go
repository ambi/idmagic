package domain

import (
	"errors"
	"net/url"
	"slices"
	"strings"
)

// maxDownstreamScopes は交換先に登録できるスコープの数の上限である (REQ-OAUTH2-143)。
const maxDownstreamScopes = 32

// McpDownstream は、MCP サーバーの登録が持つトークン交換の宛先である。交換先を別の登録にせず、交換の可否と、
// 発行するトークンの aud とスコープをここから導く (REQ-OAUTH2-079)。
type McpDownstream struct {
	Resource string   `json:"resource"`
	Scopes   []string `json:"scopes"`
}

func (d McpDownstream) validate() error {
	parsed, err := url.Parse(d.Resource)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || strings.Contains(d.Resource, "#") {
		return errors.New("downstream resource must be an https URL without a fragment")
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
