package db_postgres_test

import (
	"context"
	"strings"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauth2postgres "github.com/ambi/idmagic/idmagic/oauth2/internal/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// 記録の全体を payload に持つ保存先は、列の制約で守られない。保存の後に壊れた payload を、要求として返さない。
func TestPARStoreRejectsAStoredRequestThatBreaksItsInvariant(t *testing.T) {
	db := pgtest.Require(t)
	ctx := tenantports.WithTenant(context.Background(), seedTenant(t, db), "", "")
	store := &oauth2postgres.PARStore{Pool: db}
	now := pgtest.Now()
	rec := &oauthdomain.PARRecord{
		RequestURI: "urn:ietf:params:oauth:request_uri:" + newUUID(t), ClientID: "client",
		Parameters: map[string]string{"scope": "openid"}, IssuedAt: now, ExpiresAt: now.Add(time.Minute),
	}
	if err := store.Create(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Find(ctx, rec.RequestURI); err != nil || got == nil {
		t.Fatalf("壊す前の Find = (%+v, %v)", got, err)
	}
	if tag, err := db.Exec(ctx, `UPDATE oauth2_par_requests SET payload = jsonb_set(payload, '{client_id}', '""') WHERE request_uri = $1`, rec.RequestURI); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("payload を壊せない: %v, %v", tag, err)
	}
	if _, err := store.Find(ctx, rec.RequestURI); err == nil || !strings.Contains(err.Error(), "client_id") {
		t.Fatalf("Find = %v、client_id の違反のはず", err)
	}
	if _, err := store.Consume(ctx, rec.RequestURI, now); err == nil || !strings.Contains(err.Error(), "client_id") {
		t.Fatalf("Consume = %v、client_id の違反のはず", err)
	}
}
