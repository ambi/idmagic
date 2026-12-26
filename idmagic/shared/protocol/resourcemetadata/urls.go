// Package resourcemetadata は、OAuth 2.0 の保護リソースのメタデータ（RFC 9728）の場所を求める。
package resourcemetadata

import (
	"errors"
	"net/url"
	"strings"
)

const wellKnownProtectedResource = "/.well-known/oauth-protected-resource"

// URLs は RFC 9728 §3.1 の path を継いだ URL と、MCP の Authorization 仕様が
// 次に試す origin 直下の URL を、試す順に返す。path が空なら一件である。
func URLs(resource string) ([]string, error) {
	parsed, err := url.Parse(resource)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, errors.New("resource must be an absolute URL")
	}
	origin := parsed.Scheme + "://" + parsed.Host
	path := strings.TrimSuffix(parsed.EscapedPath(), "/")
	if path == "" {
		return []string{origin + wellKnownProtectedResource}, nil
	}
	return []string{origin + wellKnownProtectedResource + path, origin + wellKnownProtectedResource}, nil
}
