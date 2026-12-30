package usecases

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	directoryports "github.com/ambi/idmagic/idmagic/sourcing/directory/ports"
	directorydb "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/db_postgres"
	directorydomain "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/domain"
	directoryinternalports "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/ports"
	scimdb "github.com/ambi/idmagic/idmagic/sourcing/internal/scim/db_postgres"
	scimports "github.com/ambi/idmagic/idmagic/sourcing/scim/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

func delegationFixture(t *testing.T) (context.Context, *Delegation, directorydomain.Connector, map[string]any) {
	t.Helper()
	ctx := testing_tenant.Default(t.Context())
	tenantID := tenantports.TenantID(ctx)
	service := New(&directorydb.ConnectorRepository{Pool: rows.DB(t)}, nil, nil)
	grant, err := service.Create(ctx, tenantID, "AD")
	if err != nil {
		t.Fatal(err)
	}
	c, err := service.Enroll(ctx, tenantID, grant.Token, ecJWK)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	jwk := map[string]any{"kty": "EC", "crv": "P-256", "x": base64.RawURLEncoding.EncodeToString(point[1:33]), "y": base64.RawURLEncoding.EncodeToString(point[33:65])}
	correlations := &directorydb.CorrelationRepository{Pool: rows.DB(t)}
	d := &Delegation{Service: service, Correlations: correlations, Challenges: &directorydb.PasswordChallengeStore{Pool: rows.DB(t)}, Locks: &directorydb.IngestionRunRepository{Pool: rows.DB(t)}, Users: idmanagement.NewPostgresModule(rows.DB(t)).UserRepo, Now: time.Now}
	if err := testing_put.User(ctx, d.Users, &userdomain.User{ID: rows.ID("directory-user"), TenantID: tenantID, PreferredUsername: "directory-user", CreatedAt: time.Now(), UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := correlations.SaveUserCorrelation(ctx, directoryports.UserCorrelation{TenantID: tenantID, ConnectorID: c.ID, UserID: rows.ID("directory-user"), ExternalID: "external-user", LastSeenRunID: rows.ID("run")}); err != nil {
		t.Fatal(err)
	}
	return ctx, d, c, jwk
}

//spec:covers REQ-SOURCING-034: 関連付けの解除より前に配送した照合が成功しても、解除後には認証に使わない。
func TestSCIMDelegationRejectsAnInFlightResultAfterUnlinking(t *testing.T) {
	ctx, d, c, jwk := delegationFixture(t)
	grant, err := d.Service.CreateWithSCIMSource(ctx, c.TenantID, "SCIM AD", rows.ID("source-token"), "")
	if err != nil {
		t.Fatal(err)
	}
	connector, err := d.Service.Enroll(ctx, c.TenantID, grant.Token, ecJWK)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.RegisterEncryption(ctx, connector, jwk); err != nil {
		t.Fatal(err)
	}
	connector, err = d.Configure(ctx, connector.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	d.ScimRefs = &scimdb.ScimRepository{Pool: rows.DB(t)}
	if err := testing_put.User(ctx, d.Users, &userdomain.User{ID: rows.ID("scim-user"), TenantID: c.TenantID, PreferredUsername: "scim-user", CreatedAt: time.Now(), UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	ref := scimports.ScimUserRef{TenantID: c.TenantID, UserID: rows.ID("scim-user"), ScimID: "scim-id", SourceTokenID: rows.ID("source-token"), SourceAnchor: "MDEyMzQ1Njc4OWFiY2RlZg=="}
	if err := d.ScimRefs.CreateUserRef(ctx, &ref); err != nil {
		t.Fatal(err)
	}
	ref.DelegationConnectorID, ref.DelegationExternalID = connector.ID, "ESIzRFVmd4iZqrvM3e7/AA=="
	if err := d.ScimRefs.SetUserDelegation(ctx, ref); err != nil {
		t.Fatal(err)
	}
	result := make(chan PasswordVerification, 1)
	go func() { got, _ := d.Verify(ctx, ref.UserID, "password"); result <- got }()
	challenge, err := d.Poll(ctx, connector)
	if err != nil || challenge == nil {
		t.Fatalf("poll: %+v %v", challenge, err)
	}
	if err := d.UnlinkSCIMUser(ctx, connector.ID, ref.UserID); err != nil {
		t.Fatal(err)
	}
	if err := d.Complete(ctx, connector, challenge.ID, directorydomain.PasswordAccepted); err != nil {
		t.Fatal(err)
	}
	if got := <-result; !got.Delegated || got.Result == directorydomain.PasswordAccepted {
		t.Fatalf("accepted result after unlink: %+v", got)
	}
	if local, err := d.AllowsLocalPassword(ctx, ref.UserID); err != nil || !local {
		t.Fatalf("local password after unlink=%v, %v", local, err)
	}
}

//spec:covers REQ-SOURCING-027 REQ-AUTHENTICATION-044: 能力とローカル資格情報の検査を通った設定だけが有効になり、停止時にもローカル認証を許さない。
func TestDelegationConfigurationRejectsLocalCredentialsAndRetainsItsAuthority(t *testing.T) {
	ctx, d, c, jwk := delegationFixture(t)
	if _, err := d.Configure(ctx, c.ID, true); !errors.Is(err, directoryinternalports.ErrDelegationUnavailable) {
		t.Fatalf("enable without capability: %v", err)
	}
	if _, err := d.RegisterEncryption(ctx, c, ecJWK); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("signing key reused: %v", err)
	}
	if _, err := d.RegisterEncryption(ctx, c, jwk); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Users.Update(ctx, rows.ID("directory-user"), func(u *userdomain.User) (bool, error) { u.PasswordHash = "local-hash"; return true, nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Configure(ctx, c.ID, true); !errors.Is(err, directoryinternalports.ErrDelegationUnavailable) {
		t.Fatalf("enable with local hash: %v", err)
	}
	if _, err := d.Users.Update(ctx, rows.ID("directory-user"), func(u *userdomain.User) (bool, error) { u.PasswordHash = ""; return true, nil }); err != nil {
		t.Fatal(err)
	}
	c, err := d.Configure(ctx, c.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if local, err := d.AllowsLocalPassword(ctx, rows.ID("directory-user")); err != nil || local {
		t.Fatalf("local write allowed=%v err=%v", local, err)
	}
	if local, err := d.AllowsLocalPassword(ctx, rows.ID("unrelated-user")); err != nil || !local {
		t.Fatalf("unrelated user changed=%v err=%v", local, err)
	}
	if _, err := d.Service.Disable(ctx, c.TenantID, c.ID); err != nil {
		t.Fatal(err)
	}
	got, err := d.Verify(ctx, rows.ID("directory-user"), "password")
	if err != nil || !got.Delegated || got.Result != directorydomain.PasswordConnectorUnavailable {
		t.Fatalf("disabled authority=%+v %v", got, err)
	}
	if local, err := d.AllowsLocalPassword(ctx, rows.ID("directory-user")); err != nil || local {
		t.Fatalf("disabled authority allowed local write=%v %v", local, err)
	}
}

//spec:covers REQ-SOURCING-026: 返答を受理する前に設定の世代を変えると、旧要求で認証できない。
func TestDelegationRejectsAResultFromAnEarlierConfiguration(t *testing.T) {
	ctx, d, c, jwk := delegationFixture(t)
	if _, err := d.RegisterEncryption(ctx, c, jwk); err != nil {
		t.Fatal(err)
	}
	c, err := d.Configure(ctx, c.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	wait, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan PasswordVerification, 1)
	go func() { result, _ := d.Verify(wait, rows.ID("directory-user"), "password"); done <- result }()
	challenge, err := d.Poll(wait, c)
	if err != nil || challenge == nil {
		t.Fatalf("poll=%+v %v", challenge, err)
	}
	if _, err := d.Configure(ctx, c.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := d.Complete(ctx, c, challenge.ID, directorydomain.PasswordAccepted); !errors.Is(err, directoryinternalports.ErrDelegationUnavailable) {
		t.Fatalf("old generation accepted: %v", err)
	}
	cancel()
	result := <-done
	if !result.Delegated || result.Result != directorydomain.PasswordConnectorUnavailable {
		t.Fatalf("old result=%+v", result)
	}
	if item, err := d.Challenges.Find(ctx, c.TenantID, challenge.ID); err != nil || item != nil {
		t.Fatalf("cancelled request remains=%+v %v", item, err)
	}
}

//spec:covers REQ-SOURCING-026, REQ-WSFEDERATION-004: 指定した Connector またはテナントと異なる対応の代替サインイン名を拒否する。
func TestIdentifierDelegationRejectsAnotherConnectorAndTenant(t *testing.T) {
	ctx, d, c, jwk := delegationFixture(t)
	if _, err := d.RegisterEncryption(ctx, c, jwk); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Configure(ctx, c.ID, true); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ctx         context.Context
		connectorID string
	}{
		{ctx, "another-connector"},
		{tenantports.WithTenantID(ctx, rows.ID("another-tenant")), c.ID},
	} {
		got, err := d.VerifyIdentifier(tc.ctx, tc.connectorID, rows.ID("directory-user"), "upn", "user@corp.local", "password")
		if err != nil || !got.Delegated || got.Result != directorydomain.PasswordInvalid {
			t.Fatalf("foreign authority: %+v %v", got, err)
		}
	}
}

// deadlineChallengeStore は、照会の途中で待機の期限が切れた保存先を再現する。
type deadlineChallengeStore struct {
	directoryinternalports.PasswordChallengeStore
}

func (deadlineChallengeStore) Claim(ctx context.Context, _, _ string, _ int64, _ time.Time) (*directorydomain.PasswordChallenge, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

//spec:covers REQ-SOURCING-034: 待機の期限が保存先の照会中に切れても、ポーリングは失敗にせず、依頼なしで返す。
func TestPollDeadlineDuringAQueryReturnsNoChallenge(t *testing.T) {
	ctx, d, c, jwk := delegationFixture(t)
	if _, err := d.RegisterEncryption(ctx, c, jwk); err != nil {
		t.Fatal(err)
	}
	c, err := d.Service.Get(ctx, c.TenantID, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	d.Challenges = deadlineChallengeStore{PasswordChallengeStore: d.Challenges}
	waiting, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	item, err := d.Poll(waiting, c)
	if item != nil || err != nil {
		t.Fatalf("Poll = %+v, %v, want no challenge and no error", item, err)
	}
}
