package usecases_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	idmusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/usecases"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
)

func exportCount(t *testing.T, deps idmusecases.DataExportDeps, target idmdomain.DataExportTargetKind) int {
	t.Helper()
	views, err := idmusecases.ListDataExports(exportTestCtx(), deps, idmusecases.ExportScope{Target: target})
	if err != nil {
		t.Fatal(err)
	}
	return len(views)
}

// 拒否した開始が残すものは無い。ジョブも監査の記録も作らないことまで読む。
//
//spec:covers EX-IDMANAGEMENT-039-01, EX-IDMANAGEMENT-039-02: 重複した列と許可していない絞り込みの開始を拒否し、ジョブを作らず DataExportRequested を発行しないこと。
func TestStartDataExportRejectsDuplicateColumnsAndUnknownFiltersWithoutAJob(t *testing.T) {
	deps, rec := seededExportDeps(t)
	ctx := exportTestCtx()
	now := time.Now().UTC()
	if _, err := idmusecases.StartDataExport(ctx, deps, "admin", "user", []string{"email", "email"}, nil, now); !errors.Is(err, idmdomain.ErrInvalidExportColumns) {
		t.Fatalf("重複した列: err=%v, want ErrInvalidExportColumns", err)
	}
	if _, err := idmusecases.StartDataExport(ctx, deps, "admin", "user", []string{"email"}, map[string]string{"email": "a@example.test"}, now); !errors.Is(err, idmusecases.ErrInvalidExportFilter) {
		t.Fatalf("User の未許可の絞り込み: err=%v, want ErrInvalidExportFilter", err)
	}
	if _, err := idmusecases.StartDataExport(ctx, deps, "admin", "group", []string{"name"}, map[string]string{"status": "active"}, now); !errors.Is(err, idmusecases.ErrInvalidExportFilter) {
		t.Fatalf("Group の絞り込み: err=%v, want ErrInvalidExportFilter", err)
	}
	if _, err := idmusecases.StartDataExport(ctx, deps, "admin", "user", []string{"email"}, map[string]string{"status": "sleeping"}, now); !errors.Is(err, idmusecases.ErrInvalidExportFilter) {
		t.Fatalf("未知の状態: err=%v, want ErrInvalidExportFilter", err)
	}
	// 状態の表にない値は、どの User も取らないので絞り込みにも使えない。
	if _, err := idmusecases.StartDataExport(ctx, deps, "admin", "user", []string{"email"}, map[string]string{"status": "suspended"}, now); !errors.Is(err, idmusecases.ErrInvalidExportFilter) {
		t.Fatalf("状態の表にない状態: err=%v, want ErrInvalidExportFilter", err)
	}
	if count := exportCount(t, deps, idmdomain.ExportTargetUser) + exportCount(t, deps, idmdomain.ExportTargetGroup); count != 0 {
		t.Fatalf("拒否した開始がエクスポートを %d 件作った", count)
	}
	if types := rec.types(); len(types) != 0 {
		t.Fatalf("拒否した開始がイベントを発行した: %v", types)
	}
}

