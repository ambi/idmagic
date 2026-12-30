package usecases_test

// 主要ユースケース追跡: REQ-PROVISIONING-002、REQ-PROVISIONING-014。

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/provisioning/internal/testing_connections"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// eventRecorder は発行ポートに渡したイベントを発行順に残す。
type eventRecorder struct{ events []spec.DomainEvent }

func (r *eventRecorder) emit(event spec.DomainEvent) { r.events = append(r.events, event) }

func (r *eventRecorder) types() []string {
	types := make([]string, 0, len(r.events))
	for _, event := range r.events {
		types = append(types, event.EventType())
	}
	return types
}

//spec:covers EX-PROVISIONING-014-01: 資格情報を渡した更新だけが、保存した新しい credential_id を持つ ProvisioningCredentialRotated を発行する。
func TestAdminConnectionOperationsEmitTheirEventAfterSaving(t *testing.T) {
	ctx := context.Background()
	deps, connRepo, _ := newAdminDeps(t)
	recorder := &eventRecorder{}
	deps.Emit = recorder.emit
	now := time.Date(2026, 9, 24, 9, 0, 0, 0, time.UTC)
	register := provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        now,
	}

	if _, err := provisioningusecases.RegisterConnection(ctx, deps, register); err != nil {
		t.Fatalf("RegisterConnection() error = %v", err)
	}
	registered, ok := onlyEvent[*provisioningdomain.ProvisioningConnectionRegistered](t, recorder)
	if !ok || registered.TenantID != rows.ID("tenant-a") || registered.ApplicationID != rows.ID("app-1") || !registered.At.Equal(now) {
		t.Fatalf("registration event = %+v, want tenant-a/app-1 at %v", registered, now)
	}

	// 保存が拒否された登録は何も発行しない。
	if _, err := provisioningusecases.RegisterConnection(ctx, deps, register); err == nil {
		t.Fatal("RegisterConnection() duplicate: want error")
	}
	// 資格情報を渡さない更新はローテーションではない。
	maxAttempts := 5
	if _, err := provisioningusecases.UpdateConnection(ctx, deps, provisioningusecases.UpdateConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), MaxAttempts: &maxAttempts, Now: now,
	}); err != nil {
		t.Fatalf("UpdateConnection() without credential error = %v", err)
	}
	if got := recorder.types(); !slices.Equal(got, []string{"ProvisioningConnectionRegistered", "ProvisioningConnectionUpdated"}) {
		t.Fatalf("events after a refused registration and a settings update = %v, want the first registration and one update", got)
	}

	recorder.events = nil
	rotatedAt := now.Add(time.Hour)
	if _, err := provisioningusecases.UpdateConnection(ctx, deps, provisioningusecases.UpdateConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"),
		Credential: &provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok-2"},
		Now:        rotatedAt,
	}); err != nil {
		t.Fatalf("UpdateConnection() with credential error = %v", err)
	}
	saved, err := connRepo.Find(ctx, rows.ID("tenant-a"), rows.ID("app-1"))
	if err != nil || saved == nil {
		t.Fatalf("Find() = %v, %v", saved, err)
	}
	rotated, ok := onlyEvent[*provisioningdomain.ProvisioningCredentialRotated](t, recorder)
	if !ok || rotated.CredentialID != saved.Credential.CredentialID || rotated.ApplicationID != rows.ID("app-1") || !rotated.At.Equal(rotatedAt) {
		t.Fatalf("rotation event = %+v, want credential %q saved at %v", rotated, saved.Credential.CredentialID, rotatedAt)
	}
}

