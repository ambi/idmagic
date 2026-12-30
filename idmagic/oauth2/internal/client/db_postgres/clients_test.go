package db_postgres_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/oauth2"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	clientusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/client/usecases"
	tokenpg "github.com/ambi/idmagic/idmagic/oauth2/internal/token/db_postgres"
	tokendomain "github.com/ambi/idmagic/idmagic/oauth2/internal/token/domain"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ambi/idmagic/idmagic/oauth2/internal/client/db_postgres"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
)

//spec:covers REQ-OAUTH2-105: 管理者によるフラグメント付き URI の作成と更新を拒否し、既存の PostgreSQL の行を取得、部分更新、修正できる。
func TestAdminOAuth2ClientRedirectURIWrites(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	repo := &db_postgres.OAuth2ClientRepository{Pool: db}
	ctx := tenantports.WithTenant(t.Context(), tenant, "", "")
	var events []spec.DomainEvent
	deps := clientusecases.AdminOAuth2ClientDeps{
		ClientRepo: repo,
		Emit:       func(event spec.DomainEvent) { events = append(events, event) },
	}
	client := pgfixtures.SeedClient(t, repo, tenant.ID)
	legacyRedirectURIs := []string{"https://client.example/cb#old"}
	client.RedirectURIs = legacyRedirectURIs
	if err := testing_oauth2.PutClient(ctx, repo, client); err != nil {
		t.Fatal(err)
	}

	_, err := clientusecases.CreateAdminOAuth2Client(ctx, deps, clientports.CreateAdminOAuth2ClientInput{
		Registration: clientports.RegisterClientInput{RedirectURIs: legacyRedirectURIs},
	})
	if metadata, ok := errors.AsType[*clientusecases.OAuthError](err); !ok || metadata.Code != "invalid_client_metadata" {
		t.Errorf("create with a fragment: err=%v, want invalid_client_metadata", err)
	}
	for _, redirectURIs := range [][]string{legacyRedirectURIs, {"https://client.example/other#"}} {
		_, err = clientusecases.UpdateAdminOAuth2Client(ctx, deps, clientports.UpdateAdminOAuth2ClientInput{
			ClientID: client.ClientID, ClientName: new("Rejected"), RedirectURIs: &redirectURIs,
		})
		if metadata, ok := errors.AsType[*clientusecases.OAuthError](err); !ok || metadata.Code != "invalid_client_metadata" {
			t.Errorf("update with %v: err=%v, want invalid_client_metadata", redirectURIs, err)
		}
	}
	clients, err := repo.FindAll(ctx, tenant.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(clients) != 1 || !slices.Equal(clients[0].RedirectURIs, legacyRedirectURIs) ||
		!reflect.DeepEqual(clients[0].ClientName, client.ClientName) || len(events) != 0 {
		t.Fatalf("rejected writes changed clients or events: clients=%v events=%v", clients, events)
	}

	updated, err := clientusecases.UpdateAdminOAuth2Client(ctx, deps, clientports.UpdateAdminOAuth2ClientInput{
		ClientID: client.ClientID, ClientName: new("Renamed"),
	})
	if err != nil || updated == nil || updated.ClientName == nil || *updated.ClientName != "Renamed" ||
		!slices.Equal(updated.RedirectURIs, legacyRedirectURIs) {
		t.Fatalf("partial update: client=%v err=%v", updated, err)
	}
	repairedURIs := []string{"https://client.example/cb?value=%23"}
	updated, err = clientusecases.UpdateAdminOAuth2Client(ctx, deps, clientports.UpdateAdminOAuth2ClientInput{
		ClientID: client.ClientID, RedirectURIs: &repairedURIs,
	})
	if err != nil || updated == nil || !slices.Equal(updated.RedirectURIs, repairedURIs) {
		t.Fatalf("repair: client=%v err=%v", updated, err)
	}
}

//spec:covers REQ-OAUTH2-035: PKCE の明示設定を更新しても、取得と全一覧の読み出しで保持する。
func TestOAuth2ClientRepositoryPreservesPKCEPolicy(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	repo := &db_postgres.OAuth2ClientRepository{Pool: db}
	client := pgfixtures.SeedClient(t, repo, tenant.ID)
	for _, required := range []bool{true, false} {
		client.RequirePKCE = required
		if err := testing_oauth2.PutClient(t.Context(), repo, client); err != nil {
			t.Fatal(err)
		}
		stored, err := repo.FindByID(t.Context(), tenant.ID, client.ClientID)
		if err != nil || stored == nil || stored.RequirePKCE != required {
			t.Fatalf("stored=%+v err=%v, want require_pkce=%v", stored, err, required)
		}
		clients, err := repo.FindAll(t.Context(), tenant.ID)
		if err != nil || len(clients) != 1 || clients[0].RequirePKCE != required {
			t.Fatalf("listed=%+v err=%v, want require_pkce=%v", clients, err, required)
		}
		page, err := repo.ListPage(t.Context(), tenant.ID, "", 10)
		if err != nil || len(page) != 1 || page[0].RequirePKCE != required {
			t.Fatalf("page=%+v err=%v, want require_pkce=%v", page, err, required)
		}
	}
}

//spec:covers REQ-OAUTH2-080: 実 DB に参照トークンがあっても、組み込みクライアントの削除は SQL の実行前に業務上の拒否となる。
func TestFirstPartyDeletionWithRefreshToken(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	repo := &db_postgres.OAuth2ClientRepository{Pool: db}
	client := pgfixtures.SeedClient(t, repo, tenant.ID)
	user := pgfixtures.SeedUser(t, idmanagement.NewPostgresModule(db).UserRepo, tenant.ID)
	store := &tokenpg.RefreshTokenStore{Pool: db}
	now := pgfixtures.TestClock()
	token := &tokendomain.RefreshTokenRecord{
		ID: pgfixtures.NewUUID(t), FamilyID: pgfixtures.NewUUID(t), Hash: pgfixtures.UniqueID("refresh"),
		TenantID: tenant.ID, ClientID: client.ClientID, UserID: user.ID,
		Scopes: []string{"openid"}, IssuedAt: now, ExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: now.Add(24 * time.Hour),
	}
	if err := store.Create(t.Context(), token); err != nil {
		t.Fatal(err)
	}
	// 元の制約違反を再現し、トークン参照による拒否と組み込み保護の拒否を区別する。
	err := repo.Delete(t.Context(), tenant.ID, client.ClientID)
	pgerr, ok := errors.AsType[*pgconn.PgError](err)
	if !ok || pgerr.Code != "23001" || pgerr.ConstraintName != "refresh_tokens_client_fkey" {
		t.Fatalf("delete error=%v", err)
	}
	client.FirstParty = true
	if err := testing_oauth2.PutClient(t.Context(), repo, client); err != nil {
		t.Fatal(err)
	}
	before, err := repo.FindByID(t.Context(), tenant.ID, client.ClientID)
	if err != nil {
		t.Fatal(err)
	}
	deletion := oauth2.NewPostgresModule(db).WithPostgresClientDeletion(db, oauth2.PostgresClientDeletionParticipants{
		DeleteBindingsInTx: idmanagement.DeleteClientBindingsInTx, QuotaInTx: tenancy.QuotaRepositoryInTx,
	}).StandaloneClientDeletion()
	ctx := tenantports.WithTenantID(t.Context(), tenant.ID)
	if err := clientusecases.DeleteAdminOAuth2Client(ctx, clientusecases.AdminOAuth2ClientDeps{ClientRepo: repo, ClientDeletion: deletion}, "admin", client.ClientID, now); !errors.Is(err, clientports.ErrFirstPartyClientProtected) {
		t.Fatalf("delete first-party client: %v", err)
	}
	stored, err := repo.FindByID(ctx, tenant.ID, client.ClientID)
	if err != nil || !reflect.DeepEqual(stored, before) {
		t.Fatalf("client=%+v err=%v", stored, err)
	}
	if storedToken, err := store.FindByHash(ctx, token.Hash); err != nil || storedToken == nil || storedToken.Revoked {
		t.Fatalf("token=%+v err=%v", storedToken, err)
	}
}

//spec:covers REQ-OAUTH2-016: ログアウトの戻り先を順序を保って保存し、省いた値は NULL ではなく空の一覧として書く。
func TestOAuth2ClientRepositoryStoresPostLogoutRedirectURIs(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	repo := &db_postgres.OAuth2ClientRepository{Pool: db}
	client := pgfixtures.SeedClient(t, repo, tenant.ID)

	stored, err := repo.FindByID(t.Context(), tenant.ID, client.ClientID)
	// 空の一覧はドメインで nil に揃える。保存したクライアントを読み直しても、
	// 書いたクライアントと reflect.DeepEqual で等しいことを、シードの収束判定が前提にする。
	if err != nil || stored == nil || stored.PostLogoutRedirectURIs != nil {
		t.Fatalf("stored=%+v err=%v, want a nil post_logout_redirect_uris", stored, err)
	}
	var raw *string
	//sql:raw 旧バージョンの行と区別するため、省いた値が NULL でなく配列で書かれたことを列で確かめる。
	if err := db.QueryRow(t.Context(), "SELECT post_logout_redirect_uris::text FROM oauth2_clients WHERE client_id = $1", client.ClientID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw == nil || *raw != "[]" {
		t.Fatalf("post_logout_redirect_uris column = %v, want []", raw)
	}

	want := []string{"https://client.example/logged-out", "https://client.example/bye"}
	client.PostLogoutRedirectURIs = want
	if err := testing_oauth2.PutClient(t.Context(), repo, client); err != nil {
		t.Fatal(err)
	}
	stored, err = repo.FindByID(t.Context(), tenant.ID, client.ClientID)
	if err != nil || stored == nil || !slices.Equal(stored.PostLogoutRedirectURIs, want) {
		t.Fatalf("stored=%+v err=%v, want post_logout_redirect_uris=%v", stored, err, want)
	}
}
