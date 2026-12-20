package managed

import (
	"testing"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	"github.com/ambi/idmagic/backend/upstreamoauth"
	upstreamoauthdomain "github.com/ambi/idmagic/backend/upstreamoauth/internal/domain"
)

//spec:covers REQ-UPSTREAMOAUTH-017: マネージド型の利用者の削除を接続の保存へ反映する。
func TestUserDeletedRemovesOnlyTheOwnersConnections(t *testing.T) {
	m := upstreamoauth.NewMemoryModule()
	now := time.Now().UTC()
	for _, user := range []string{"alice", "bob"} {
		if err := m.Connections.SaveLinked(t.Context(), &upstreamoauthdomain.Connection{ID: user, TenantID: "tenant", ConnectorID: "connector", UserID: user, Status: upstreamoauthdomain.ConnectionActive, AccessToken: "secret", UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	change, ok := IdentityChange(&idmdomain.UserDeleted{TenantID: "tenant", TargetUserID: "alice", At: now.Add(time.Second)})
	if !ok {
		t.Fatal("missing deletion mapping")
	}
	if err := ApplyUserChange(t.Context(), m, change); err != nil {
		t.Fatal(err)
	}
	deleted, err := m.Connections.Find(t.Context(), "tenant", "connector", "alice")
	if err != nil || deleted != nil {
		t.Fatalf("deleted connection remains: %v", err)
	}
	other, err := m.Connections.Find(t.Context(), "tenant", "connector", "bob")
	if err != nil || other == nil {
		t.Fatalf("another user's connection was deleted: %v", err)
	}
}
