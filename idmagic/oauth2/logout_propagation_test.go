package oauth2_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/jobs"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/jackc/pgx/v5"
)

// participate は、sid のセッションでトークンを受け取った、backchannel_logout_uri を持つクライアントを作る。
func participate(t *testing.T, db sharedpg.DB, tenantID, sid, logoutURI string) {
	t.Helper()
	now := pgfixtures.TestClock()
	module := oauth2.NewPostgresModule(db)
	client := &oauthdomain.OAuth2Client{
		TenantID: tenantID, ClientID: pgfixtures.NewUUID(t), ClientType: spec.ClientPublic,
		RedirectURIs: []string{"https://rp.example/callback"}, GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode}, TokenEndpointAuthMethod: oauthdomain.AuthMethodNone,
		Scope: "openid", IDTokenSignedResponseAlg: signingdomain.SigAlgRS256, FapiProfile: oauthdomain.FapiNone,
		CreatedAt: now, UpdatedAt: now, BackChannelLogoutURI: &logoutURI,
	}
	if err := testing_oauth2.PutClient(t.Context(), module.ClientRepo, client); err != nil {
		t.Fatal(err)
	}
	if err := module.ClientSessionStore.Upsert(t.Context(), &oauthdomain.ClientSession{
		TenantID: tenantID, Sid: sid, ClientID: client.ClientID, FirstIssuedAt: now, LastIssuedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
}

// signIn は、テナントの新しいログインセッションを返す。
func signIn(t *testing.T, db sharedpg.DB, tenantID string) string {
	t.Helper()
	ctx := tenantports.WithTenantID(t.Context(), tenantID)
	user := pgfixtures.SeedUser(t, idmanagement.NewPostgresModule(db).UserRepo, tenantID)
	sid, now := pgfixtures.NewUUID(t), time.Now().UTC()
	if err := authentication.NewPostgresModule(db, nil, nil).SessionStore.Create(ctx, &sessiondomain.LoginSession{
		ID: sid, TenantID: tenantID, UserID: user.ID, AuthTime: now.Unix(), AMR: []string{"pwd"},
		ACR: "urn:idmagic:acr:pwd", ExpiresAt: now.Add(time.Hour), LastSeenAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	return sid
}

// recordLogout は、一つのトランザクションで sid のログアウトの通知を残して確定する。
func recordLogout(t *testing.T, db sharedpg.DB, tenantID, sid string) {
	t.Helper()
	ctx := tenantports.WithTenantID(t.Context(), tenantID)
	if _, err := sharedpg.InTransaction(ctx, db, func(tx pgx.Tx) (struct{}, error) {
		oauth2.RecordLogoutInTx(ctx, tx, oauth2.EndedSession{
			TenantID: tenantID, Sid: sid, Subject: "alice", Issuer: "https://idp.example/realms/a", At: pgfixtures.TestClock(),
		})
		return struct{}{}, nil
	}); err != nil {
		t.Fatalf("通知を残したトランザクションを確定できない: %v", err)
	}
}

func dispatcher(db sharedpg.DB) func(context.Context) (int, error) {
	dispatch := oauth2.NewPostgresModule(db).LogoutDispatcher(
		oauth2.DispatchJobs{EnqueuerInTx: jobs.NewEnqueuerInTx, QuotasInTx: tenancy.QuotaRepositoryInTx}, func(spec.DomainEvent) {})
	return func(ctx context.Context) (int, error) { return dispatch(ctx, 100, pgfixtures.TestClock()) }
}

// requireDeliveryJobs は、テナントの配送のジョブと active_jobs の使用量が、どちらも want 件であることを確かめる。
func requireDeliveryJobs(t *testing.T, db sharedpg.DB, tenantID string, want int) {
	t.Helper()
	found, err := jobs.NewPostgresModule(db).Repo.ListByTenantAndKinds(t.Context(), tenantID, []jobsdomain.JobKind{oauthdomain.KindBackChannelLogoutDelivery}, 0)
	if err != nil {
		t.Fatal(err)
	}
	usage, err := tenancy.NewQuotaRepository(db).GetUsage(t.Context(), tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != want || usage.ActiveJobs != want {
		t.Fatalf("ジョブ = %d 件、active_jobs = %d, want どちらも %d", len(found), usage.ActiveJobs, want)
	}
}

const refuseBrokenRP = `CREATE FUNCTION refuse_broken_rp() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.target_uri = 'https://broken.example/logout' THEN RAISE EXCEPTION 'broken'; END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER refuse_broken_rp BEFORE INSERT ON oauth2_logout_notifications
    FOR EACH ROW EXECUTE FUNCTION refuse_broken_rp()`

//spec:covers REQ-OAUTH2-025: 一つの RP への通知を保存できなくても、ほかの RP への通知と、同じトランザクションの失効が確定すること。
func TestRecordLogoutInTxKeepsTheOtherParticipantsWhenOneFails(t *testing.T) {
	db := rows.Isolated(t)
	//sql:raw 一つの RP の行だけを、保存先が拒否する状態を作る。
	if _, err := db.Exec(t.Context(), refuseBrokenRP); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		//sql:raw 共有のデータベースへ残さない。
		if _, err := db.Exec(context.Background(), "DROP FUNCTION refuse_broken_rp() CASCADE"); err != nil {
			t.Error(err)
		}
	})
	tenant := pgfixtures.SeedTenant(t, db)
	sid := signIn(t, db, tenant.ID)
	for _, host := range []string{"first", "broken", "last"} {
		participate(t, db, tenant.ID, sid, "https://"+host+".example/logout")
	}

	recordLogout(t, db, tenant.ID, sid)

	recorded, err := oauth2.NewPostgresModule(db).LogoutNotificationStore.ListUndispatched(t.Context(), nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	var targets []string
	for _, notification := range recorded {
		targets = append(targets, strings.TrimSuffix(strings.TrimPrefix(notification.TargetURI, "https://"), ".example/logout"))
	}
	slices.Sort(targets)
	if want := []string{"first", "last"}; !slices.Equal(targets, want) {
		t.Fatalf("通知を残した RP = %v, want %v", targets, want)
	}
}

//spec:covers REQ-OAUTH2-025: 投入を拒否されたテナントの通知は次の周期まで残り、ほかのテナントの通知の投入を妨げないこと。
func TestLogoutDispatcherContinuesPastATenantOverItsQuota(t *testing.T) {
	db := rows.Isolated(t)
	full, open := pgfixtures.SeedTenant(t, db), pgfixtures.SeedTenant(t, db)
	quotas := tenancy.NewQuotaRepository(db)
	limit := func(count int) {
		t.Helper()
		if err := quotas.SetQuota(t.Context(), full.ID, &tenancydomain.TenantQuota{ActiveJobs: &count}); err != nil {
			t.Fatal(err)
		}
	}
	limit(0)
	for _, tenantID := range []string{full.ID, open.ID} {
		sid := signIn(t, db, tenantID)
		participate(t, db, tenantID, sid, "https://rp-1.example/logout")
		participate(t, db, tenantID, sid, "https://rp-2.example/logout")
		recordLogout(t, db, tenantID, sid)
	}
	dispatch := dispatcher(db)

	dispatched, err := dispatch(t.Context())
	if _, refused := errors.AsType[*tenancydomain.QuotaExceededError](err); dispatched != 2 || !refused {
		t.Fatalf("dispatch = (%d, %v), want 2 件とクォータの拒否", dispatched, err)
	}
	requireDeliveryJobs(t, db, full.ID, 0)
	requireDeliveryJobs(t, db, open.ID, 2)

	limit(2)
	if dispatched, err := dispatch(t.Context()); err != nil || dispatched != 2 {
		t.Fatalf("上限を上げた後の dispatch = (%d, %v), want 2", dispatched, err)
	}
	requireDeliveryJobs(t, db, full.ID, 2)
	requireDeliveryJobs(t, db, open.ID, 2)
}

//spec:covers REQ-OAUTH2-025: 複数の worker が同時に投入しても、通知ごとに一つのジョブだけが残り、active_jobs も重ねて増えないこと。
func TestLogoutDispatchersRunningTogetherEnqueueEachNotificationOnce(t *testing.T) {
	const participants, workers = 8, 4
	db := rows.Isolated(t)
	tenant := pgfixtures.SeedTenant(t, db)
	sid := signIn(t, db, tenant.ID)
	for range participants {
		participate(t, db, tenant.ID, sid, "https://rp.example/logout")
	}
	recordLogout(t, db, tenant.ID, sid)

	var group sync.WaitGroup
	counts, failures := make([]int, workers), make([]error, workers)
	for i := range workers {
		group.Go(func() { counts[i], failures[i] = dispatcher(db)(t.Context()) })
	}
	group.Wait()

	total := 0
	for _, count := range counts {
		total += count
	}
	if err := errors.Join(failures...); err != nil || total != participants {
		t.Fatalf("投入の合計 = %d (%v), want %d", total, err, participants)
	}
	requireDeliveryJobs(t, db, tenant.ID, participants)
}
