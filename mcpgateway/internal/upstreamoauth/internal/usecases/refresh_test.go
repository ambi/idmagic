package usecases

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/ambi/idmagic/mcpgateway/internal/shared/events"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/db_postgres"
	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
	upstreamoauthports "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/ports"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/testing_postgres"
)

type fakeUpstream struct {
	mu        sync.Mutex
	refreshes []string
	sent      []string
	refresh   func(token string) (upstreamoauthports.TokenResponse, error)
	send      func(upstreamoauthports.OutboundRequest) (*http.Response, error)
}

func (f *fakeUpstream) OpenMCP(_ context.Context, request upstreamoauthports.OutboundRequest) (*http.Response, error) {
	f.mu.Lock()
	f.sent = append(f.sent, request.AccessToken)
	f.mu.Unlock()
	if f.send != nil {
		return f.send(request)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(""))}, nil
}

func (*fakeUpstream) ExchangeCode(context.Context, upstreamoauthports.OAuthClient, string, string, string) (upstreamoauthports.TokenResponse, error) {
	return upstreamoauthports.TokenResponse{}, errors.New("unused")
}

func (f *fakeUpstream) Refresh(_ context.Context, _ upstreamoauthports.OAuthClient, token string) (upstreamoauthports.TokenResponse, error) {
	f.mu.Lock()
	f.refreshes = append(f.refreshes, token)
	f.mu.Unlock()
	return f.refresh(token)
}

func (*fakeUpstream) Revoke(context.Context, upstreamoauthports.OAuthClient, string, string) error {
	return nil
}

const (
	testTenant = "00000000-0000-4000-8000-000000000001"
	testUser   = "00000000-0000-4000-8000-0000000000a1"
)

type fixture struct {
	deps      Deps
	upstream  *fakeUpstream
	connector *upstreamoauthdomain.Connector
	now       time.Time
	events    []events.Event
}

