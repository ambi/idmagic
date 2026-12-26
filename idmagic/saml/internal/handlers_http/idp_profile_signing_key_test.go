package handlers_http_test

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	samlmemory "github.com/ambi/idmagic/idmagic/saml/internal/db_memory"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// プロファイルの作成が鍵の集合を始めることを、作成時の鍵とメタデータの証明書の一致で観測する。
// メタデータの取得が鍵を作る実装では、作成の直後に集合が空で、取得の後に別の鍵ができる。
//
//spec:covers REQ-SAML-004, REQ-SIGNINGKEYS-016: 管理者が作った追加の IdP プロファイルは、最初の署名の前から作成時に作った鍵の証明書をメタデータに公開し、鍵を作れなければ 503 key_store_unavailable で拒否してプロファイルを作らない。
func TestIDPProfileCreationProvisionsItsSigningKey(t *testing.T) {
	t.Run("created profile publishes the key made at creation", func(t *testing.T) {
		keyStore, err := testing_keys.NewDefaultTenantKeyStore()
		if err != nil {
			t.Fatal(err)
		}
		e := newAdminServerWithKeys(t, samlmemory.NewSamlServiceProviderRepository(), keyStore)
		created := createIDPProfile(t, e, "Partner", samldomain.IDPProfileModeDedicated)

		profileKeys := signingports.WithKeyScope(signingports.WithKeyUsage(
			tenantports.WithTenantID(context.Background(), tenancydomain.DefaultTenantID),
			signingdomain.KeyUsageXMLFederationSigning), created.Profile.ProfileID)
		key, err := keyStore.GetActiveKey(profileKeys, time.Now().UTC())
		if err != nil {
			t.Fatalf("profile key right after creation: %v", err)
		}
		metadata := get(e, "/saml/idp/"+created.Profile.ProfileID+"/metadata")
		if metadata.Code != http.StatusOK || !strings.Contains(metadata.Body.String(), base64.StdEncoding.EncodeToString(key.CertificateDER)) {
			t.Fatalf("metadata status=%d, want the certificate of the key made at creation", metadata.Code)
		}
		if all, err := keyStore.GetAllKeys(profileKeys); err != nil || len(all) != 1 {
			t.Fatalf("profile keys after reading metadata = %d err=%v, want only the key made at creation", len(all), err)
		}
	})

	t.Run("provider failure leaves no profile", func(t *testing.T) {
		keyStore, err := testing_keys.NewDefaultTenantKeyStore()
		if err != nil {
			t.Fatal(err)
		}
		e := newAdminServerWithKeys(t, samlmemory.NewSamlServiceProviderRepository(), failingProvision{KeyStore: keyStore})
		samlContractProblem(t, doAdminJSON(e, http.MethodPost, "/api/admin/v1/saml/idp-profiles", `{"name":"Partner","mode":"shared"}`),
			http.StatusServiceUnavailable, "key_store_unavailable")
		profiles := samlContractJSON(t, get(e, "/api/admin/v1/saml/idp-profiles"), http.StatusOK)["profiles"].([]any)
		if len(profiles) != 1 {
			t.Fatalf("profiles after the refused creation = %v, want only the default profile", profiles)
		}
	})
}

// failingProvision は鍵の提供元が鍵を作れない状態を表す。作成済みの鍵の読み取りはそのまま通す。
type failingProvision struct{ signingports.KeyStore }

func (failingProvision) Provision(context.Context, time.Time) (*signingdomain.SigningKey, error) {
	return nil, errors.New("key provider unavailable")
}
