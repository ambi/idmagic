package upstream_http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
	"time"

	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
	upstreamoauthports "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/ports"
)

//spec:covers REQ-UPSTREAMOAUTH-010: 内部のアドレスへ接続しないこと、リダイレクトを追わないこと
func TestUpstreamClientRefusesInternalAddressesAndRedirects(t *testing.T) {
	var reached, redirected int
	internal := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached++ }))
	defer internal.Close()

	_, err := New().OpenMCP(context.Background(), upstreamoauthports.OutboundRequest{Method: "GET", URL: internal.URL, AccessToken: "secret"})
	if !errors.Is(err, upstreamoauthports.ErrUpstreamUnreachable) {
		t.Fatalf("err = %v", err)
	}
	if reached != 0 {
		t.Fatal("the hardened client reached a loopback server")
	}

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/next" {
			redirected++
			return
		}
		http.Redirect(w, r, "/next", http.StatusFound)
	}))
	defer target.Close()
	client := &Client{HTTP: withoutRedirects(target.Client())}
	response, err := client.OpenMCP(context.Background(), upstreamoauthports.OutboundRequest{Method: "GET", URL: target.URL + "/start", AccessToken: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusFound || redirected != 0 {
		t.Fatalf("status %d, redirected %d", response.StatusCode, redirected)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-016: 保管したトークンで呼び出し元の Authorization を上書きすること
func TestSendAttachesStoredToken(t *testing.T) {
	var authorization string
	target := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { authorization = r.Header.Get("Authorization") }))
	defer target.Close()
	client := &Client{HTTP: withoutRedirects(target.Client())}
	_, err := client.OpenMCP(context.Background(), upstreamoauthports.OutboundRequest{
		Method: "GET", URL: target.URL, AccessToken: "stored", Headers: map[string]string{"Authorization": "Bearer caller"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if authorization != "Bearer stored" {
		t.Fatalf("authorization = %q", authorization)
	}
}

// 成功の応答は、更新トークンと有効期間を応答にある分だけ返し、有効期間はドメインの上限で頭打ちにする。
//
//spec:covers REQ-UPSTREAMOAUTH-012, REQ-UPSTREAMOAUTH-013: invalid_grant と不正な応答を区別して返すこと、応答にない更新トークンと有効期間を空にし、365 日を超える有効期間を 365 日にすること
func TestRefreshParsesTokenEndpointOutcomes(t *testing.T) {
	cases := []struct {
		name, contentType, body string
		status                  int
		wantOAuthError          string
		// want が nil なら、TokenEndpointError を期待する。
		want *upstreamoauthports.TokenResponse
	}{
		{
			"success", "application/json", `{"access_token":"a","token_type":"bearer","refresh_token":"r","expires_in":60}`, 200, "",
			&upstreamoauthports.TokenResponse{AccessToken: "a", RefreshToken: "r", ExpiresIn: new(time.Minute)},
		},
		{
			"no refresh token and no lifetime", "application/json", `{"access_token":"a","token_type":"Bearer"}`, 200, "",
			&upstreamoauthports.TokenResponse{AccessToken: "a"},
		},
		{
			"lifetime over a year", "application/json", `{"access_token":"a","token_type":"Bearer","expires_in":31536001}`, 200, "",
			&upstreamoauthports.TokenResponse{AccessToken: "a", ExpiresIn: new(upstreamoauthdomain.MaxTokenLifetime)},
		},
		{"invalid_grant", "application/json", `{"error":"invalid_grant"}`, 400, "invalid_grant", nil},
		{"error with 200", "application/json", `{"error":"invalid_grant"}`, 200, "invalid_grant", nil},
		{"html", "text/html", `<html>`, 200, "", nil},
		{"no access token", "application/json", `{"token_type":"bearer"}`, 200, "", nil},
		{"mac token", "application/json", `{"access_token":"a","token_type":"mac"}`, 200, "", nil},
		{"server error", "text/plain", `boom`, 500, "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Accept") != "application/json" {
					t.Error("Accept is not application/json")
				}
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer target.Close()
			client := &Client{HTTP: withoutRedirects(target.Client())}
			response, err := client.Refresh(context.Background(), upstreamoauthports.OAuthClient{TokenEndpoint: target.URL, ClientID: "c", ClientSecret: "s"}, "old")
			if tc.want != nil {
				if err != nil || !reflect.DeepEqual(response, *tc.want) {
					t.Fatalf("response %+v, err %v, want %+v", response, err, *tc.want)
				}
				return
			}
			refused, ok := errors.AsType[*upstreamoauthports.TokenEndpointError](err)
			if !ok || refused.OAuthError != tc.wantOAuthError {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestPostAuthSendsCredentialsInForm(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if _, _, basic := r.BasicAuth(); basic || r.PostForm.Get("client_secret") != "s" || r.PostForm.Get("client_id") != "c" {
			t.Errorf("credentials: %v", r.PostForm)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"a","token_type":"Bearer"}`))
	}))
	defer target.Close()
	client := &Client{HTTP: withoutRedirects(target.Client())}
	if _, err := client.Refresh(context.Background(), upstreamoauthports.OAuthClient{
		TokenEndpoint: target.URL, ClientID: "c", ClientSecret: "s", AuthMethod: upstreamoauthdomain.AuthMethodClientSecretPost,
	}, "old"); err != nil {
		t.Fatal(err)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-004: 保護リソースに束縛した公開クライアントは、交換と更新に resource とクライアント ID を付け、シークレットも Basic 認証も送らない。
func TestTokenRequestsNameTheResource(t *testing.T) {
	var forms []url.Values
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		forms = append(forms, r.PostForm)
		if r.Header.Get("Authorization") != "" {
			t.Errorf("sent Authorization: %s", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"a","token_type":"Bearer"}`))
	}))
	defer target.Close()
	client := &Client{HTTP: withoutRedirects(target.Client())}
	config := upstreamoauthports.OAuthClient{
		TokenEndpoint: target.URL, ClientID: "public", AuthMethod: upstreamoauthdomain.AuthMethodNone, Resource: "https://mcp.example/mcp",
	}
	if _, err := client.ExchangeCode(t.Context(), config, "code", "verifier", "https://idp.example/callback"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Refresh(t.Context(), config, "refresh"); err != nil {
		t.Fatal(err)
	}
	for _, form := range forms {
		if form.Get("resource") != "https://mcp.example/mcp" || form.Get("client_id") != "public" || form.Has("client_secret") {
			t.Fatalf("form = %v", form)
		}
	}
	if len(forms) != 2 {
		t.Fatalf("sent %d requests", len(forms))
	}
}

//spec:covers REQ-UPSTREAMOAUTH-020: 検出と登録の要求も内部のアドレスへ接続せず、リダイレクトを追わない。
func TestDiscoveryRequestsAreRestricted(t *testing.T) {
	reached := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached++
		http.Redirect(w, r, "/next", http.StatusFound)
	}))
	defer target.Close()
	send := func(client *Client) (statuses []int, errs []error) {
		status, _, err := client.Probe(t.Context(), target.URL)
		documentStatus, _, documentErr := client.GetDocument(t.Context(), target.URL)
		_, registerErr := client.RegisterClient(t.Context(), upstreamoauthports.ClientRegistration{Endpoint: target.URL, AuthMethod: upstreamoauthdomain.AuthMethodNone})
		return []int{status, documentStatus}, []error{err, documentErr, registerErr}
	}
	if _, errs := send(New()); reached != 0 || errs[0] == nil || errs[1] == nil || errs[2] == nil {
		t.Fatalf("reached %d times, errs = %v", reached, errs)
	}
	statuses, errs := send(&Client{HTTP: withoutRedirects(target.Client())})
	if reached != 3 || statuses[0] != http.StatusFound || statuses[1] != http.StatusFound || !errors.Is(errs[2], upstreamoauthports.ErrClientRegistrationRefused) {
		t.Fatalf("reached %d times, statuses = %v, errs = %v", reached, statuses, errs)
	}
}
