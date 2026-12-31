package handlers_http_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/signingkeys"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// テナントの作成が、テナントを残す前に四つの用途の鍵の集合を作ることを、SigningKeys の鍵ストアと
// XML の証明書で観測する。鍵を作れないときは 503 で拒否し、テナントもイベントも残さない。
// 対照の成功側がないと、鍵をまったく作らない実装でも拒否側だけは緑になる。
// 作った鍵を OAuth2 の JWKS が公開することは、組み立て地点のテストが確かめる。
//
//spec:covers REQ-TENANCY-025, REQ-SIGNINGKEYS-016: System 管理者が作ったテナントは作成の直後から署名鍵と XML の証明書を持ち、鍵の提供元が鍵を作れなければ 503 key_store_unavailable で拒否してテナントを作らない。
func TestTenantCreationProvisionsSigningKeysBeforeSaving(t *testing.T) {
	t.Run("created tenant has its keys before any signature", func(t *testing.T) {
		keys := postgresSigningKeys(t)
		s := newRulesServer(t, systemAdmin(), rulesOptions{keys: keys})

		response := s.send(t, http.MethodPost, tenantsPath, map[string]string{"realm": "globex", "display_name": "Globex"})
		requireStatus(t, response, http.StatusCreated)
		tenantID, _ := decodeJSON(t, response)["id"].(string)
		ctx := tenantports.WithTenantID(context.Background(), tenantID)

		for _, usage := range []signingdomain.KeyUsage{signingdomain.KeyUsageSigning, signingdomain.KeyUsageOIDCSigning, signingdomain.KeyUsageIdJagSigning, signingdomain.KeyUsageSsfSigning} {
			if _, err := keys.KeyStore.GetActiveKey(signingports.WithKeyUsage(ctx, usage), time.Now().UTC()); err != nil {
				t.Fatalf("%s key after creation: %v", usage, err)
			}
		}
		if certificates, err := keys.FederationSigner().Certificates(ctx, time.Now().UTC()); err != nil || len(certificates) != 1 {
			t.Fatalf("XML certificates after creation = %d err=%v, want one", len(certificates), err)
		}
	})

	t.Run("provider failure leaves no tenant", func(t *testing.T) {
		store := testing_keys.NewPostgresKeyStore(rows.EmptyDB(t))
		s := newRulesServer(t, systemAdmin(), rulesOptions{keys: signingkeys.Module{KeyStore: failingProvision{KeyStore: store}}})

		response := s.send(t, http.MethodPost, tenantsPath, map[string]string{"realm": "globex", "display_name": "Globex"})
		requireStatus(t, response, http.StatusServiceUnavailable)
		if code := decodeJSON(t, response)["type"]; code != "urn:idmagic:error:key_store_unavailable" {
			t.Fatalf("problem type = %v, want key_store_unavailable", code)
		}
		if tenant, err := s.tenants.FindByRealm(context.Background(), "globex"); err != nil || tenant != nil {
			t.Fatalf("tenant after the refused creation = %+v err=%v, want none", tenant, err)
		}
		if created := s.eventsOfType("TenantCreated"); len(created) != 0 {
			t.Fatalf("TenantCreated events = %d, want none", len(created))
		}
	})
}

// failingProvision は鍵の提供元が鍵を作れない状態を表す。作成済みの鍵の読み取りはそのまま通す。
type failingProvision struct{ signingports.KeyStore }

func (failingProvision) PrepareProvision(context.Context, time.Time) (func(context.Context, pgx.Tx) error, error) {
	return nil, errors.New("key provider unavailable")
}
