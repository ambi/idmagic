package usecases

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/logging"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	dbpg "github.com/ambi/idmagic/idmagic/tenancy/internal/db_postgres"
)

//spec:covers REQ-TENANCY-049: 置き換える前の使用量と件数が異なるときだけ、テナント、置き換える前の使用量と件数を警告ログへ残す。
func TestRecountUserUsageWarnsOnlyWhenTheUsageDrifted(t *testing.T) {
	var buf bytes.Buffer
	previousLogger := logging.Default()
	logging.SetDefault(logging.New(&buf, slog.LevelDebug, "test", ""))
	t.Cleanup(func() { logging.SetDefault(previousLogger) })
	ctx := context.Background()
	repo := dbpg.NewQuotaRepository(rows.DB(t))
	if err := repo.CheckAndIncrement(ctx, rows.ID("tenant-a"), tenancydomain.ResourceUsers, 3); err != nil {
		t.Fatal(err)
	}
	count := func(n int) func(context.Context) (int, error) {
		return func(context.Context) (int, error) { return n, nil }
	}

	if err := RecountUserUsage(ctx, repo, rows.ID("tenant-a"), count(3)); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Fatalf("a recount without drift logged %s", buf.String())
	}
	if err := RecountUserUsage(ctx, repo, rows.ID("tenant-a"), count(2)); err != nil {
		t.Fatal(err)
	}
	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("log %q: %v", buf.String(), err)
	}
	if entry["level"] != "WARN" || entry["tenant_id"] != rows.ID("tenant-a") || entry["previous_usage"] != float64(3) || entry["counted"] != float64(2) {
		t.Fatalf("warning = %v, want the tenant, the previous usage 3 and the count 2", entry)
	}
	usage, err := repo.GetUsage(ctx, rows.ID("tenant-a"))
	if err != nil || usage.Users != 2 {
		t.Fatalf("usage = %+v, %v; want users 2", usage, err)
	}
}

//spec:covers REQ-TENANCY-051: セッションの使用量が件数とずれていたとき、テナント、置き換える前の使用量と件数を警告ログへ残し、User の使用量を変えない。
func TestRecountActiveSessionUsageWarnsOnDriftAndKeepsUsers(t *testing.T) {
	var buf bytes.Buffer
	previousLogger := logging.Default()
	logging.SetDefault(logging.New(&buf, slog.LevelDebug, "test", ""))
	t.Cleanup(func() { logging.SetDefault(previousLogger) })
	ctx := context.Background()
	repo := dbpg.NewQuotaRepository(rows.DB(t))
	if err := repo.CheckAndIncrement(ctx, rows.ID("tenant-a"), tenancydomain.ResourceActiveSessions, 4); err != nil {
		t.Fatal(err)
	}
	if err := repo.CheckAndIncrement(ctx, rows.ID("tenant-a"), tenancydomain.ResourceUsers, 3); err != nil {
		t.Fatal(err)
	}

	if err := RecountActiveSessionUsage(ctx, repo, rows.ID("tenant-a"), func(context.Context) (int, error) { return 1, nil }); err != nil {
		t.Fatal(err)
	}

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("log %q: %v", buf.String(), err)
	}
	if entry["level"] != "WARN" || entry["message"] != "active session usage recounted" || entry["tenant_id"] != rows.ID("tenant-a") || entry["previous_usage"] != float64(4) || entry["counted"] != float64(1) {
		t.Fatalf("warning = %v, want the tenant, the previous usage 4 and the count 1", entry)
	}
	usage, err := repo.GetUsage(ctx, rows.ID("tenant-a"))
	if err != nil || usage.ActiveSessions != 1 || usage.Users != 3 {
		t.Fatalf("usage = %+v, %v; want active sessions 1 and users 3", usage, err)
	}
}
