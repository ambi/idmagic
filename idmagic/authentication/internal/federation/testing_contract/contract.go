// Package testing_contract defines the shared federation persistence contract.
package testing_contract

import (
	"context"
	"errors"
	"testing"
	"time"

	federationdomain "github.com/ambi/idmagic/idmagic/authentication/internal/federation/domain"
	federationports "github.com/ambi/idmagic/idmagic/authentication/internal/federation/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
)

type Fixture struct {
	Connections federationports.ConnectionRepository
	Attempts    federationports.AttemptStore
	Replay      federationports.ReplayStore
	TenantA     string
	TenantB     string
	ProviderID  string
	State       string
	Now         time.Time
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	t.Run("connection list and deletion are scoped", func(t *testing.T) {
		checkConnections(t, newFixture(t))
	})
	t.Run("consume once and isolate tenants", func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		attempt := &federationdomain.FederatedLoginAttempt{
			State: f.State, TenantID: f.TenantA, ProviderID: f.ProviderID, Protocol: federationdomain.ProtocolOIDC,
			Nonce: "nonce", PKCEVerifier: "verifier", ReturnTo: "/account",
			CreatedAt: f.Now, ExpiresAt: f.Now.Add(time.Minute),
		}
		if err := f.Attempts.Create(ctx, attempt); err != nil {
			t.Fatalf("Save: %v", err)
		}
		if got, err := f.Attempts.Consume(ctx, f.TenantB, f.State, f.Now); got != nil || !errors.Is(err, federationports.ErrAttemptNotFound) {
			t.Fatalf("other tenant Consume = (%+v, %v)", got, err)
		}
		consumed, err := f.Attempts.Consume(ctx, f.TenantA, f.State, f.Now.Add(time.Second))
		if err != nil || consumed == nil || consumed.ConsumedAt == nil || consumed.Nonce != attempt.Nonce {
			t.Fatalf("first Consume = (%+v, %v)", consumed, err)
		}
		if got, err := f.Attempts.Consume(ctx, f.TenantA, f.State, f.Now.Add(2*time.Second)); got != nil || !errors.Is(err, federationports.ErrAttemptConsumed) {
			t.Fatalf("second Consume = (%+v, %v)", got, err)
		}
	})

	t.Run("expired attempt is not consumable", func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		attempt := &federationdomain.FederatedLoginAttempt{
			State: f.State, TenantID: f.TenantA, ProviderID: f.ProviderID, Protocol: federationdomain.ProtocolOIDC,
			CreatedAt: f.Now, ExpiresAt: f.Now.Add(time.Minute),
		}
		if err := f.Attempts.Create(ctx, attempt); err != nil {
			t.Fatalf("Save: %v", err)
		}
		if got, err := f.Attempts.Consume(ctx, f.TenantA, f.State, f.Now.Add(2*time.Minute)); got != nil || !errors.Is(err, federationports.ErrAttemptConsumed) {
			t.Fatalf("expired Consume = (%+v, %v)", got, err)
		}
	})

	// 予約の期限は呼び出し側が渡した検証の時刻で判定する。f.Now は実時計より過去なので、
	// 実装が実時計と比べると、期限内の再予約まで受け入れてしまう。
	t.Run("replay reservation expires on the caller's clock", func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		const ttl = 10 * time.Minute
		steps := []struct {
			name   string
			tenant string
			at     time.Time
			want   bool
		}{
			{"first reservation", f.TenantA, f.Now, true},
			{"same tenant just before expiry", f.TenantA, f.Now.Add(ttl - time.Microsecond), false},
			{"other tenant within the window", f.TenantB, f.Now.Add(time.Minute), true},
			{"same tenant at expiry", f.TenantA, f.Now.Add(ttl), true},
			{"same tenant within the renewed window", f.TenantA, f.Now.Add(ttl + time.Minute), false},
		}
		for _, step := range steps {
			if ok, err := f.Replay.Reserve(ctx, step.tenant, "response", step.at, ttl); err != nil || ok != step.want {
				t.Fatalf("%s: Reserve = (%v, %v), want (%v, nil)", step.name, ok, err, step.want)
			}
		}
	})

	t.Run("replay reservation requires a clock and a positive ttl", func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		if ok, err := f.Replay.Reserve(ctx, f.TenantA, "zero-now", time.Time{}, time.Minute); err == nil || ok {
			t.Fatalf("zero now: Reserve = (%v, %v), want (false, error)", ok, err)
		}
		if ok, err := f.Replay.Reserve(ctx, f.TenantA, "zero-ttl", f.Now, 0); err == nil || ok {
			t.Fatalf("zero ttl: Reserve = (%v, %v), want (false, error)", ok, err)
		}
		// 拒否した入力は予約を残さない。
		if ok, err := f.Replay.Reserve(ctx, f.TenantA, "zero-ttl", f.Now, time.Minute); err != nil || !ok {
			t.Fatalf("after rejected input: Reserve = (%v, %v), want (true, nil)", ok, err)
		}
	})
}

