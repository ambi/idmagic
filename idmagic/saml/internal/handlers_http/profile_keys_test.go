package handlers_http_test

import (
	"context"
	"testing"
	"time"

	samlports "github.com/ambi/idmagic/idmagic/saml/ports"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	samltoken "github.com/ambi/idmagic/idmagic/shared/security/tokens_saml"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// saveProvisionedProfile は、管理者によるプロファイルの作成と同じく、プロファイルの鍵の集合を
// 作ってからプロファイルを保存する (REQ-SIGNINGKEYS-016)。
func saveProvisionedProfile(t *testing.T, repo samlports.SamlIdentityProviderProfileRepository, keys signingports.KeyStore, profile *samldomain.SamlIdentityProviderProfile) {
	t.Helper()
	ctx := samltoken.WithSignerScope(tenantports.WithTenantID(context.Background(), profile.TenantID), profile.ProfileID)
	if err := (signingkeys.Module{KeyStore: keys}).FederationSigner().Provision(ctx, time.Now().UTC()); err != nil {
		t.Fatalf("provision profile %s keys: %v", profile.ProfileID, err)
	}
	// 一つのテストが複数のサーバーを組み立てると、同じプロファイルをもう一度置こうとする。
	if saved, err := repo.FindIDPProfileByID(context.Background(), profile.TenantID, profile.ProfileID); err != nil || saved != nil {
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := repo.CreateIDPProfile(context.Background(), profile); err != nil {
		t.Fatal(err)
	}
}
