package testing_contract

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	directoryports "github.com/ambi/idmagic/idmagic/sourcing/directory/ports"
	directorydomain "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/domain"
	directoryinternalports "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/ports"
)

// IngestionFixture は取り込みの保存先と、外部キーを満たす Connector と User を作る関数である。
type IngestionFixture struct {
	Correlations interface {
		directoryinternalports.CorrelationRepository
		directoryports.CorrelationWriter
	}
	GroupCorrelations interface {
		directoryinternalports.GroupCorrelationRepository
		directoryports.GroupCorrelationWriter
	}
	Runs          directoryinternalports.IngestionRunRepository
	TenantID      string
	OtherTenantID string
	NewConnector  func(t *testing.T, tenantID string) string
	NewUser       func(t *testing.T, tenantID string) string
	NewGroup      func(t *testing.T, tenantID string) string
}

// RunIngestion は REQ-SOURCING-015〜019 が保存先に求める、対応の範囲、実行の打ち切り、
// バッチの一度だけの記録と件数、完了の条件、一覧の順序を確かめる。
func RunIngestion(t *testing.T, f IngestionFixture) {
	t.Helper()
	ctx := context.Background()
	base := time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)
	connector := f.NewConnector(t, f.TenantID)
	sibling := f.NewConnector(t, f.TenantID)
	foreign := f.NewConnector(t, f.OtherTenantID)

	t.Run("correlations", func(t *testing.T) {
		seen, missed, foreignUser := f.NewUser(t, f.TenantID), f.NewUser(t, f.TenantID), f.NewUser(t, f.OtherTenantID)
		first, second := uuid.NewV4().String(), uuid.NewV4().String()
		for _, c := range []directoryports.UserCorrelation{
			{TenantID: f.TenantID, ConnectorID: connector, ExternalID: "b-seen", UserID: seen, LastSeenRunID: first},
			{TenantID: f.TenantID, ConnectorID: connector, ExternalID: "a-missed", UserID: missed, LastSeenRunID: first},
			{TenantID: f.OtherTenantID, ConnectorID: foreign, ExternalID: "b-seen", UserID: foreignUser, LastSeenRunID: first},
		} {
			if err := f.Correlations.SaveUserCorrelation(ctx, c); err != nil {
				t.Fatalf("SaveUserCorrelation: %v", err)
			}
		}
		got, err := f.Correlations.Find(ctx, f.TenantID, connector, "b-seen")
		if err != nil || got == nil || got.UserID != seen {
			t.Fatalf("Find = %+v, %v", got, err)
		}
		for _, scope := range [][2]string{{f.TenantID, sibling}, {f.OtherTenantID, connector}} {
			if got, err := f.Correlations.Find(ctx, scope[0], scope[1], "b-seen"); err != nil || got != nil {
				t.Fatalf("Find outside the connector %v = %+v, %v", scope, got, err)
			}
		}
		if err := f.Correlations.MarkSeen(ctx, f.TenantID, connector, "b-seen", second); err != nil {
			t.Fatal(err)
		}
		notSeen, err := f.Correlations.ListNotSeenIn(ctx, f.TenantID, connector, second)
		all, listErr := f.Correlations.List(ctx, f.TenantID, connector)
		if listErr != nil || len(all) != 2 {
			t.Fatalf("List = %+v, %v", all, listErr)
		}
		if err != nil || len(notSeen) != 1 || notSeen[0].ExternalID != "a-missed" {
			t.Fatalf("ListNotSeenIn = %+v, %v", notSeen, err)
		}
		managed, err := f.Correlations.CorrelatedUserIDs(ctx, f.TenantID, []string{seen, foreignUser, "not-a-uuid"})
		if err != nil || !managed[seen] || managed[foreignUser] || len(managed) != 1 {
			t.Fatalf("CorrelatedUserIDs = %v, %v", managed, err)
		}
		// SID の検索は Connector とテナントを限定し、重複と空の SID を拒否する。
		const sid = "S-1-5-21-1-2-3-1000"
		setSID := func(externalID, value string) {
			t.Helper()
			if err := f.Correlations.SetADObjectSID(ctx, f.TenantID, connector, externalID, value); err != nil {
				t.Fatal(err)
			}
		}
		assertSID := func(tenantID, connectorID, value, want string) {
			t.Helper()
			got, err := f.Correlations.FindUserBySID(ctx, tenantID, connectorID, value)
			if err != nil || got != want {
				t.Fatalf("SID lookup = %q, %v; want %q", got, err, want)
			}
		}
		setSID("b-seen", sid)
		assertSID(f.TenantID, connector, sid, seen)
		assertSID(f.TenantID, sibling, sid, "")
		assertSID(f.OtherTenantID, connector, sid, "")
		assertSID(f.TenantID, connector, "", "")
		setSID("a-missed", sid)
		assertSID(f.TenantID, connector, sid, "")
		setSID("b-seen", "")
		assertSID(f.TenantID, connector, sid, missed)
	})

	t.Run("runs", func(t *testing.T) {
		run := func(id, connectorID string, at time.Duration) directorydomain.IngestionRun {
			return directorydomain.IngestionRun{
				TenantID: f.TenantID, ID: id, ConnectorID: connectorID, Mode: directorydomain.ModeFull,
				Status: directorydomain.RunRunning, StartedAt: base.Add(at),
			}
		}
		older, newer, other := run(uuid.NewV4().String(), connector, 0), run(uuid.NewV4().String(), connector, time.Minute), run(uuid.NewV4().String(), sibling, 0)
		for _, r := range []directorydomain.IngestionRun{older, other, newer} {
			if err := f.Runs.Start(ctx, r); err != nil {
				t.Fatalf("Start: %v", err)
			}
		}
		statusOf := func(id, connectorID string) directorydomain.IngestionRunStatus {
			t.Helper()
			found, err := f.Runs.Find(ctx, f.TenantID, connectorID, id)
			if err != nil || found == nil {
				t.Fatalf("Find(%s) = %+v, %v", id, found, err)
			}
			return found.Status
		}
		if statusOf(older.ID, connector) != directorydomain.RunSuperseded || statusOf(newer.ID, connector) != directorydomain.RunRunning || statusOf(other.ID, sibling) != directorydomain.RunRunning {
			t.Fatalf("Start superseded the wrong runs")
		}
		if found, err := f.Runs.Find(ctx, f.TenantID, sibling, newer.ID); err != nil || found != nil {
			t.Fatalf("Find through another connector = %+v, %v", found, err)
		}

		results := []directorydomain.ItemResult{
			{ExternalID: "a", Outcome: directorydomain.OutcomeCreated}, {ExternalID: "b", Outcome: directorydomain.OutcomeFailed, Error: directorydomain.ItemErrorUsernameConflict},
		}
		batch := directorydomain.IngestionBatch{TenantID: f.TenantID, RunID: newer.ID, BatchID: "b1", Digest: "d1", Results: results, RecordedAt: base}
		if recorded, err := f.Runs.RecordBatch(ctx, batch); err != nil || recorded.Digest != "d1" || !slices.Equal(recorded.Results, results) {
			t.Fatalf("RecordBatch = %+v, %v", recorded, err)
		}
		again := batch
		again.Digest, again.Results = "d2", results[:1]
		if recorded, err := f.Runs.RecordBatch(ctx, again); err != nil || recorded.Digest != "d1" || len(recorded.Results) != 2 {
			t.Fatalf("RecordBatch of a recorded id = %+v, %v; want the first batch", recorded, err)
		}
		second := directorydomain.IngestionBatch{
			TenantID: f.TenantID, RunID: newer.ID, BatchID: "b0", Digest: "d3",
			Results: []directorydomain.ItemResult{{ExternalID: "c", Outcome: directorydomain.OutcomeDeleted}}, RecordedAt: base,
		}
		if _, err := f.Runs.RecordBatch(ctx, second); err != nil {
			t.Fatal(err)
		}
		found, err := f.Runs.FindBatch(ctx, f.TenantID, newer.ID, "b1")
		if err != nil || found == nil || found.Digest != "d1" {
			t.Fatalf("FindBatch = %+v, %v", found, err)
		}
		if found, err := f.Runs.FindBatch(ctx, f.OtherTenantID, newer.ID, "b1"); err != nil || found != nil {
			t.Fatalf("FindBatch from another tenant = %+v, %v", found, err)
		}
		batches, err := f.Runs.ListBatches(ctx, f.TenantID, newer.ID)
		if err != nil || len(batches) != 2 || batches[0].BatchID != "b1" || batches[1].BatchID != "b0" {
			t.Fatalf("ListBatches = %+v, %v; want the recorded order", batches, err)
		}
		want := directorydomain.RunCounts{Batches: 2, Items: 3, Created: 1, Deleted: 1, Failed: 1}
		if got, _ := f.Runs.Find(ctx, f.TenantID, connector, newer.ID); got.Counts != want {
			t.Fatalf("counts = %+v, want %+v", got.Counts, want)
		}

		if changed, err := f.Runs.Complete(ctx, f.TenantID, older.ID, base, 0, 0); err != nil || changed {
			t.Fatalf("Complete of a superseded run = %v, %v", changed, err)
		}
		if changed, err := f.Runs.Complete(ctx, f.TenantID, newer.ID, base.Add(time.Hour), 4, 2); err != nil || !changed {
			t.Fatalf("Complete = %v, %v", changed, err)
		}
		completed, _ := f.Runs.Find(ctx, f.TenantID, connector, newer.ID)
		if completed.Status != directorydomain.RunCompleted || completed.CompletedAt == nil || !completed.CompletedAt.Equal(base.Add(time.Hour)) || completed.Counts.Disabled != 4 || completed.Counts.DeletedGroups != 2 {
			t.Fatalf("completed run = %+v", completed)
		}
		if changed, err := f.Runs.Complete(ctx, f.TenantID, newer.ID, base, 0, 0); err != nil || changed {
			t.Fatalf("Complete twice = %v, %v", changed, err)
		}

		listed, err := f.Runs.List(ctx, f.TenantID, connector, 10)
		if err != nil || len(listed) != 2 || listed[0].ID != newer.ID || listed[1].ID != older.ID {
			t.Fatalf("List = %+v, %v; want newest first", listed, err)
		}
		if listed, err := f.Runs.List(ctx, f.TenantID, connector, 1); err != nil || len(listed) != 1 {
			t.Fatalf("List with a limit = %+v, %v", listed, err)
		}
	})

	t.Run("group correlations", func(t *testing.T) {
		seen, missed, replaced, foreignGroup := f.NewGroup(t, f.TenantID), f.NewGroup(t, f.TenantID), f.NewGroup(t, f.TenantID), f.NewGroup(t, f.OtherTenantID)
		first, second := uuid.NewV4().String(), uuid.NewV4().String()
		for _, c := range []directoryports.GroupCorrelation{
			{TenantID: f.TenantID, ConnectorID: connector, ExternalID: "b-seen", GroupID: seen, LastSeenRunID: first},
			{TenantID: f.TenantID, ConnectorID: connector, ExternalID: "a-missed", GroupID: missed, LastSeenRunID: first},
			{TenantID: f.OtherTenantID, ConnectorID: foreign, ExternalID: "b-seen", GroupID: foreignGroup, LastSeenRunID: first},
		} {
			if err := f.GroupCorrelations.SaveGroupCorrelation(ctx, c); err != nil {
				t.Fatalf("SaveGroupCorrelation: %v", err)
			}
		}
		got, err := f.GroupCorrelations.Find(ctx, f.TenantID, connector, "b-seen")
		if err != nil || got == nil || got.GroupID != seen {
			t.Fatalf("Find = %+v, %v", got, err)
		}
		for _, scope := range [][2]string{{f.TenantID, sibling}, {f.OtherTenantID, connector}} {
			if got, err := f.GroupCorrelations.Find(ctx, scope[0], scope[1], "b-seen"); err != nil || got != nil {
				t.Fatalf("Find outside the connector %v = %+v, %v", scope, got, err)
			}
		}
		if err := f.GroupCorrelations.MarkSeen(ctx, f.TenantID, connector, "b-seen", second); err != nil {
			t.Fatal(err)
		}
		listed, err := f.GroupCorrelations.List(ctx, f.TenantID, connector)
		if err != nil || len(listed) != 2 || listed[0].ExternalID != "a-missed" || listed[1].LastSeenRunID != second {
			t.Fatalf("List = %+v, %v; want ordered by external ID with the mark", listed, err)
		}
		// 同じ Connector と外部の不変 ID の保存は、古い対応を新しい Group へ置き換える。
		if err := f.GroupCorrelations.SaveGroupCorrelation(ctx, directoryports.GroupCorrelation{TenantID: f.TenantID, ConnectorID: connector, ExternalID: "a-missed", GroupID: replaced, LastSeenRunID: second}); err != nil {
			t.Fatalf("replacing SaveGroupCorrelation: %v", err)
		}
		if got, _ := f.GroupCorrelations.Find(ctx, f.TenantID, connector, "a-missed"); got == nil || got.GroupID != replaced {
			t.Fatalf("replaced correlation = %+v", got)
		}
		managed, err := f.GroupCorrelations.CorrelatedGroupIDs(ctx, f.TenantID, []string{seen, missed, replaced, foreignGroup, "not-a-uuid"})
		if err != nil || !managed[seen] || managed[missed] || !managed[replaced] || managed[foreignGroup] {
			t.Fatalf("CorrelatedGroupIDs = %v, %v", managed, err)
		}
		if err := f.GroupCorrelations.Delete(ctx, f.TenantID, connector, "b-seen"); err != nil {
			t.Fatal(err)
		}
		if got, _ := f.GroupCorrelations.Find(ctx, f.TenantID, connector, "b-seen"); got != nil {
			t.Fatalf("deleted correlation = %+v", got)
		}
		if got, _ := f.GroupCorrelations.Find(ctx, f.OtherTenantID, foreign, "b-seen"); got == nil {
			t.Fatal("Delete removed another tenant's correlation")
		}
	})

	t.Run("group members reported in a run", func(t *testing.T) {
		run := directorydomain.IngestionRun{TenantID: f.TenantID, ConnectorID: sibling, ID: uuid.NewV4().String(), Mode: directorydomain.ModeIncremental, Status: directorydomain.RunRunning, StartedAt: base}
		other := run
		other.ID = uuid.NewV4().String()
		for _, r := range []directorydomain.IngestionRun{run, other} {
			if err := f.Runs.Start(ctx, r); err != nil {
				t.Fatal(err)
			}
		}
		for _, members := range [][]string{{"m1", "m2"}, {"m2", "m3"}, {}} {
			if err := f.Runs.RecordGroupMembers(ctx, f.TenantID, run.ID, "g", members); err != nil {
				t.Fatal(err)
			}
		}
		if err := f.Runs.RecordGroupMembers(ctx, f.TenantID, other.ID, "g", []string{"m9"}); err != nil {
			t.Fatal(err)
		}
		got, err := f.Runs.GroupMembers(ctx, f.TenantID, run.ID, "g")
		if err != nil || len(got) != 3 || !got["m1"] || !got["m2"] || !got["m3"] {
			t.Fatalf("GroupMembers = %v, %v; want the union of the recorded members", got, err)
		}
		if got, err := f.Runs.GroupMembers(ctx, f.TenantID, run.ID, "h"); err != nil || len(got) != 0 {
			t.Fatalf("GroupMembers of an unreported group = %v, %v", got, err)
		}
	})

	t.Run("protection and connector lock", func(t *testing.T) {
		id := uuid.NewV4().String()
		run := directorydomain.IngestionRun{TenantID: f.TenantID, ConnectorID: connector, ID: id, Mode: directorydomain.ModeFull, Status: directorydomain.RunRunning, StartedAt: base}
		if err := f.Runs.Start(ctx, run); err != nil {
			t.Fatal(err)
		}
		run.Status = directorydomain.RunAwaitingApproval
		run.Protection = &directorydomain.IngestionProtection{
			Thresholds: directorydomain.DisableThresholds{Count: 1, Percent: 20}, ActiveCount: 10, HeldAt: base,
			Candidates: []directorydomain.DisableCandidate{{UserID: uuid.NewV4().String(), ExternalID: "saved"}},
			GroupCount: 3, GroupCandidates: []directorydomain.GroupDeleteCandidate{{GroupID: uuid.NewV4().String(), ExternalID: "saved-group"}},
		}
		run.Counts.DeletedGroups = 2
		if err := f.Runs.SaveProgress(ctx, run); err != nil {
			t.Fatal(err)
		}
		got, err := f.Runs.Find(ctx, f.TenantID, connector, id)
		if err != nil || got.Protection == nil || got.Protection.Candidates[0].ExternalID != "saved" || got.Protection.Thresholds.Count != 1 {
			t.Fatalf("saved = %+v, %v", got, err)
		}
		if got.Protection.GroupCount != 3 || len(got.Protection.GroupCandidates) != 1 || got.Protection.GroupCandidates[0].ExternalID != "saved-group" || got.Counts.DeletedGroups != 2 {
			t.Fatalf("saved group protection = %+v, deleted groups %d", got.Protection, got.Counts.DeletedGroups)
		}
		got.Protection.Candidates[0].Done = true
		again, _ := f.Runs.Find(ctx, f.TenantID, connector, id)
		if again.Protection.Candidates[0].Done {
			t.Fatal("read mutated saved candidates")
		}
		got.Status = directorydomain.RunApplying
		if err := f.Runs.SaveProgress(ctx, *got); err != nil {
			t.Fatal(err)
		}
		newer := run
		newer.ID = uuid.NewV4().String()
		newer.Status = directorydomain.RunRunning
		newer.Protection = nil
		if err := f.Runs.Start(ctx, newer); !errors.Is(err, directoryinternalports.ErrRunBusy) {
			t.Fatalf("start while applying = %v", err)
		}
		called := false
		if err := f.Runs.WithConnectorLock(ctx, f.TenantID, connector, func() error {
			called = true
			if err := f.Runs.WithConnectorLock(ctx, f.TenantID, connector, func() error { t.Fatal("competing operation ran"); return nil }); !errors.Is(err, directoryinternalports.ErrRunBusy) {
				t.Fatalf("competing lock = %v", err)
			}
			return f.Runs.WithConnectorLock(ctx, f.TenantID, sibling, func() error { return nil })
		}); err != nil {
			t.Fatal(err)
		}
		if !called {
			t.Fatal("acquired lock did not execute the operation")
		}
		if err := f.Runs.WithConnectorLock(ctx, f.TenantID, connector, func() error { return nil }); err != nil {
			t.Fatalf("lock not released: %v", err)
		}
		got.Status = directorydomain.RunAwaitingApproval
		if err := f.Runs.SaveProgress(ctx, *got); err != nil {
			t.Fatal(err)
		}
		if err := f.Runs.Start(ctx, newer); err != nil {
			t.Fatal(err)
		}
		superseded, _ := f.Runs.Find(ctx, f.TenantID, connector, id)
		if superseded.Status != directorydomain.RunSuperseded {
			t.Fatalf("held run = %s", superseded.Status)
		}
	})
}
