package usecases_test

import (
	"context"
	"testing"

	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

//spec:covers REQ-PROVISIONING-013: フル同期の開始を保存しきれなければ、対象に届かないタスクも、完了しないフル同期も、接続の同期の時刻も残さず、やり直しで全対象がそろうこと。
func TestFullResyncStartsWithAllItsTasksOrNotAtAll(t *testing.T) {
	for name, refused := range map[string]struct{ operation, table string }{
		"タスクを関連付けられない": {"INSERT", "provisioning_full_resync_tasks"},
		"接続の時刻を変えられない": {"UPDATE", "provisioning_connections"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFullResyncFixture(t, rows.ID("u1"), rows.ID("u2"))
			restore := rows.RefuseWrites(t, rows.Isolated(t), refused.operation, refused.table)
			if _, err := provisioningusecases.StartFullResync(context.Background(), f.admin, testTenantID, rows.ID("app-1"), clock.Now()); err == nil {
				t.Fatal("保存を拒んだのにフル同期が始まった")
			}
			restore()

			tasks, err := f.taskRepo.ListByConnection(t.Context(), testTenantID, rows.ID("app-1"), nil, 50)
			if err != nil {
				t.Fatal(err)
			}
			conn, err := f.admin.ConnectionRepo.Find(t.Context(), testTenantID, rows.ID("app-1"))
			if err != nil {
				t.Fatal(err)
			}
			var resyncs int
			//sql:raw 完了しないフル同期が残っていないことは、件数を返す製品の問い合わせがないので直接数える。
			if err := rows.Isolated(t).QueryRow(t.Context(), "SELECT count(*) FROM provisioning_full_resyncs").Scan(&resyncs); err != nil {
				t.Fatal(err)
			}
			if len(tasks) != 0 || resyncs != 0 || conn.LastFullSyncAt != nil || len(f.events) != 0 {
				t.Fatalf("tasks=%d resyncs=%d last=%v events=%d、何も残らないはず", len(tasks), resyncs, conn.LastFullSyncAt, len(f.events))
			}
			if tasks := f.start(); len(tasks) != 2 {
				t.Fatalf("やり直したタスク = %d、2 のはず", len(tasks))
			}
		})
	}
}
