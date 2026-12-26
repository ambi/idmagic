package domain

import (
	"encoding/json"
	"errors"
	"net/netip"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/ambi/idmagic/backend/shared/security/safehttp"
)

// ValidateMcpUpstreamURL は DNS に触れず、解釈が一意な HTTPS 宛先だけを許す。
// ホスト名の全アドレスは、HTTP クライアントが接続する時点で別に検査する。
func ValidateMcpUpstreamURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(u.Hostname(), "%\\") {
		return errors.New("upstream_url must be an HTTPS URL without credentials, query, or fragment")
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !safehttp.IsPublicIP(ip.AsSlice()) {
		return errors.New("upstream_url must not use a non-public IP address")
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