func newFixture(t *testing.T, access, refresh string, expiresIn time.Duration) *fixture {
	t.Helper()
	pool, cipher := testing_postgres.Pool(t), testing_postgres.PlainCipher{}
	f := &fixture{upstream: &fakeUpstream{}, now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	f.connector = &upstreamoauthdomain.Connector{
		ID: uuid.NewV4().String(), TenantID: testTenant, Name: "c", Status: upstreamoauthdomain.ConnectorActive,
		AuthorizationEndpoint: "https://idp.example.com/a", TokenEndpoint: "https://idp.example.com/t", Version: 1,
		ClientID: "client", ClientSecret: "secret",
		RegistrationMethod: upstreamoauthdomain.RegistrationManual, TokenEndpointAuthMethod: upstreamoauthdomain.AuthMethodClientSecretBasic,
		CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), UpdatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}
	f.deps = Deps{
		Connectors:  &db_postgres.ConnectorRepository{Pool: pool, Cipher: cipher},
		Connections: &db_postgres.ConnectionRepository{Pool: pool, Cipher: cipher}, Attempts: &db_postgres.AttemptStore{Pool: pool, Cipher: cipher}, Upstream: f.upstream,
		Now:  func() time.Time { return f.now },
		Emit: func(event events.Event) { f.events = append(f.events, event) },
		// 待機の間に時間だけを進める。
		Sleep: func(context.Context, time.Duration) error { f.now = f.now.Add(refreshPollStep); return nil },
	}
	ctx := context.Background()
	if err := f.deps.Connectors.Create(ctx, f.connector); err != nil {
		t.Fatal(err)
	}
	expires := f.now.Add(expiresIn)
	if err := f.deps.Connections.SaveLinked(ctx, &upstreamoauthdomain.Connection{
		ID: uuid.NewV4().String(), TenantID: testTenant, ConnectorID: f.connector.ID, UserID: testUser, Status: upstreamoauthdomain.ConnectionActive,
		AccessToken: access, RefreshToken: refresh, ExpiresAt: &expires, UpdatedAt: f.now,
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) execute() (*http.Response, error) {
	response, err := ExecuteMCP(context.Background(), f.deps, f.upstream, ExecuteInput{
		TenantID: testTenant, ConnectorID: f.connector.ID, Method: "POST", URL: "https://api.example.com/v1",
	}, upstreamoauthdomain.CallerToken{Subject: testUser})
	if response != nil {
		_ = response.Body.Close()
	}
	return response, err
}

func (f *fixture) connection(t *testing.T) *upstreamoauthdomain.Connection {
	t.Helper()
	connection, err := f.deps.Connections.Find(context.Background(), testTenant, f.connector.ID, testUser)
	if err != nil {
		t.Fatal(err)
	}
	return connection
}

func (f *fixture) eventTypes() []string {
	types := make([]string, len(f.events))
	for i, event := range f.events {
		types[i] = event.EventType()
	}
	return types
}

//spec:covers REQ-UPSTREAMOAUTH-013: invalid_grant だけが接続を落とし、ほかの失敗は接続を変えず 503 にすること
func TestRefreshFailureClassification(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		wantErr error
		reauth  bool
	}{
		{"invalid_grant", &upstreamoauthports.TokenEndpointError{Status: 400, OAuthError: "invalid_grant"}, ErrReauthorizationRequired, true},
		{"invalid_client", &upstreamoauthports.TokenEndpointError{Status: 401, OAuthError: "invalid_client"}, ErrTemporarilyUnavailable, false},
		{"unauthorized_client", &upstreamoauthports.TokenEndpointError{Status: 400, OAuthError: "unauthorized_client"}, ErrTemporarilyUnavailable, false},
		{"temporarily_unavailable", &upstreamoauthports.TokenEndpointError{Status: 503, OAuthError: "temporarily_unavailable"}, ErrTemporarilyUnavailable, false},
		{"malformed", &upstreamoauthports.TokenEndpointError{Status: 200}, ErrTemporarilyUnavailable, false},
		{"network", upstreamoauthports.ErrUpstreamUnreachable, ErrTemporarilyUnavailable, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, "old", "refresh", 0)
			f.upstream.refresh = func(string) (upstreamoauthports.TokenResponse, error) {
				return upstreamoauthports.TokenResponse{}, tc.err
			}
			if _, err := f.execute(); !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v", err)
			}
			if len(f.upstream.sent) != 0 {
				t.Fatal("an expired token was sent")
			}
			connection := f.connection(t)
			if tc.reauth {
				if connection.Status != upstreamoauthdomain.ConnectionReauthorizationRequired || connection.AccessToken != "" || connection.RefreshToken != "" {
					t.Fatalf("connection: %+v", connection)
				}
				if types := f.eventTypes(); len(types) != 1 || types[0] != "UpstreamOAuthConnectionReauthorizationRequired" {
					t.Fatalf("events: %v", types)
				}
				return
			}
			if connection.Status != upstreamoauthdomain.ConnectionActive || connection.RefreshToken != "refresh" {
				t.Fatalf("connection changed: %+v", connection)
			}
			// リースを手放しているので、回復後の次の要求が更新できる。
			f.upstream.refresh = func(string) (upstreamoauthports.TokenResponse, error) {
				return upstreamoauthports.TokenResponse{AccessToken: "new"}, nil
			}
			if _, err := f.execute(); err != nil {
				t.Fatalf("after recovery: %v", err)
			}
		})
	}
}