//spec:covers REQ-AUTHENTICATION-025: 接続の一覧と取得は管理者が指定されたテナントの接続の状態と認証方式を読み戻す。
//spec:covers REQ-AUTHENTICATION-037: 削除した接続を以後の一覧から外し、存在しない接続の削除は無作用とする。
func checkConnections(t *testing.T, f Fixture) {
	t.Helper()
	ctx := t.Context()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	// Fixture の接続と別のテナントの接続を置き、一覧と削除の両方で境界を観測する。
	foreign := &federationdomain.IdentityProviderConnection{
		ID: id, TenantID: f.TenantB, DisplayName: "Foreign OIDC",
		Protocol: federationdomain.ProtocolOIDC, Status: federationdomain.ConnectionActive,
		Issuer: "https://foreign.example", ClientID: "foreign-client", AuthorizationEndpoint: "https://foreign.example/auth",
		TokenEndpoint: "https://foreign.example/token", JWKSURI: "https://foreign.example/jwks",
		TokenEndpointAuthMethod: federationdomain.TokenEndpointAuthClientSecretPost,
		ClaimMapping:            federationdomain.ClaimMapping{Subject: "sub", Username: "email"}, LinkingPolicy: federationdomain.LinkingNone,
		CreatedAt: f.Now, UpdatedAt: f.Now,
	}
	if err := f.Connections.Create(ctx, foreign); err != nil {
		t.Fatal(err)
	}
	if err := f.Connections.Delete(ctx, f.TenantB, f.ProviderID); err != nil {
		t.Fatal(err)
	}
	listed, err := f.Connections.List(ctx, f.TenantA)
	if err != nil || len(listed) != 1 || listed[0].ID != f.ProviderID || listed[0].Status != federationdomain.ConnectionActive {
		t.Fatalf("List after foreign Delete = (%+v, %v), want the active connection", listed, err)
	}
	for range 2 {
		if err := f.Connections.Delete(ctx, f.TenantA, f.ProviderID); err != nil {
			t.Fatal(err)
		}
	}
	if listed, err := f.Connections.List(ctx, f.TenantA); err != nil || len(listed) != 0 {
		t.Fatalf("List after Delete = (%+v, %v), want empty", listed, err)
	}
	if listed, err := f.Connections.List(ctx, f.TenantB); err != nil || len(listed) != 1 || listed[0].ID != foreign.ID ||
		listed[0].TokenEndpointAuthMethod != federationdomain.TokenEndpointAuthClientSecretPost {
		t.Fatalf("other tenant List after Delete = (%+v, %v), want the foreign connection with client_secret_post", listed, err)
	}
	found, err := f.Connections.Find(ctx, f.TenantB, foreign.ID)
	if err != nil || found == nil || found.TokenEndpointAuthMethod != federationdomain.TokenEndpointAuthClientSecretPost {
		t.Fatalf("Find = (%+v, %v), want client_secret_post read back", found, err)
	}
	create := func(c *federationdomain.IdentityProviderConnection) error { return f.Connections.Create(ctx, c) }
	load := func() (*federationdomain.IdentityProviderConnection, error) {
		return f.Connections.Find(ctx, f.TenantB, foreign.ID)
	}
	testing_invariants.RequireRejected(t, *foreign, create, load)
	testing_invariants.RequireRejected(t, *foreign, func(c *federationdomain.IdentityProviderConnection) error {
		_, err := f.Connections.Update(ctx, f.TenantB, foreign.ID, "", func(current *federationdomain.IdentityProviderConnection) error {
			*current = *c
			return nil
		})
		return err
	}, load)
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Connections.Update(ctx, f.TenantB, foreign.ID, "", func(*federationdomain.IdentityProviderConnection) error { during(); return nil })
		return err
	})
	other := *foreign
	other.Status, other.Issuer = federationdomain.ConnectionDisabled, "https://other.example"
	testing_invariants.RequireCreateKeepsExisting(t, &other, create, load)
}