//spec:covers REQ-PROVISIONING-002: 設定の更新、無効化、有効化への復帰、削除が、保存の後にそれぞれの接続のイベントを発行し、資格情報だけの更新と拒否された操作は何も発行しないことを固定する。
func TestConnectionChangesEmitTheirEventAfterSaving(t *testing.T) {
	ctx := context.Background()
	deps, _, _ := newAdminDeps(t)
	now := time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)
	if _, err := provisioningusecases.RegisterConnection(ctx, deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        now,
	}); err != nil {
		t.Fatalf("RegisterConnection() error = %v", err)
	}
	recorder := &eventRecorder{}
	deps.Emit = recorder.emit
	update := func(in provisioningusecases.UpdateConnectionInput) []string {
		t.Helper()
		recorder.events = nil
		in.TenantID, in.ApplicationID, in.Now = rows.ID("tenant-a"), rows.ID("app-1"), now
		if _, err := provisioningusecases.UpdateConnection(ctx, deps, in); err != nil {
			t.Fatalf("UpdateConnection(%+v) error = %v", in, err)
		}
		return recorder.types()
	}
	disabled, active := provisioningdomain.ConnectionDisabled, provisioningdomain.ConnectionActive
	maxAttempts := 5

	if got := update(provisioningusecases.UpdateConnectionInput{MaxAttempts: &maxAttempts}); !slices.Equal(got, []string{"ProvisioningConnectionUpdated"}) {
		t.Fatalf("settings update events = %v, want [ProvisioningConnectionUpdated]", got)
	}
	updated, ok := onlyEvent[*provisioningdomain.ProvisioningConnectionUpdated](t, recorder)
	if !ok || updated.TenantID != rows.ID("tenant-a") || updated.ApplicationID != rows.ID("app-1") || !updated.At.Equal(now) {
		t.Fatalf("updated event = %+v, want tenant-a/app-1 at %v", updated, now)
	}
	if got := update(provisioningusecases.UpdateConnectionInput{
		Credential: &provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok-2"},
	}); !slices.Equal(got, []string{"ProvisioningCredentialRotated"}) {
		t.Fatalf("credential-only update events = %v, want [ProvisioningCredentialRotated]", got)
	}
	if got := update(provisioningusecases.UpdateConnectionInput{Status: &disabled}); !slices.Equal(got, []string{"ProvisioningConnectionDisabled"}) {
		t.Fatalf("disabling events = %v, want [ProvisioningConnectionDisabled]", got)
	}
	// すでに無効な接続を無効にし直しても、状態は変わらない。
	if got := update(provisioningusecases.UpdateConnectionInput{Status: &disabled}); len(got) != 0 {
		t.Fatalf("re-disabling events = %v, want none", got)
	}
	if got := update(provisioningusecases.UpdateConnectionInput{Status: &active}); !slices.Equal(got, []string{"ProvisioningConnectionUpdated"}) {
		t.Fatalf("re-enabling events = %v, want [ProvisioningConnectionUpdated]", got)
	}
	if got := update(provisioningusecases.UpdateConnectionInput{Status: &disabled, MaxAttempts: &maxAttempts}); !slices.Equal(got, []string{"ProvisioningConnectionUpdated", "ProvisioningConnectionDisabled"}) {
		t.Fatalf("disabling with a settings change events = %v, want Updated then Disabled", got)
	}

	recorder.events = nil
	if err := provisioningusecases.DeleteConnection(ctx, deps, rows.ID("tenant-a"), rows.ID("app-missing"), now); err == nil {
		t.Fatal("DeleteConnection() of a missing connection: want error")
	}
	if len(recorder.events) != 0 {
		t.Fatalf("events after a refused delete = %v, want none", recorder.types())
	}
	if err := provisioningusecases.DeleteConnection(ctx, deps, rows.ID("tenant-a"), rows.ID("app-1"), now); err != nil {
		t.Fatalf("DeleteConnection() error = %v", err)
	}
	deleted, ok := onlyEvent[*provisioningdomain.ProvisioningConnectionDeleted](t, recorder)
	if !ok || deleted.TenantID != rows.ID("tenant-a") || deleted.ApplicationID != rows.ID("app-1") {
		t.Fatalf("deleted event = %+v, want tenant-a/app-1", deleted)
	}
}

func TestResumeConnectionEmitsQuarantineClearedOnlyWhenItLiftsAQuarantine(t *testing.T) {
	ctx := context.Background()
	deps, connRepo, _ := newAdminDeps(t)
	recorder := &eventRecorder{}
	now := time.Date(2026, 9, 24, 9, 0, 0, 0, time.UTC)
	if _, err := provisioningusecases.RegisterConnection(ctx, deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        now,
	}); err != nil {
		t.Fatalf("RegisterConnection() error = %v", err)
	}
	deps.Emit = recorder.emit

	if _, err := provisioningusecases.ResumeConnection(ctx, deps, rows.ID("tenant-a"), rows.ID("app-1"), now); err == nil {
		t.Fatal("ResumeConnection() on a healthy connection: want error")
	}
	if len(recorder.events) != 0 {
		t.Fatalf("events after a refused resume = %v, want none", recorder.types())
	}

	conn, _ := connRepo.Find(ctx, rows.ID("tenant-a"), rows.ID("app-1"))
	if err := conn.Quarantine("too many failures", now); err != nil {
		t.Fatalf("Quarantine() error = %v", err)
	}
	if err := testing_connections.Put(ctx, connRepo, conn); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	resumedAt := now.Add(time.Hour)
	if _, err := provisioningusecases.ResumeConnection(ctx, deps, rows.ID("tenant-a"), rows.ID("app-1"), resumedAt); err != nil {
		t.Fatalf("ResumeConnection() error = %v", err)
	}
	saved, _ := connRepo.Find(ctx, rows.ID("tenant-a"), rows.ID("app-1"))
	cleared, ok := onlyEvent[*provisioningdomain.ProvisioningConnectionQuarantineCleared](t, recorder)
	if !ok || saved.Health != provisioningdomain.HealthOK || cleared.ApplicationID != rows.ID("app-1") || !cleared.At.Equal(resumedAt) {
		t.Fatalf("resume: health = %v, event = %+v; want ok and one QuarantineCleared for app-1 at %v", saved.Health, cleared, resumedAt)
	}
}

// onlyEvent は記録がちょうど 1 件で、その型が E であることを確かめて返す。
func onlyEvent[E spec.DomainEvent](t *testing.T, recorder *eventRecorder) (E, bool) {
	t.Helper()
	var zero E
	if len(recorder.events) != 1 {
		t.Errorf("events = %v, want exactly one", recorder.types())
		return zero, false
	}
	event, ok := recorder.events[0].(E)
	if !ok {
		t.Errorf("event = %T, want %T", recorder.events[0], zero)
	}
	return event, ok
}
