package testing_contract

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	igdomain "github.com/ambi/idmagic/backend/idgovernance/internal/domain"
	igports "github.com/ambi/idmagic/backend/idgovernance/internal/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/shared/testing_roundtrip"
)

type AccessReviewFixture struct {
	Plans   igports.AccessReviewPlanRepository
	Reviews igports.AccessReviewRepository
	TenantA string
	TenantB string
}

// RunAccessReviews は両保存先で、開始と同時回答の確定、拒否後の無変更、通知結果の保存を同じ入力で検証する。
func RunAccessReviews(t *testing.T, f AccessReviewFixture) {
	t.Helper()
	t.Run("計画と回の往復", func(t *testing.T) { accessReviewRoundTrip(t, f) })
	t.Run("開始の対象と進行中の回", func(t *testing.T) { accessReviewScheduling(t, f) })
	ctx := context.Background()
	now := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	planID, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	reviewID, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	input := igdomain.AccessReviewPlanInput{Name: "Access check", Enabled: true, TargetKind: "agent", ResourceIDs: []string{"agent"}, FallbackReviewerID: "reviewer", DefaultDecision: "revoke", StartsAt: now, DurationDays: 1}
	plan := &igdomain.AccessReviewPlan{ID: planID, TenantID: f.TenantA, Revision: 1, NextStartAt: &now, AccessReviewPlanInput: input}
	if err := f.Plans.CreatePlan(ctx, plan); err != nil {
		t.Fatal(err)
	}
	review := &igdomain.AccessReview{ID: reviewID, TenantID: f.TenantA, PlanID: planID, Name: plan.Name, TargetKind: "agent", DefaultDecision: "revoke", StartedAt: now, DueAt: now.Add(time.Hour), Status: "open", Items: []igdomain.AccessReviewItem{{ID: "one", ReviewerID: "reviewer"}, {ID: "two", ReviewerID: "reviewer"}}, Notified: map[string]bool{"start:reviewer": true}}
	var captures atomic.Int32
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			ok, err := f.Plans.CaptureReview(ctx, plan, review, nil)
			if err != nil {
				t.Error(err)
			}
			if ok {
				captures.Add(1)
			}
		})
	}
	wg.Wait()
	if captures.Load() != 1 {
		t.Fatalf("captured %d reviews", captures.Load())
	}
	for _, id := range []string{"one", "two"} {
		wg.Go(func() {
			_, err := f.Reviews.UpdateReview(ctx, f.TenantA, reviewID, func(r *igdomain.AccessReview) error { _, err := r.Decide(id, "reviewer", "retain", now); return err })
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	stored, err := f.Reviews.ListByPlan(ctx, f.TenantA, planID)
	if err != nil || len(stored) != 1 {
		t.Fatalf("reviews=%+v err=%v", stored, err)
	}
	for _, item := range stored[0].Items {
		if item.Decision != "retain" {
			t.Fatalf("lost concurrent answer: %+v", item)
		}
	}
	if !stored[0].Notified["start:reviewer"] {
		t.Fatal("notification checkpoint was lost")
	}
	sentinel := errors.New("rollback")
	_, err = f.Reviews.UpdateReview(ctx, f.TenantA, reviewID, func(r *igdomain.AccessReview) error { r.Status = "completed"; return sentinel })
	if !errors.Is(err, sentinel) {
		t.Fatalf("rollback err=%v", err)
	}
	stored, err = f.Reviews.ListByPlan(ctx, f.TenantA, planID)
	if err != nil || stored[0].Status != "open" {
		t.Fatalf("rollback failed: %+v %v", stored, err)
	}
	if foreign, err := f.Plans.FindPlan(ctx, f.TenantB, planID); err != nil || foreign != nil {
		t.Fatalf("foreign plan=%+v err=%v", foreign, err)
	}
	if foreign, err := f.Reviews.ListForReviewer(ctx, f.TenantB, "reviewer"); err != nil || len(foreign) != 0 {
		t.Fatalf("foreign reviews=%+v err=%v", foreign, err)
	}
	if _, err := f.Reviews.UpdateReview(ctx, f.TenantB, reviewID, func(*igdomain.AccessReview) error { t.Error("foreign callback reached"); return nil }); !errors.Is(err, igdomain.ErrAccessReviewInvalid) {
		t.Fatalf("foreign update err=%v", err)
	}
}

// accessReviewRoundTrip は、計画と回のすべての項目を、計画の取得と一覧、回の計画別と担当者別の一覧から読み戻すことを
// 確かめる。開始のジョブは読み出した計画で回を作り、回答と適用は読み出した項目と通知の記録で進む。
//
//spec:covers REQ-IDGOVERNANCE-021, REQ-IDGOVERNANCE-022, REQ-IDGOVERNANCE-025: 計画の対象、担当者、既定の判断、期間、繰り返し、次回の時刻、最後のエラーと、回の状態、期限、項目の判断と結果、通知とその失敗、作業の占有を読み戻すこと。
func accessReviewRoundTrip(t *testing.T, f AccessReviewFixture) {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	planID, reviewID := newUUID(t), newUUID(t)
	next := now.Add(24 * time.Hour)
	plan := &igdomain.AccessReviewPlan{
		ID: planID, TenantID: f.TenantA, Revision: 3, NextStartAt: &next, LastError: "reviewer_missing",
		Name: "Quarterly", TargetKind: "group_membership", ResourceIDs: []string{"group-1", "group-2"}, ReviewerID: "owner",
		FallbackReviewerID: "fallback", DefaultDecision: "revoke", StartsAt: now, DurationDays: 7, RecurrenceDays: 90, Enabled: true,
	}
	testing_roundtrip.RequireFullyPopulated(t, *plan)
	if err := f.Plans.CreatePlan(ctx, plan); err != nil {
		t.Fatalf("CreatePlan: %v", err)
	}
	found, err := f.Plans.FindPlan(ctx, f.TenantA, planID)
	if err != nil || found == nil {
		t.Fatalf("FindPlan = (%+v, %v)", found, err)
	}
	testing_roundtrip.AssertEqual(t, *plan, *found)
	plans, err := f.Plans.ListPlans(ctx, f.TenantA)
	if err != nil {
		t.Fatalf("ListPlans: %v", err)
	}
	index := slices.IndexFunc(plans, func(p *igdomain.AccessReviewPlan) bool { return p.ID == planID })
	if index < 0 {
		t.Fatalf("ListPlans に計画がない: %+v", plans)
	}
	testing_roundtrip.AssertEqual(t, *plan, *plans[index])

	decidedAt := now.Add(time.Hour)
	review := &igdomain.AccessReview{
		ID: reviewID, TenantID: f.TenantA, PlanID: planID, Name: plan.Name, TargetKind: plan.TargetKind, DefaultDecision: "revoke",
		Status: "open", StartedAt: now, DueAt: now.Add(7 * 24 * time.Hour), NotificationFailed: true,
		Items: []igdomain.AccessReviewItem{{
			ID: "item-1", ResourceID: "group-1", ResourceName: "Group 1", SubjectType: "user", SubjectID: "user-1", SubjectName: "Alice",
			ReviewerID: "owner", Decision: "retain", DecidedBy: "owner", DecidedAt: &decidedAt, Defaulted: true, Outcome: "applied", ErrorCode: "none",
		}},
		Notified:            map[string]bool{"start:owner": true},
		FailedNotifications: map[string]bool{"reminder:owner": true},
		WorkLeases:          map[string]igdomain.AccessReviewWorkLease{"apply:item-1": {Token: "lease", Until: now.Add(time.Minute)}},
	}
	testing_roundtrip.RequireFullyPopulated(t, *review)
	if ok, err := f.Plans.CaptureReview(ctx, plan, review, nil); err != nil || !ok {
		t.Fatalf("CaptureReview = (%v, %v)", ok, err)
	}
	byPlan, err := f.Reviews.ListByPlan(ctx, f.TenantA, planID)
	if err != nil || len(byPlan) != 1 {
		t.Fatalf("ListByPlan = (%+v, %v)", byPlan, err)
	}
	testing_roundtrip.AssertEqual(t, *review, *byPlan[0])
	byReviewer, err := f.Reviews.ListForReviewer(ctx, f.TenantA, "owner")
	if err != nil {
		t.Fatalf("ListForReviewer: %v", err)
	}
	index = slices.IndexFunc(byReviewer, func(r *igdomain.AccessReview) bool { return r.ID == reviewID })
	if index < 0 {
		t.Fatalf("ListForReviewer に回がない: %+v", byReviewer)
	}
	testing_roundtrip.AssertEqual(t, *review, *byReviewer[index])
}

func newUUID(t *testing.T) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// accessReviewScheduling は、開始の時刻が来た有効な計画だけを開始の対象に返し、計画の更新が失敗すれば何も変えず、
// 完了していない回だけを進行中として返すことを確かめる。開始のジョブと期限のジョブは、この一覧で対象を選ぶ。
//
//spec:covers REQ-IDGOVERNANCE-021, REQ-IDGOVERNANCE-025: 開始の対象は有効で次回の時刻が来た計画だけで、計画の更新は失敗すれば何も変えず、別のテナントからは更新できず、進行中の回は完了していない回だけであること。
func accessReviewScheduling(t *testing.T, f AccessReviewFixture) {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	newPlan := func(next *time.Time, enabled bool) *igdomain.AccessReviewPlan {
		plan := &igdomain.AccessReviewPlan{
			ID: newUUID(t), TenantID: f.TenantA, Revision: 1, NextStartAt: next,
			Name: "Plan", Enabled: enabled, TargetKind: "agent", ResourceIDs: []string{"agent"}, FallbackReviewerID: "reviewer", DefaultDecision: "revoke", StartsAt: now, DurationDays: 1,
		}
		if err := f.Plans.CreatePlan(ctx, plan); err != nil {
			t.Fatalf("CreatePlan: %v", err)
		}
		return plan
	}
	due, notYet, disabled, unscheduled := newPlan(&past, true), newPlan(&future, true), newPlan(&past, false), newPlan(nil, true)
	ready, err := f.Plans.ReadyPlans(ctx, now)
	if err != nil {
		t.Fatalf("ReadyPlans: %v", err)
	}
	readyIDs := map[string]bool{}
	for _, plan := range ready {
		readyIDs[plan.ID] = true
	}
	if !readyIDs[due.ID] || readyIDs[notYet.ID] || readyIDs[disabled.ID] || readyIDs[unscheduled.ID] {
		t.Fatalf("ReadyPlans = %v、有効で時刻の来た %s だけのはず", readyIDs, due.ID)
	}

	sentinel := errors.New("rollback")
	if _, err := f.Plans.UpdatePlan(ctx, f.TenantA, due.ID, func(p *igdomain.AccessReviewPlan) error { p.Enabled = false; return sentinel }); !errors.Is(err, sentinel) {
		t.Fatalf("失敗する UpdatePlan = %v", err)
	}
	if _, err := f.Plans.UpdatePlan(ctx, f.TenantB, due.ID, func(*igdomain.AccessReviewPlan) error {
		t.Error("別のテナントの更新が計画に届いた")
		return nil
	}); !errors.Is(err, igdomain.ErrAccessReviewInvalid) {
		t.Fatalf("別のテナントの UpdatePlan = %v、ErrAccessReviewInvalid のはず", err)
	}
	updated, err := f.Plans.UpdatePlan(ctx, f.TenantA, due.ID, func(p *igdomain.AccessReviewPlan) error {
		if !p.Enabled {
			t.Error("失敗した更新が計画に残った")
		}
		p.Name, p.LastError = "Renamed", "notify_failed"
		return nil
	})
	if err != nil || updated == nil || updated.Name != "Renamed" {
		t.Fatalf("UpdatePlan = (%+v, %v)", updated, err)
	}
	if found, err := f.Plans.FindPlan(ctx, f.TenantA, due.ID); err != nil || found == nil || found.Name != "Renamed" || found.LastError != "notify_failed" {
		t.Fatalf("更新した計画 = (%+v, %v)", found, err)
	}

	open := &igdomain.AccessReview{ID: newUUID(t), TenantID: f.TenantA, PlanID: due.ID, Name: "Open", TargetKind: "agent", DefaultDecision: "revoke", StartedAt: now, DueAt: future, Status: "open", Items: []igdomain.AccessReviewItem{{ID: "one", ReviewerID: "reviewer"}}}
	done := &igdomain.AccessReview{ID: newUUID(t), TenantID: f.TenantA, PlanID: notYet.ID, Name: "Done", TargetKind: "agent", DefaultDecision: "revoke", StartedAt: now, DueAt: future, Status: "completed", Items: []igdomain.AccessReviewItem{{ID: "one", ReviewerID: "reviewer"}}}
	for _, pair := range []struct {
		plan   *igdomain.AccessReviewPlan
		review *igdomain.AccessReview
	}{{due, open}, {notYet, done}} {
		plan, err := f.Plans.FindPlan(ctx, f.TenantA, pair.plan.ID)
		if err != nil || plan == nil {
			t.Fatalf("FindPlan = (%+v, %v)", plan, err)
		}
		if ok, err := f.Plans.CaptureReview(ctx, plan, pair.review, nil); err != nil || !ok {
			t.Fatalf("CaptureReview = (%v, %v)", ok, err)
		}
	}
	active, err := f.Reviews.ActiveReviews(ctx)
	if err != nil {
		t.Fatalf("ActiveReviews: %v", err)
	}
	activeIDs := map[string]bool{}
	for _, review := range active {
		activeIDs[review.ID] = true
	}
	if !activeIDs[open.ID] || activeIDs[done.ID] {
		t.Fatalf("ActiveReviews = %v、完了していない %s だけのはず", activeIDs, open.ID)
	}
}
