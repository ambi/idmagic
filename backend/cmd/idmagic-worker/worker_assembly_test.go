package main

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	jobsdomain "github.com/ambi/idmagic/backend/jobs/domain"
	"github.com/ambi/idmagic/backend/provisioning"
	"github.com/ambi/idmagic/backend/shared/spec"
	ssdomain "github.com/ambi/idmagic/backend/sharedsignals/domain"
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

// TestWorkerRunsTheLifecycleWorkflowOfANewUser は、公開 API で作ったワークフローの実行を、
// worker の投入のループと実行のハンドラーが進め、新しい User をグループへ加えることを確かめる。
func TestWorkerRunsTheLifecycleWorkflowOfANewUser(t *testing.T) {
	s := newWorkerStack(t, provisioning.NewTargetClient)
	group := s.adminRequest(t, http.MethodPost, "/groups", map[string]any{"name": "Joiners"}, http.StatusCreated)
	groupID := group["id"].(string)
	workflow := s.adminRequest(t, http.MethodPost, "/lifecycle-workflows", map[string]any{
		"name": "Joiner", "trigger": map[string]any{"kind": "user_created"},
		"actions": []map[string]any{{"kind": "add_group_member", "group_id": groupID}},
	}, http.StatusCreated)
	workflowPath := "/lifecycle-workflows/" + workflow["id"].(string)
	enabled := s.adminRequest(t, http.MethodPost, workflowPath+"/enable", map[string]any{"expected_revision": 1}, http.StatusOK)
	// パッケージのテストは同じ DB を使うので、後のテストで作る User に、このワークフローを効かせない。
	t.Cleanup(func() {
		s.adminRequest(t, http.MethodPost, workflowPath+"/disable", map[string]any{"expected_revision": enabled["current_revision"]}, http.StatusOK)
	})
	s.startWorker(t, provisioning.NewTargetClient, newTestClock())
	user := s.adminRequest(t, http.MethodPost, "/users", map[string]any{"preferred_username": "joiner", "password": "joiner-password-1234"}, http.StatusCreated)
	userID := user["id"].(string)
	var groups map[string]any
	eventually(t, 10*time.Second, func() bool {
		groups = s.adminRequest(t, http.MethodGet, "/users/"+userID+"/groups", nil, http.StatusOK)
		return containsID(groups, groupID)
	}, func() string { return fmt.Sprintf("user groups=%v, want %s", groups, groupID) })
}

