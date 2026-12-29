package bootstrap

import (
	"context"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/audit"
	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	"github.com/ambi/idmagic/idmagic/shared/logging"
)

//spec:covers REQ-AUDIT-002: 共通配信点は tenant、時刻、行為者と変更項目を監査へ投影し、内容が同じ別発生を省かない。
func TestCharacterizeAuditEmission(t *testing.T) {
	deps, _ := newSecurityNotificationDeps(t)
	repo := audit.NewPostgresModule(rows.Isolated(t)).AuditEventRepo
	deps.Audit.AuditEventRepo = repo
	now := time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)
	event := &idmdomain.UserUpdated{At: now, TenantID: rows.ID("tenant-a"), ActorUserID: "admin", TargetUserID: "alice", ChangedFields: []string{"email"}}
	emit := deps.NewEmitFunc(logging.Default())
	emit(event)
	emit(event)
	records, err := repo.List(context.Background(), auditports.AuditEventQuery{TenantID: rows.ID("tenant-a")})
	if err != nil || len(records) != 2 {
		t.Fatalf("projection = %+v,%v", records, err)
	}
	for _, row := range records {
		if row.Type != "UserUpdated" || !row.OccurredAt.Equal(now) || row.Payload["actorUserId"] != "admin" || row.Payload["targetUserId"] != "alice" {
			t.Fatalf("record = %+v", row)
		}
		fields, ok := row.Payload["changedFields"].([]any)
		if !ok || len(fields) != 1 || fields[0] != "email" {
			t.Fatalf("fields = %v", fields)
		}
	}
	if records[0].ID == records[1].ID {
		t.Fatal("distinct occurrences share an ID")
	}
	if records, _ := repo.List(context.Background(), auditports.AuditEventQuery{TenantID: rows.ID("tenant-b")}); len(records) != 0 {
		t.Fatal("tenant isolation lost")
	}
}