//spec:covers EX-IDMANAGEMENT-039-03: 状態の絞り込みを前後の空白と大文字と小文字を区別せずに受け付け、その状態の User だけを書き出すこと。
func TestStartDataExportAcceptsAStatusFilterRegardlessOfCaseAndSpaces(t *testing.T) {
	deps, _ := seededExportDeps(t)
	view, err := idmusecases.StartDataExport(exportTestCtx(), deps, "admin", "user", []string{"preferred_username"}, map[string]string{"status": " Active "}, time.Now().UTC())
	if err != nil {
		t.Fatalf("err=%v, want accepted", err)
	}
	job, err := deps.JobRepo.Get(context.Background(), view.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := idmusecases.DataExportHandler(deps)(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	var result idmusecases.DataExportResult
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	// 種の User は Active の alice と Disabled の 1 人である。
	if result.TotalRows != 1 {
		t.Fatalf("total_rows=%d, want only the Active user", result.TotalRows)
	}
}

//spec:covers EX-IDMANAGEMENT-040-01: エクスポートの一覧を作成の新しい順に返すこと。
func TestListDataExportsReturnsNewestFirst(t *testing.T) {
	deps, _ := seededExportDeps(t)
	ctx := exportTestCtx()
	base := time.Date(2026, 7, 25, 9, 0, 0, 0, time.UTC)
	first, err := idmusecases.StartDataExport(ctx, deps, "admin", "user", []string{"email"}, nil, base)
	if err != nil {
		t.Fatal(err)
	}
	second, err := idmusecases.StartDataExport(ctx, deps, "admin", "user", []string{"email"}, nil, base.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	views, err := idmusecases.ListDataExports(ctx, deps, idmusecases.ExportScope{Target: idmdomain.ExportTargetUser})
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 || views[0].ID != second.ID || views[1].ID != first.ID {
		t.Fatalf("order=%v, want [%s %s]", exportIDs(views), second.ID, first.ID)
	}
}

//spec:covers REQ-IDMANAGEMENT-040, EX-IDMANAGEMENT-040-02: 別の種類のエクスポートが 200 件より多く作られても、要求した種類の一覧に古いエクスポートが現れ、各一覧を 200 件に制限すること。
func TestListDataExportsLimitsTheResultsAfterFilteringByTarget(t *testing.T) {
	deps, _ := seededExportDeps(t)
	ctx := exportTestCtx()
	base := time.Date(2026, 7, 25, 9, 0, 0, 0, time.UTC)
	userExport, err := idmusecases.StartDataExport(ctx, deps, "admin", "user", []string{"email"}, nil, base)
	if err != nil {
		t.Fatal(err)
	}
	groupIDs := make([]string, 0, 201)
	for range 201 {
		view, err := idmusecases.StartDataExport(ctx, deps, "admin", "group", []string{"name"}, nil, base.Add(time.Second))
		if err != nil {
			t.Fatal(err)
		}
		groupIDs = append(groupIDs, view.ID)
	}
	slices.Sort(groupIDs)
	slices.Reverse(groupIDs)
	users, err := idmusecases.ListDataExports(ctx, deps, idmusecases.ExportScope{Target: idmdomain.ExportTargetUser})
	if err != nil || len(users) != 1 || users[0].ID != userExport.ID {
		t.Fatalf("User のエクスポート=%v err=%v, want %s", exportIDs(users), err, userExport.ID)
	}
	groups, err := idmusecases.ListDataExports(ctx, deps, idmusecases.ExportScope{Target: idmdomain.ExportTargetGroup})
	if err != nil || !slices.Equal(exportIDs(groups), groupIDs[:200]) {
		t.Fatalf("Group のエクスポートが %d 件, err=%v, want 同時刻のエクスポートを ID の降順で 200 件", len(groups), err)
	}
}

//spec:covers REQ-IDMANAGEMENT-040: メンバーの一覧は、作成時刻が同じジョブがページをまたいでも、要求したテナントと Group のジョブだけを返すこと。
func TestListDataExportsKeepsTheTenantAndGroupScopeAcrossPages(t *testing.T) {
	deps, _ := seededExportDeps(t)
	ctx := exportTestCtx()
	now := time.Date(2026, 7, 25, 9, 0, 0, 0, time.UTC)
	seed := func(tenant, group string, createdAt time.Time) string {
		t.Helper()
		job, _, err := deps.JobRepo.Enqueue(ctx, jobsports.EnqueueInput{
			TenantID: tenant, Kind: idmusecases.KindDataExport, Lane: jobsdomain.LaneBulk, Now: createdAt,
			Params: mustMarshal(t, idmusecases.DataExportParams{
				Target: string(idmdomain.ExportTargetGroupMembership), Filter: map[string]string{"group_id": group},
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		return job.ID
	}
	want := seed(pgstore.ID("acme"), pgstore.ID("g1"), now.Add(-time.Minute))
	seed(pgstore.ID("other-tenant"), pgstore.ID("g1"), now)
	for range 201 {
		seed(pgstore.ID("acme"), pgstore.ID("g2"), now)
	}
	views, err := idmusecases.ListDataExports(ctx, deps, idmusecases.ExportScope{Target: idmdomain.ExportTargetGroupMembership, GroupID: pgstore.ID("g1")})
	if err != nil || len(views) != 1 || views[0].ID != want {
		t.Fatalf("g1 のエクスポート=%v err=%v, want %s", exportIDs(views), err, want)
	}
}

// REQ-IDMANAGEMENT-079 の主要な使い方：保持期限は完了の時刻から数える。
//
//spec:covers EX-IDMANAGEMENT-079-01: 作成の 1 日後に完了したエクスポートの expires_at が完了の 30 日後であり、その直前までダウンロードでき、その時刻以降は expired になること。
func TestDataExportExpiresThirtyDaysAfterCompletion(t *testing.T) {
	deps, _ := seededExportDeps(t)
	ctx := exportTestCtx()
	created := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	completed := created.Add(24 * time.Hour)
	started, err := idmusecases.StartDataExport(ctx, deps, "admin", "user", []string{"email"}, nil, created)
	if err != nil {
		t.Fatal(err)
	}
	if started.ExpiresAt != nil {
		t.Fatalf("queued のエクスポートが expires_at=%v を返した", started.ExpiresAt)
	}
	completeExport(t, deps, started.ID, created, completed)
	scope := idmusecases.ExportScope{Target: idmdomain.ExportTargetUser}

	wantExpiry := completed.Add(30 * 24 * time.Hour)
	deps.Now = func() time.Time { return wantExpiry.Add(-time.Second) }
	view, err := idmusecases.GetDataExport(ctx, deps, scope, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	if view.ExpiresAt == nil || !view.ExpiresAt.Equal(wantExpiry) {
		t.Fatalf("expires_at=%v, want %v", view.ExpiresAt, wantExpiry)
	}
	if view.Status != idmdomain.ExportStatusSucceeded || !view.Downloadable {
		t.Fatalf("期限の直前に status=%s downloadable=%v", view.Status, view.Downloadable)
	}

	deps.Now = func() time.Time { return wantExpiry }
	view, err = idmusecases.GetDataExport(ctx, deps, scope, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != idmdomain.ExportStatusExpired || view.Downloadable {
		t.Fatalf("期限の時刻に status=%s downloadable=%v, want expired", view.Status, view.Downloadable)
	}
}

// completeExport は、エクスポートのジョブを claimed の時刻に取得し、completed の時刻に生成を終える。
func completeExport(t *testing.T, deps idmusecases.DataExportDeps, exportID string, claimed, completed time.Time) {
	t.Helper()
	ctx := exportTestCtx()
	jobs, err := deps.JobRepo.ClaimBatch(ctx, "worker-1", jobsdomain.LaneBulk, 10, 48*time.Hour, claimed)
	if err != nil || len(jobs) != 1 || jobs[0].ID != exportID {
		t.Fatalf("claim: jobs=%v err=%v", jobs, err)
	}
	result, err := idmusecases.DataExportHandler(deps)(ctx, jobs[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deps.JobRepo.Complete(ctx, exportID, "worker-1", result, completed); err != nil {
		t.Fatal(err)
	}
}

func exportIDs(views []*idmusecases.DataExportView) []string {
	out := make([]string, len(views))
	for i, view := range views {
		out[i] = view.ID
	}
	return out
}
