package handlers_http_test

import (
	"context"
	"testing"
	"time"

	samldomain "github.com/ambi/idmagic/backend/saml/domain"
	samlmemory "github.com/ambi/idmagic/backend/saml/internal/db_memory"
	samltoken "github.com/ambi/idmagic/backend/shared/security/tokens_saml"
	"github.com/ambi/idmagic/backend/signingkeys"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// saveProvisionedProfile は、管理者によるプロファイルの作成と同じく、プロファイルの鍵の集合を
// 作ってからプロファイルを保存する (REQ-SIGNINGKEYS-016)。
func saveProvisionedProfile(t *testing.T, repo *samlmemory.SamlServiceProviderRepository, keys signingports.KeyStore, profile *samldomain.SamlIdentityProviderProfile) {
	t.Helper()
	ctx := samltoken.WithSignerScope(tenantports.WithTenantID(context.Background(), profile.TenantID), profile.ProfileID)
	if err := (signingkeys.Module{KeyStore: keys}).FederationSigner().Provision(ctx, time.Now().UTC()); err != nil {
		t.Fatalf("provision profile %s keys: %v", profile.ProfileID, err)
	}
	if err := repo.SaveIDPProfile(context.Background(), profile); err != nil {
		t.Fatal(err)
	}
}
