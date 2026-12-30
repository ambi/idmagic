package handlers_http_test

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	federationdomain "github.com/ambi/idmagic/idmagic/authentication/internal/federation/domain"
	federationhttp "github.com/ambi/idmagic/idmagic/authentication/internal/federation/handlers_http"
	federationports "github.com/ambi/idmagic/idmagic/authentication/internal/federation/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/labstack/echo/v5"
)

// connectionChangedAfterLoad は、操作が接続を読んだ直後に、別の要求を一度だけ完了させる。
type connectionChangedAfterLoad struct {
	federationports.ConnectionRepository
	commit func()
}

func (r *connectionChangedAfterLoad) fire() {
	if commit := r.commit; commit != nil {
		r.commit = nil
		commit()
	}
}

func (r *connectionChangedAfterLoad) Find(ctx context.Context, tenantID, id string) (*federationdomain.IdentityProviderConnection, error) {
	connection, err := r.ConnectionRepository.Find(ctx, tenantID, id)
	r.fire()
	return connection, err
}

// Update は行を固定して読むので、割り込む要求は固定の前に完了させる。
func (r *connectionChangedAfterLoad) Update(
	ctx context.Context, tenantID, id, secret string, change func(*federationdomain.IdentityProviderConnection) error,
) (*federationdomain.IdentityProviderConnection, error) {
	r.fire()
	return r.ConnectionRepository.Update(ctx, tenantID, id, secret, change)
}

// 接続を変える操作は、読んでから保存するまでに完了した別の要求の結果を保つ。
//
//spec:covers REQ-AUTHENTICATION-025: 接続の更新、有効化、無効化が、同時に完了した無効化、シークレットの変更、削除を取り消さないこと。
func TestConnectionOperationsKeepAConcurrentChange(t *testing.T) {
	const base = "/api/admin/v1/identity-providers/google"
	settings := func(change map[string]any) map[string]any {
		body := map[string]any{
			"display_name": "Google", "protocol": "oidc", "issuer": "https://accounts.example.com",
			"client_id": "client-1", "authorization_endpoint": "https://accounts.example.com/authorize",
			"token_endpoint": "https://accounts.example.com/token", "jwks_uri": "https://accounts.example.com/jwks",
			"claim_mapping": map[string]string{"subject": "sub", "username": "email"}, "linking_policy": "none",
		}
		maps.Copy(body, change)
		return body
	}
	type call struct {
		method, path string
		body         any
		status       int
	}
	rename := call{http.MethodPut, base, settings(map[string]any{"display_name": "Renamed"}), http.StatusOK}
	replaceSecret := call{http.MethodPut, base, settings(map[string]any{"secret_reference": "replaced-secret"}), http.StatusOK}
	changeIssuer := call{http.MethodPut, base, settings(map[string]any{"issuer": "https://other.example.com"}), http.StatusOK}
	disable := call{http.MethodPost, base + "/disable", nil, http.StatusNoContent}
	activate := call{http.MethodPost, base + "/activate", nil, http.StatusNoContent}
	remove := call{http.MethodDelete, base, nil, http.StatusNoContent}
	missing := func(c call) call { c.status = http.StatusNotFound; return c }

	type state struct{ name, secret, issuer, status string }
	const issuer, active, disabled = "https://accounts.example.com", "active", "disabled"
	for name, tc := range map[string]struct {
		initial               federationdomain.ConnectionStatus
		operation, concurrent call
		want                  *state
	}{
		"更新と無効化":        {federationdomain.ConnectionActive, rename, disable, &state{"Renamed", "original-secret", issuer, disabled}},
		"更新とシークレットの変更":  {federationdomain.ConnectionActive, rename, replaceSecret, &state{"Renamed", "replaced-secret", issuer, active}},
		"無効化とシークレットの変更": {federationdomain.ConnectionActive, disable, replaceSecret, &state{"Google", "replaced-secret", issuer, disabled}},
		"有効化と信頼の根拠の変更":  {federationdomain.ConnectionDisabled, activate, changeIssuer, &state{"Google", "original-secret", "https://other.example.com", active}},
		"信頼の根拠の変更と有効化":  {federationdomain.ConnectionDisabled, changeIssuer, activate, &state{"Google", "original-secret", "https://other.example.com", disabled}},
		"更新と削除":         {federationdomain.ConnectionActive, missing(rename), remove, nil},
		"有効化と削除":        {federationdomain.ConnectionDisabled, missing(activate), remove, nil},
	} {
		t.Run(name, func(t *testing.T) {
			racing := &connectionChangedAfterLoad{}
			e, repos := newAdminServer(t, nil, func(deps *federationhttp.Deps, _ *echo.Echo) {
				racing.ConnectionRepository = deps.Broker.Connections
				deps.Broker.Connections = racing
			})
			now := time.Now().UTC()
			if err := repos.Connections.Create(t.Context(), &federationdomain.IdentityProviderConnection{
				ID: "google", TenantID: tenancydomain.DefaultTenantID, DisplayName: "Google",
				Protocol: federationdomain.ProtocolOIDC, Status: tc.initial,
				Issuer: issuer, ClientID: "client-1", SecretReference: "original-secret",
				AuthorizationEndpoint: "https://accounts.example.com/authorize",
				TokenEndpoint:         "https://accounts.example.com/token", JWKSURI: "https://accounts.example.com/jwks",
				ClaimMapping:  federationdomain.ClaimMapping{Subject: "sub", Username: "email"},
				LinkingPolicy: federationdomain.LinkingNone, CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				t.Fatal(err)
			}
			run := func(c call) {
				response := httptest.NewRecorder()
				e.ServeHTTP(response, adminRequest(t, c.method, c.path, c.body))
				if response.Code != c.status {
					t.Errorf("%s %s = %d %s, want %d", c.method, c.path, response.Code, response.Body, c.status)
				}
			}
			racing.commit = func() { run(tc.concurrent) }
			run(tc.operation)

			got, err := repos.Connections.Find(t.Context(), tenancydomain.DefaultTenantID, "google")
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == nil {
				if got != nil {
					t.Fatalf("削除した接続が作り直された: %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatal("接続がない")
			}
			if stored := (state{got.DisplayName, got.SecretReference, got.Issuer, string(got.Status)}); stored != *tc.want {
				t.Fatalf("stored = %+v, want %+v", stored, *tc.want)
			}
		})
	}
}