//spec:covers REQ-UPSTREAMOAUTH-013: 更新トークンのない期限切れの接続が再認可必須になること
func TestExpiredConnectionWithoutRefreshTokenRequiresReauthorization(t *testing.T) {
	f := newFixture(t, "old", "", 0)
	if _, err := f.execute(); !errors.Is(err, ErrReauthorizationRequired) {
		t.Fatalf("err = %v", err)
	}
	if status := f.connection(t).Status; status != upstreamoauthdomain.ConnectionReauthorizationRequired {
		t.Fatalf("status = %s", status)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-012: 期限の境界。60 秒未満は更新し、以上は更新しないこと
func TestRefreshHappensWithinSkewOnly(t *testing.T) {
	f := newFixture(t, "current", "refresh", upstreamoauthdomain.RefreshSkew)
	f.upstream.refresh = func(string) (upstreamoauthports.TokenResponse, error) {
		return upstreamoauthports.TokenResponse{AccessToken: "new"}, nil
	}
	if _, err := f.execute(); err != nil {
		t.Fatal(err)
	}
	if len(f.upstream.refreshes) != 1 {
		t.Fatalf("at the skew boundary: %d refreshes", len(f.upstream.refreshes))
	}
	g := newFixture(t, "current", "refresh", upstreamoauthdomain.RefreshSkew+time.Second)
	if _, err := g.execute(); err != nil {
		t.Fatal(err)
	}
	if len(g.upstream.refreshes) != 0 || g.upstream.sent[0] != "current" {
		t.Fatalf("beyond the skew: %v, %v", g.upstream.refreshes, g.upstream.sent)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-012: 回転した更新トークンを保存し、応答になければ維持すること
func TestRefreshStoresRotationAndKeepsOmittedToken(t *testing.T) {
	f := newFixture(t, "old", "r1", 0)
	f.upstream.refresh = func(string) (upstreamoauthports.TokenResponse, error) {
		return upstreamoauthports.TokenResponse{AccessToken: "a2", RefreshToken: "r2"}, nil
	}
	if _, err := f.execute(); err != nil {
		t.Fatal(err)
	}
	if got := f.connection(t); got.AccessToken != "a2" || got.RefreshToken != "r2" {
		t.Fatalf("rotation: %+v", got)
	}
	g := newFixture(t, "old", "r1", 0)
	g.upstream.refresh = func(string) (upstreamoauthports.TokenResponse, error) {
		return upstreamoauthports.TokenResponse{AccessToken: "a2"}, nil
	}
	if _, err := g.execute(); err != nil {
		t.Fatal(err)
	}
	if got := g.connection(t); got.RefreshToken != "r1" {
		t.Fatalf("omitted: %+v", got)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-012: 他者のリースの間は待ち、10 秒で 503 を返すこと
func TestWaitingForAnotherRefreshGivesUp(t *testing.T) {
	f := newFixture(t, "old", "r1", 0)
	connection := f.connection(t)
	acquired, err := f.deps.Connections.AcquireRefreshLease(context.Background(), testTenant, connection.ID, connection.TokenVersion, f.now, f.now.Add(time.Hour))
	if err != nil || !acquired {
		t.Fatal(err)
	}
	f.upstream.refresh = func(string) (upstreamoauthports.TokenResponse, error) {
		return upstreamoauthports.TokenResponse{AccessToken: "x"}, nil
	}
	start := f.now
	if _, err := f.execute(); !errors.Is(err, ErrTemporarilyUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if len(f.upstream.refreshes) != 0 || f.now.Sub(start) < refreshWait {
		t.Fatalf("refreshes %d, waited %s", len(f.upstream.refreshes), f.now.Sub(start))
	}
}

//spec:covers REQ-UPSTREAMOAUTH-015: 到達できない上流を状態コード 0 で記録すること
func TestUnreachableUpstreamIsRecorded(t *testing.T) {
	f := newFixture(t, "old", "", time.Hour)
	f.upstream.send = func(upstreamoauthports.OutboundRequest) (*http.Response, error) {
		return nil, upstreamoauthports.ErrUpstreamUnreachable
	}
	if _, err := f.execute(); !errors.Is(err, upstreamoauthports.ErrUpstreamUnreachable) {
		t.Fatalf("err = %v", err)
	}
	performed, ok := f.events[0].(*upstreamoauthdomain.UpstreamOAuthExecutionPerformed)
	if !ok || performed.UpstreamStatus != 0 {
		t.Fatalf("event: %+v", f.events[0])
	}
}
