package upstream_http

import (
	"net/http"
	"slices"
	"testing"
)

// GitHub の文書は、JSON の応答の scope を "repo,gist" と示す。RFC 6749 §3.3 の空白区切りと、どちらも読む。
//
//spec:covers REQ-UPSTREAMOAUTH-004: 付与スコープを空白とカンマのどちらの区切りからも読み取ること
func TestParseTokenResponseReadsBothScopeDelimiters(t *testing.T) {
	for name, scope := range map[string]string{"空白": "repo gist", "カンマ": "repo,gist", "カンマと空白": "repo, gist"} {
		t.Run(name, func(t *testing.T) {
			response := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json; charset=utf-8"}}}
			got, err := parseTokenResponse(response, []byte(`{"access_token":"token","token_type":"bearer","scope":"`+scope+`"}`))
			if err != nil || !slices.Equal(got.Scopes, []string{"repo", "gist"}) {
				t.Fatalf("scopes = (%q, %v)", got.Scopes, err)
			}
		})
	}
}
