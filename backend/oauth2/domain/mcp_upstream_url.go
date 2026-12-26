package domain

import (
	"encoding/json"
	"errors"
	"net/netip"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/ambi/idmagic/backend/shared/security/safehttp"
)

var errMcpUpstreamURL = errors.New("upstream_url must be an HTTPS URL without credentials, query, or fragment")

// ValidateMcpUpstreamURL は DNS に触れず、解釈が一意な HTTPS 宛先だけを許す。
// ホスト名の全アドレスは、HTTP クライアントが接続する時点で別に検査する。
func ValidateMcpUpstreamURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return errMcpUpstreamURL
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !safehttp.IsPublicIP(ip.AsSlice()) {
		return errors.New("upstream_url must not use a non-public IP address")
	}
	return validateUnambiguousURL(u)
}

// IsLoopbackHTTPURL は、解釈が一意で、この端末の外へ出ないループバック宛ての HTTP の URL かを返す。
// 発行者がこの形なら、手元の開発環境である (REQ-OAUTH2-137)。
func IsLoopbackHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || validateUnambiguousURL(u) != nil {
		return false
	}
	ip, err := netip.ParseAddr(u.Hostname())
	return u.Hostname() == "localhost" || err == nil && ip.Unmap().IsLoopback()
}

func validateUnambiguousURL(u *url.URL) error {
	if u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(u.Hostname(), "%\\") {
		return errMcpUpstreamURL
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return errors.New("upstream_url has an invalid port")
		}
	}
	if u.EscapedPath() != u.Path || strings.Contains(u.Path, "\\") || strings.Contains(u.Path, "//") || (u.Path != "" && u.Path != path.Clean(u.Path) && u.Path != path.Clean(u.Path)+"/") {
		return errors.New("upstream_url must not have an ambiguous path")
	}
	return nil
}

// DeclaresDPoPRequired は、保護リソースのメタデータの本文が、登録の resource のものであり、DPoP に束縛した
// トークンを必須と宣言しているかを返す (REQ-OAUTH2-137)。ほかの項目の有無と誤りは問わない。
func DeclaresDPoPRequired(raw []byte, resource string) bool {
	var document map[string]json.RawMessage
	if json.Unmarshal(raw, &document) != nil {
		return false
	}
	var declared string
	var required bool
	return json.Unmarshal(document["resource"], &declared) == nil && declared == resource &&
		json.Unmarshal(document["dpop_bound_access_tokens_required"], &required) == nil && required
}

// DeclaredMcpScopes は、保護リソースのメタデータの本文が登録の resource のものであるときに、scopes_supported の
// うち割当に使えるスコープを宣言の順に返す (REQ-OAUTH2-144)。本文が別の resource のものか、読めなければ偽を返す。
func DeclaredMcpScopes(raw []byte, resource string) ([]string, bool) {
	var document struct {
		Resource string   `json:"resource"`
		Scopes   []string `json:"scopes_supported"`
	}
	if json.Unmarshal(raw, &document) != nil || document.Resource != resource {
		return nil, false
	}
	scopes := []string{}
	for _, scope := range document.Scopes {
		// openid と offline_access は認可サーバーの動作を決めるスコープで、MCP サーバーの権限ではない。
		if scope == "openid" || scope == "offline_access" || !isScopeToken(scope) || slices.Contains(scopes, scope) {
			continue
		}
		scopes = append(scopes, scope)
	}
	return scopes, true
}

// isScopeToken は RFC 6749 §3.3 の scope-token の文字だけからなるかを返す。
func isScopeToken(scope string) bool {
	return scope != "" && !strings.ContainsFunc(scope, func(r rune) bool {
		return r < 0x21 || r > 0x7e || r == '"' || r == '\\'
	})
}
