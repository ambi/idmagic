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
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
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

// enqueueFunc は、投入の入力を受け取ってジョブを返す投入器である。
type enqueueFunc func(jobsports.EnqueueInput) (*jobsdomain.Job, error)

func (f enqueueFunc) Enqueue(_ context.Context, input jobsports.EnqueueInput, _ time.Time) (*jobsdomain.Job, error) {
	return f(input)
}

// startNotification は、通知を一件作り、その配送のジョブを投入する。
func startNotification(t *testing.T, store logoutports.LogoutNotificationStore) (string, *jobsdomain.Job) {
	t.Helper()
	ctx := tenantports.WithTenant(t.Context(), &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID}, "https://idp.example", "/realms/default")
	clients := pgstore.NewClientRepository(t)
	client := testClient(raceClient)
	client.BackChannelLogoutURI = new("https://rp.example/logout")
	clients.Seed(client)
	pgstore.SeedUsers(t, tenancydomain.DefaultTenantID, pgstore.ID("alice"))
	pgstore.SeedSessions(t, tenancydomain.DefaultTenantID, pgstore.ID("alice"), raceSid)
	sessions := &clientSessionStore{sessions: []logoutdomain.ClientSession{{TenantID: tenancydomain.DefaultTenantID, Sid: raceSid, ClientID: raceClient}}}
	recordNotifications(ctx, logoutusecases.RecordLogoutStores{ClientSessions: sessions, Clients: clients, Notifications: store}, raceSid)
	var job *jobsdomain.Job
	enqueuer := enqueueFunc(func(input jobsports.EnqueueInput) (*jobsdomain.Job, error) {
		job = &jobsdomain.Job{ID: raceJob, TenantID: input.TenantID, Kind: input.Kind, Params: input.Params, Attempts: 1, MaxAttempts: 3}
		return job, nil
	})
	dispatched, err := logoutusecases.DispatchLogoutNotifications(ctx, logoutusecases.DispatchLogoutDeps{
		Notifications: store,
		InTransaction: func(_ context.Context, run func(jobsports.Enqueuer, logoutusecases.JobLinker) error) error {
			return run(enqueuer, store)
		},
	}, 10, time.Unix(1_700_000_000, 0).UTC())
	if err != nil || dispatched != 1 {
		t.Fatalf("DispatchLogoutNotifications = (%d, %v), want 1", dispatched, err)
	}
	var params logoutports.BackChannelLogoutJobParams
	if err := json.Unmarshal(job.Params, &params); err != nil {
		t.Fatal(err)
	}
	want := logoutports.BackChannelLogoutJobParams{
		NotificationID: params.NotificationID, Subject: "alice", Issuer: "https://idp.example/realms/default", SigningAlgorithm: signingdomain.SigAlgPS256,
	}
	if job.Kind != logoutdomain.KindBackChannelLogoutDelivery || params != want {
		t.Fatalf("job = %s %+v, want %+v", job.Kind, params, want)
	}
	return params.NotificationID, job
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

// staleList は、ほかの worker が関連付ける前に読んだ一覧を返し続ける。
type staleList struct {
	logoutports.LogoutNotificationStore
	page []*logoutdomain.LogoutNotification
}

func (s staleList) ListUndispatched(_ context.Context, after *logoutdomain.LogoutNotification, _ int) ([]*logoutdomain.LogoutNotification, error) {
	if after != nil {
		return nil, nil
	}
	return s.page, nil
}

// 先に投入されたジョブがもう終わっていると、重複排除のキーは次の投入を止めない。
//
//spec:covers REQ-OAUTH2-025: 別の worker が先に関連付けた通知の投入は、自身のジョブごと巻き戻し、最初のジョブの記録を変えないこと。
func TestDispatchLogoutNotificationsRollsBackAJobForALinkedNotification(t *testing.T) {
	store := pgstore.NewLogoutNotificationStore(t)
	id, _ := startNotification(t, store)
	linked, err := store.FindByID(t.Context(), tenancydomain.DefaultTenantID, id)
	if err != nil {
		t.Fatal(err)
	}
	var transactions []error
	dispatched, err := logoutusecases.DispatchLogoutNotifications(t.Context(), logoutusecases.DispatchLogoutDeps{
		Notifications: staleList{LogoutNotificationStore: store, page: []*logoutdomain.LogoutNotification{linked}},
		InTransaction: func(_ context.Context, run func(jobsports.Enqueuer, logoutusecases.JobLinker) error) error {
			err := run(enqueueFunc(func(jobsports.EnqueueInput) (*jobsdomain.Job, error) {
				return &jobsdomain.Job{ID: "40000000-0000-4000-8000-000000000002"}, nil
			}), store)
			transactions = append(transactions, err)
			return err
		},
	}, 10, time.Unix(1_700_000_000, 0).UTC())
	if err != nil || dispatched != 0 {
		t.Fatalf("DispatchLogoutNotifications = (%d, %v), want (0, nil)", dispatched, err)
	}
	if len(transactions) != 1 || transactions[0] == nil {
		t.Fatalf("トランザクションの結果 = %v, want 一度の巻き戻し", transactions)
	}
	if got, err := store.FindByID(t.Context(), tenancydomain.DefaultTenantID, id); err != nil || got.JobID == nil || *got.JobID != raceJob {
		t.Fatalf("FindByID = (%+v, %v), want 最初のジョブ", got, err)
	}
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
			id, job := startNotification(t, store)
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
