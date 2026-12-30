package main

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	"github.com/ambi/idmagic/idmagic/provisioning"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
)

// TestWorkerRegistersAHandlerForEveryJobKind は、アプリケーションが投入できるすべての種類のジョブに、
// 本番の worker の組み立てがハンドラーを登録していることを確かめる。登録のない種類のジョブは、取り出されても失敗するだけになる。
func TestWorkerRegistersAHandlerForEveryJobKind(t *testing.T) {
	s := newWorkerStack(t, provisioning.NewTargetClient)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	handlers := startWorker(ctx, s.deps, s.logger, provisioning.NewTargetClient, productionSchedule(defaultWorkerConfig(t)))
	kinds := jobsdomain.RegisteredKinds()
	if len(kinds) == 0 {
		t.Fatal("no job kind is registered")
	}
	var missing []jobsdomain.JobKind
	for _, kind := range kinds {
		if _, err := handlers.Lookup(kind); err != nil {
			missing = append(missing, kind)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("job kinds without a handler: %v", missing)
	}
}

// TestWorkerReconcilesAnAssignmentMadeWithoutAnEvent は、イベントを伴わずに保存された割り当てを、
// worker の照合のループがプロビジョニングタスクにし、投入のループが Jobs へ渡して下流へ送ることを確かめる。
func TestWorkerReconcilesAnAssignmentMadeWithoutAnEvent(t *testing.T) {
	downstream, sends, newClient := newDownstreamSCIM(t)
	s := newWorkerStack(t, newClient)
	appID, _ := setUpProvisioning(t, s, downstream.URL)
	user := s.adminRequest(t, http.MethodPost, "/users", map[string]any{"preferred_username": "drifted", "password": "river-basalt-stone-1234"}, http.StatusCreated)
	now := time.Now().UTC()
	if err := s.deps.Application.AssignmentRepo.Replace(s.tenantCtx, &appdomain.ApplicationAssignment{
		TenantID: s.tenantID, ApplicationID: appID, SubjectType: appdomain.AssignmentSubjectUser, SubjectID: user["id"].(string),
		Visibility: appdomain.AssignmentVisible, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	s.startWorker(t, newClient, newTestClock())
	select {
	case got := <-sends:
		if got.method != http.MethodPost || got.path != "/Users" || got.body["userName"] != "drifted" {
			t.Fatalf("downstream=%+v, want the drifted user created", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("worker did not reconcile the assignment saved without an event")
	}
}

// TestWorkerSweepsExpiredEphemeralRows は、worker の掃除のループが、時計の進んだ後に期限切れの揮発性の行を消すことを確かめる。
func TestWorkerSweepsExpiredEphemeralRows(t *testing.T) {
	s := newWorkerStack(t, provisioning.NewTargetClient)
	clock := newTestClock()
	jti := "worker-sweep-" + s.admin
	if recorded, err := s.deps.OAuth2.DpopReplayStore.RecordIfNew(s.tenantCtx, jti, 60, clock.Now()); err != nil || !recorded {
		t.Fatalf("recorded=%v error=%v", recorded, err)
	}
	s.startWorker(t, provisioning.NewTargetClient, clock)
	rows := func() int {
		var n int
		if err := s.db.QueryRow(context.Background(), "SELECT count(*) FROM oauth2_replay_jtis WHERE jti = $1", jti).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// 期限の前の周期では消さない。
	time.Sleep(100 * time.Millisecond)
	if n := rows(); n != 1 {
		t.Fatalf("rows before expiry=%d, want 1", n)
	}
	clock.Advance(2 * time.Minute)
	eventually(t, 5*time.Second, func() bool { return rows() == 0 }, func() string { return "expired replay row was not swept" })
}

// TestWorkerAttemptsTheDeliveryOfAStreamedAuditEvent は、監査を購読する送信ストリームへの配送を、
// worker の配送のループが試みることを確かめる。配送先は到達できない宛先なので、試行の回数で観測する。
func TestWorkerAttemptsTheDeliveryOfAStreamedAuditEvent(t *testing.T) {
	s := newWorkerStack(t, provisioning.NewTargetClient)
	streamID, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.deps.SharedSignals.StreamRepo.Create(s.tenantCtx, &ssdomain.SsfStream{
		ID: streamID, TenantID: s.tenantID, Direction: ssdomain.SsfStreamDirectionTransmit,
		AuditEventTypes: []string{"UserCreated"}, Status: ssdomain.SsfStreamStatusEnabled, CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	// パッケージのテストは同じ DB を使うので、後のテストの監査の記録を、このストリームへ配送させない。
	t.Cleanup(func() {
		if _, err := s.deps.SharedSignals.StreamRepo.Delete(s.tenantCtx, s.tenantID, streamID); err != nil {
			t.Error(err)
		}
	})
	if err := s.deps.SharedSignals.TransmitterConfigRepo.Create(s.tenantCtx, s.tenantID, &ssdomain.SsfTransmitterConfig{
		StreamID: streamID, DeliveryEndpoint: "https://127.0.0.1:9/events", Audience: "https://receiver.example",
		MaxDeliveryAttempts: ssdomain.DefaultMaxDeliveryAttempts,
	}); err != nil {
		t.Fatal(err)
	}
	s.adminRequest(t, http.MethodPost, "/users", map[string]any{"preferred_username": "streamed", "password": "river-basalt-stone-1234"}, http.StatusCreated)
	deliveries := func() []*ssdomain.SecurityEventDelivery {
		got, err := s.deps.SharedSignals.DeliveryRepo.ListByStream(s.tenantCtx, s.tenantID, streamID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := deliveries(); len(got) != 1 || got[0].AttemptCount != 0 {
		t.Fatalf("deliveries before the worker=%v, want one pending delivery", got)
	}
	s.startWorker(t, provisioning.NewTargetClient, newTestClock())
	eventually(t, 5*time.Second, func() bool {
		got := deliveries()
		return len(got) == 1 && got[0].AttemptCount > 0
	}, func() string { return fmt.Sprintf("delivery was not attempted: %+v", deliveries()[0]) })
}