// TestWorkerReconcilesAnAssignmentMadeWithoutAnEvent は、イベントを伴わずに保存された割り当てを、
// worker の照合のループがプロビジョニングタスクにし、投入のループが Jobs へ渡して下流へ送ることを確かめる。
func TestWorkerReconcilesAnAssignmentMadeWithoutAnEvent(t *testing.T) {
	downstream, sends, newClient := newDownstreamSCIM(t)
	s := newWorkerStack(t, newClient)
	appID, _ := setUpProvisioning(t, s, downstream.URL)
	user := s.adminRequest(t, http.MethodPost, "/users", map[string]any{"preferred_username": "drifted", "password": "drifted-password-1234"}, http.StatusCreated)
	now := time.Now().UTC()
	if err := s.deps.Application.AssignmentRepo.Save(s.tenantCtx, &appdomain.ApplicationAssignment{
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
	if err := s.deps.SharedSignals.StreamRepo.Save(s.tenantCtx, &ssdomain.SsfStream{
		ID: streamID, TenantID: s.tenantID, Direction: ssdomain.SsfStreamDirectionTransmit,
		AuditEventTypes: []string{"UserCreated"}, Status: ssdomain.SsfStreamStatusEnabled, CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	// パッケージのテストは同じ DB を使うので、後のテストの監査の記録を、このストリームへ配送させない。
	t.Cleanup(func() {
		if err := s.deps.SharedSignals.StreamRepo.Delete(s.tenantCtx, s.tenantID, streamID); err != nil {
			t.Error(err)
		}
	})
	if err := s.deps.SharedSignals.TransmitterConfigRepo.Save(s.tenantCtx, s.tenantID, &ssdomain.SsfTransmitterConfig{
		StreamID: streamID, DeliveryEndpoint: "https://127.0.0.1:9/events", Audience: "https://receiver.example",
		MaxDeliveryAttempts: ssdomain.DefaultMaxDeliveryAttempts,
	}); err != nil {
		t.Fatal(err)
	}
	s.adminRequest(t, http.MethodPost, "/users", map[string]any{"preferred_username": "streamed", "password": "streamed-password-1234"}, http.StatusCreated)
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

func containsID(list map[string]any, id string) bool {
	for _, values := range list {
		entries, ok := values.([]any)
		if !ok {
			continue
		}
		if slices.ContainsFunc(entries, func(entry any) bool {
			m, ok := entry.(map[string]any)
			return ok && m["id"] == id
		}) {
			return true
		}
	}
	return false
}

//spec:covers REQ-IDGOVERNANCE-021, REQ-IDGOVERNANCE-022, REQ-IDGOVERNANCE-023: 公開 API で準備した見直しを、本番の worker の組み立てが開始し、確認担当者の公開 API での判断を期限後に適用して、グループの所属を外す。
func TestAccessReviewRunsFromPublicSetupThroughTheWorker(t *testing.T) {
	s := newWorkerStack(t, provisioning.NewTargetClient)
	group := s.adminRequest(t, http.MethodPost, "/groups", map[string]any{"name": "Reviewed group"}, http.StatusCreated)
	groupID := group["id"].(string)
	member := s.adminRequest(t, http.MethodPost, "/users", map[string]any{"preferred_username": "reviewed-member", "password": "reviewed-member-1234"}, http.StatusCreated)
	memberID := member["id"].(string)
	reviewer := s.adminRequest(t, http.MethodPost, "/users", map[string]any{"preferred_username": "group-reviewer", "password": "group-reviewer-1234"}, http.StatusCreated)
	reviewerID := reviewer["id"].(string)
	s.adminRequest(t, http.MethodPost, "/groups/"+groupID+"/members/"+memberID, nil, http.StatusNoContent)
	if groups := s.adminRequest(t, http.MethodGet, "/users/"+memberID+"/groups", nil, http.StatusOK); !containsID(groups, groupID) {
		t.Fatalf("member groups=%v, want the membership under review", groups)
	}
	clock := newTestClock()
	plan := s.adminRequest(t, http.MethodPost, "/access-review-plans", map[string]any{
		"name": "Group access", "target_kind": "group_membership", "resource_ids": []string{groupID},
		"reviewer_id": reviewerID, "fallback_reviewer_id": reviewerID, "default_decision": "retain",
		"starts_at": clock.Now().Format(time.RFC3339Nano), "duration_days": 1, "recurrence_days": 0, "enabled": true,
	}, http.StatusCreated)
	reviewsPath := "/access-review-plans/" + plan["id"].(string) + "/reviews"
	s.startWorker(t, provisioning.NewTargetClient, clock)

	var reviews map[string]any
	eventually(t, 5*time.Second, func() bool {
		reviews = s.adminRequest(t, http.MethodGet, reviewsPath, nil, http.StatusOK)
		list, _ := reviews["reviews"].([]any)
		return len(list) == 1
	}, func() string { return fmt.Sprintf("worker did not start the review: %v", reviews) })
	reviewerSession := s.session(t, reviewerID)
	mine := s.request(t, reviewerSession, http.MethodGet, "/account/v1/access-reviews", nil, http.StatusOK)
	review := mine["reviews"].([]any)[0].(map[string]any)
	item := review["items"].([]any)[0].(map[string]any)
	if review["status"] != "open" || item["subject_id"] != memberID || item["resource_id"] != groupID {
		t.Fatalf("reviewer's review=%v, want the open review of the member", review)
	}
	s.request(t, reviewerSession, http.MethodPost, "/account/v1/access-reviews/"+review["id"].(string)+"/items/"+item["id"].(string), map[string]any{"decision": "revoke"}, http.StatusOK)

	clock.Advance(48 * time.Hour)
	var result map[string]any
	eventually(t, 5*time.Second, func() bool {
		reviews = s.adminRequest(t, http.MethodGet, reviewsPath, nil, http.StatusOK)
		result = reviews["reviews"].([]any)[0].(map[string]any)
		return result["status"] == "completed"
	}, func() string { return fmt.Sprintf("worker did not apply the review after its deadline: %v", result) })
	applied := result["items"].([]any)[0].(map[string]any)
	if applied["decision"] != "revoke" || applied["decided_by"] != reviewerID || applied["outcome"] != "revoked" || applied["error_code"] != "" {
		t.Fatalf("applied item=%v, want the reviewer's revoke applied", applied)
	}
	groups := s.adminRequest(t, http.MethodGet, "/users/"+memberID+"/groups", nil, http.StatusOK)
	if containsID(groups, groupID) {
		t.Fatalf("member groups=%v, want the reviewed membership removed", groups)
	}
}
