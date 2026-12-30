package usecases_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	logoutdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/logout/domain"
	logoutusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/logout/usecases"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	logoutports "github.com/ambi/idmagic/idmagic/oauth2/logout/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const (
	raceSid    = "10000000-0000-4000-8000-000000000001"
	raceClient = "00000000-0000-4000-8000-000000000001"
	raceJob    = "40000000-0000-4000-8000-000000000001"
)

// deliverFunc は、配送の途中に別の操作を割り込ませる RP である。
type deliverFunc func() error

func (f deliverFunc) Deliver(context.Context, string, string) error { return f() }

// startNotification は、通知を一件作る。enqueued は、ジョブを投入した直後に呼ばれる。
func startNotification(t *testing.T, store logoutports.LogoutNotificationStore, enqueued func(*jobsdomain.Job)) (string, *jobsdomain.Job) {
	t.Helper()
	ctx := tenantports.WithTenant(t.Context(), &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID}, "https://idp.example", "/realms/default")
	clients := pgstore.NewClientRepository(t)
	client := testClient(raceClient)
	client.BackChannelLogoutURI = new("https://rp.example/logout")
	clients.Seed(client)
	pgstore.SeedUsers(t, tenancydomain.DefaultTenantID, pgstore.ID("alice"))
	pgstore.SeedSessions(t, tenancydomain.DefaultTenantID, pgstore.ID("alice"), raceSid)
	sessions := &clientSessionStore{sessions: []logoutdomain.ClientSession{{TenantID: tenancydomain.DefaultTenantID, Sid: raceSid, ClientID: raceClient}}}
	var job *jobsdomain.Job
	created, err := logoutusecases.StartBackChannelLogout(ctx, logoutusecases.StartBackChannelLogoutDeps{
		ClientSessions: sessions, Clients: clients, Notifications: store,
		Enqueue: func(_ context.Context, input jobsports.EnqueueInput, _ time.Time) (*jobsdomain.Job, error) {
			job = &jobsdomain.Job{ID: raceJob, TenantID: input.TenantID, Params: input.Params, Attempts: 1, MaxAttempts: 3}
			if enqueued != nil {
				enqueued(job)
			}
			return job, nil
		},
	}, raceSid, "alice", "https://idp.example/realms/default", time.Unix(1_700_000_000, 0).UTC())
	if err != nil || len(created) != 1 {
		t.Fatalf("created=%+v err=%v", created, err)
	}
	return created[0].ID, job
}

func deliver(store logoutports.LogoutNotificationStore, job *jobsdomain.Job, client logoutports.BackChannelLogoutClient) (json.RawMessage, error) {
	return logoutusecases.BackChannelLogoutHandler(logoutusecases.BackChannelLogoutHandlerDeps{
		Notifications: store, Signer: &logoutTokenSigner{}, Client: client,
	})(context.Background(), job)
}

func requireDelivered(t *testing.T, store logoutports.LogoutNotificationStore, id string, attempts int64) {
	t.Helper()
	got, err := store.FindByID(context.Background(), tenancydomain.DefaultTenantID, id)
	if err != nil || got == nil {
		t.Fatalf("FindByID = (%+v, %v)", got, err)
	}
	if got.State != logoutdomain.LogoutNotificationDelivered || got.DeliveredAt == nil || got.LastError != nil || got.Attempts != attempts {
		t.Fatalf("配送済みの結果が残っていない: %+v", got)
	}
	if got.JobID == nil || *got.JobID != raceJob {
		t.Fatalf("job_id = %v、%s のはず", got.JobID, raceJob)
	}
}

// ジョブは投入した時点で実行されうるので、通知へのジョブの記録より先に配送が終わることがある。
//
//spec:covers REQ-OAUTH2-025: 投入したジョブが直ちに配送を終えても、通知は Delivered のまま残り、ジョブの識別子も記録されること。
func TestLogoutNotificationKeepsADeliveryMadeBeforeItsJobIsRecorded(t *testing.T) {
	store := pgstore.NewLogoutNotificationStore(t)
	id, _ := startNotification(t, store, func(job *jobsdomain.Job) {
		if _, err := deliver(store, job, deliverFunc(func() error { return nil })); err != nil {
			t.Fatalf("deliver: %v", err)
		}
	})
	requireDelivered(t, store, id, 1)
}

// リースが切れたジョブは別のワーカーでも実行されるので、同じ通知の配送が重なりうる。
//
//spec:covers REQ-OAUTH2-025: 重なった配送の一方が成功した後に、他方の一時的な失敗、最後の失敗、成功が届いても、先に確定した Delivered の記録が残ること。
func TestLogoutNotificationKeepsADeliveryMadeByAnotherWorker(t *testing.T) {
	for name, tc := range map[string]struct {
		attempts int
		err      error
	}{
		"一時的な失敗": {2, errors.New("timeout")},
		"最後の失敗":  {3, errors.New("timeout")},
		"成功":     {2, nil},
	} {
		t.Run(name, func(t *testing.T) {
			store := pgstore.NewLogoutNotificationStore(t)
			id, job := startNotification(t, store, nil)
			late := *job
			late.Attempts = tc.attempts
			_, err := deliver(store, &late, deliverFunc(func() error {
				if _, err := deliver(store, job, deliverFunc(func() error { return nil })); err != nil {
					t.Fatalf("concurrent deliver: %v", err)
				}
				return tc.err
			}))
			// 相手が配送を終えているので、この試行の失敗でジョブを再試行させない。
			if err != nil {
				t.Fatalf("deliver: %v", err)
			}
			requireDelivered(t, store, id, 1)
		})
	}
}
