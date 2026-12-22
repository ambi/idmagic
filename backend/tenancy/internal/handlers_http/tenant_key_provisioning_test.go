package handlers_http_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/signingkeys"
	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// テナントの作成が、テナントを残す前に四つの用途の鍵の集合を作ることを、公開の JWKS と XML の
// 証明書で観測する。鍵を作れないときは 503 で拒否し、テナントもイベントも残さない。
// 対照の成功側がないと、鍵をまったく作らない実装でも拒否側だけは緑になる。
//
//spec:covers REQ-TENANCY-025, REQ-SIGNINGKEYS-016: System 管理者が作ったテナントは作成の直後から JWKS と XML の証明書を公開し、鍵の提供元が鍵を作れなければ 503 key_store_unavailable で拒否してテナントを作らない。
func TestTenantCreationProvisionsSigningKeysBeforeSaving(t *testing.T) {
	t.Run("created tenant publishes its keys before any signature", func(t *testing.T) {
		keys := signingkeys.NewMemoryModule()
		s := newRulesServer(t, systemAdmin(), rulesOptions{keys: keys})

		response := s.send(t, http.MethodPost, tenantsPath, map[string]string{"realm": "globex", "display_name": "Globex"})
		requireStatus(t, response, http.StatusCreated)
		tenantID, _ := decodeJSON(t, response)["id"].(string)
		ctx := tenantports.WithTenantID(context.Background(), tenantID)

		want := map[string]bool{}
		for _, usage := range []signingdomain.KeyUsage{signingdomain.KeyUsageSigning, signingdomain.KeyUsageOIDCSigning, signingdomain.KeyUsageIdJagSigning} {
			key, err := keys.KeyStore.GetActiveKey(signingports.WithKeyUsage(ctx, usage), time.Now().UTC())
			if err != nil {
				t.Fatalf("%s key after creation: %v", usage, err)
			}
			want[key.Kid] = true
		}
		jwks := s.get(t, "/realms/globex/jwks")
		requireStatus(t, jwks, http.StatusOK)
		var body struct {
			Keys []struct {
				Kid string `json:"kid"`
			} `json:"keys"`
		}
		if err := json.Unmarshal(jwks.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Keys) != len(want) {
			t.Fatalf("jwks = %s, want the %d keys created with the tenant", jwks.Body.String(), len(want))
		}
		for _, key := range body.Keys {
			if !want[key.Kid] {
				t.Fatalf("jwks kid %q is not a key created with the tenant", key.Kid)
			}
		}
		if certificates, err := keys.FederationSigner().Certificates(ctx, time.Now().UTC()); err != nil || len(certificates) != 1 {
			t.Fatalf("XML certificates after creation = %d err=%v, want one", len(certificates), err)
		}
	})

	t.Run("provider failure leaves no tenant", func(t *testing.T) {
		store, err := testing_keys.NewInMemoryKeyStore()
		if err != nil {
			t.Fatal(err)
		}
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

func (failingProvision) Provision(context.Context, time.Time) (*signingdomain.SigningKey, error) {
	return nil, errors.New("key provider unavailable")
}
