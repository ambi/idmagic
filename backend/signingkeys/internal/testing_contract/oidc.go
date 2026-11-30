package testing_contract

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"slices"
	"testing"
	"time"

	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// RunOIDC は、提供元の違いによらず RS256 の方式と用途、保存と公開の猶予を検査する。
//
//spec:covers REQ-SIGNINGKEYS-015: OIDC の鍵は PS256 と ID-JAG から分離し、読み戻しとローテーションを越えて方式と公開の猶予を保つこと。
func RunOIDC(t *testing.T, newFixture func(*testing.T) Fixture) {
	t.Helper()
	f := newFixture(t)
	ctx := signingports.WithKeyUsage(f.Context, signingdomain.KeyUsage("oidc_signing"))
	now := time.Now().UTC().Truncate(time.Microsecond)
	key, err := f.Store.GetActiveKey(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if key.Alg != "RS256" || key.Usage != "oidc_signing" || key.PublicJWK["alg"] != "RS256" {
		t.Fatalf("OIDC key metadata: alg=%s usage=%s jwk=%v", key.Alg, key.Usage, key.PublicJWK)
	}
	otherTenant := tenantports.WithTenantID(ctx, "9a48a57a-0819-4148-88a3-8743eaf5dbb8")
	if found, err := f.Store.FindByKID(otherTenant, key.Kid); err != nil || found != nil {
		t.Fatalf("OIDC key found in another tenant: %+v err=%v", found, err)
	}
	if keys, err := f.Store.ListPublicKeys(otherTenant, now); err != nil || len(keys) != 0 {
		t.Fatalf("OIDC keys published in another tenant: %+v err=%v", keys, err)
	}
	for _, usage := range []signingdomain.KeyUsage{signingdomain.KeyUsageSigning, signingdomain.KeyUsageIdJagSigning} {
		otherCtx := signingports.WithKeyUsage(f.Context, usage)
		other, err := f.Store.GetActiveKey(otherCtx, now)
		if err != nil || other.Kid == key.Kid {
			t.Fatalf("key reused across usages: %v err=%v", other, err)
		}
		if found, err := f.Store.FindByKID(otherCtx, key.Kid); err != nil || found != nil {
			t.Fatalf("OIDC key found in %s: %+v err=%v", usage, found, err)
		}
	}
	stored, err := f.Store.FindByKID(ctx, key.Kid)
	if err != nil || stored == nil || stored.Alg != "RS256" || stored.PublicJWK["alg"] != "RS256" {
		t.Fatalf("stored OIDC key: %+v err=%v", stored, err)
	}
	digest := sha256.Sum256([]byte("OIDC signing key contract"))
	signer, ok := stored.PrivateKey.(crypto.Signer)
	if !ok {
		t.Fatal("OIDC key has no signer")
	}
	sig, err := signer.Sign(rand.Reader, digest[:], crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	public, ok := stored.PublicKey.(*rsa.PublicKey)
	if !ok {
		t.Fatal("OIDC key is not RSA")
	}
	if err := rsa.VerifyPKCS1v15(public, crypto.SHA256, digest[:], sig); err != nil {
		t.Fatalf("RS256 signature from stored key: %v", err)
	}
	next, err := f.Store.Rotate(ctx, now.Add(time.Hour), time.Hour)
	if err != nil || next.Kid == key.Kid || next.Alg != "RS256" {
		t.Fatalf("rotated OIDC key: %+v err=%v", next, err)
	}
	publicKeys, err := f.Store.ListPublicKeys(ctx, now.Add(90*time.Minute))
	if err != nil || len(publicKeys) != 2 {
		t.Fatalf("overlap keys: %+v err=%v", publicKeys, err)
	}
	publicKeys, err = f.Store.ListPublicKeys(ctx, now.Add(2*time.Hour))
	if err != nil || len(publicKeys) != 1 || publicKeys[0].Kid != next.Kid {
		t.Fatalf("keys at grace boundary: %+v err=%v", publicKeys, err)
	}
	all, err := f.Store.GetAllKeys(ctx)
	if err != nil || !slices.ContainsFunc(all, func(k *signingdomain.SigningKey) bool { return k.Kid == key.Kid && k.Alg == "RS256" }) {
		t.Fatalf("stored old OIDC key: %+v err=%v", all, err)
	}
}
