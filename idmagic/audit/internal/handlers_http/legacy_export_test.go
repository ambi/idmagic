package handlers_http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	auditdomain "github.com/ambi/idmagic/idmagic/audit/domain"
	auditusecases "github.com/ambi/idmagic/idmagic/audit/internal/usecases"
	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/labstack/echo/v5"
)

type legacyExportEvents struct {
	auditports.AuditEventRepository
	record *auditports.AuditEventRecord
	calls  int
}

func (r *legacyExportEvents) List(context.Context, auditports.AuditEventQuery) ([]*auditports.AuditEventRecord, error) {
	r.calls++
	return []*auditports.AuditEventRecord{r.record}, nil
}

//spec:covers REQ-AUDIT-012: 二つの同期枠が使用中なら読まずに拒否し、バイト超過でも部分 JSON を送らない。
func TestLegacyAuditExportConcurrencyAndByteBounds(t *testing.T) {
	repo := &legacyExportEvents{record: &auditports.AuditEventRecord{ID: "event", TenantID: "a", Type: "UserAuthenticated", OccurredAt: clock.Now(), Payload: map[string]any{"data": strings.Repeat("x", 17<<20)}}}
	deps := Deps{AuditEventRepo: repo, Exports: auditusecases.ExportDeps{Events: repo, Codec: support.NewCursorCodec([]byte("test-export"))}, ExportPolicy: auditdomain.DefaultExportPolicy()}
	actor := &support.Principal{ID: "owner", TenantID: "a"}
	for range 2 {
		legacyExportSlots <- struct{}{}
	}
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest("GET", "/api/admin/v1/audit-events/export", http.NoBody), rec)
	err := deps.exportAuditEvents(c, actor, tenantAuditScope("a"), contract.ExportAdminAuditEvents{})
	for range 2 {
		<-legacyExportSlots
	}
	if err != nil || rec.Code != 429 || repo.calls != 0 {
		t.Fatalf("busy status=%d calls=%d err=%v", rec.Code, repo.calls, err)
	}
	rec = httptest.NewRecorder()
	c = echo.New().NewContext(httptest.NewRequest("GET", "/api/admin/v1/audit-events/export", http.NoBody), rec)
	if err := deps.exportAuditEvents(c, actor, tenantAuditScope("a"), contract.ExportAdminAuditEvents{}); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 422 || strings.Contains(rec.Body.String(), `"events"`) {
		t.Fatalf("byte limit status=%d body=%s", rec.Code, rec.Body.String())
	}
}
