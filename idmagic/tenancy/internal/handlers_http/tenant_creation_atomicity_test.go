package handlers_http_test

import (
	"net/http"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
)

// 鍵の記録を書けず、作りかけのテナントを後から消すこともできない状態にする。
// テナントを先に確定して失敗の後に消す実装では、鍵のないテナントが残る。
//
//spec:covers REQ-TENANCY-025, REQ-SIGNINGKEYS-016: テナントの行と署名鍵の記録は一緒に確定し、鍵の記録を保存できなければ、取り消しの処理に頼らずテナントが残らない。同じ realm のやり直しは成功する。
func TestTenantIsCreatedTogetherWithItsSigningKeys(t *testing.T) {
	db := rows.EmptyDB(t)
	keys := signingkeys.Module{KeyStore: testing_keys.NewPostgresKeyStore(db)}
	s := newRulesServer(t, systemAdmin(), rulesOptions{keys: keys})
	request := map[string]string{"realm": "globex", "display_name": "Globex"}

	allowKeys := rows.RefuseWrites(t, db, "INSERT", "signing_keys")
	allowRemoval := rows.RefuseWrites(t, db, "DELETE", "tenants")
	response := s.send(t, http.MethodPost, tenantsPath, request)
	requireStatus(t, response, http.StatusServiceUnavailable)
	if tenant, err := s.tenants.FindByRealm(t.Context(), "globex"); err != nil || tenant != nil {
		t.Fatalf("鍵を記録できなかったテナント = %+v err=%v", tenant, err)
	}
	if created := s.eventsOfType("TenantCreated"); len(created) != 0 {
		t.Fatalf("TenantCreated = %d 件", len(created))
	}

	allowKeys()
	allowRemoval()
	requireStatus(t, s.send(t, http.MethodPost, tenantsPath, request), http.StatusCreated)
}
