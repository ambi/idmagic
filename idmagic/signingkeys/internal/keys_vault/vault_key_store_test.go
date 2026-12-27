package keys_vault_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"

	"github.com/ambi/idmagic/idmagic/signingkeys"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"

	adaptercrypto "github.com/ambi/idmagic/idmagic/signingkeys/internal/keys_vault"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func tenantCtx() context.Context {
	return tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: "tenant-a"}, "", "")
}

// fakeTransit は Vault Transit を in-memory の RSA 鍵で模擬する。
// 秘密鍵は fake の内側 (= Vault 相当) に留まり、Sign 経由でのみ使う。
type fakeTransit struct {
	mu       sync.Mutex
	keys     map[string][]*rsa.PrivateKey // name -> versions (1-indexed)
	healthy  bool
	signCall int
	newKey   func() (*rsa.PrivateKey, error)
}

func newFakeTransit() *fakeTransit {
	return &fakeTransit{keys: map[string][]*rsa.PrivateKey{}, healthy: true, newKey: testing_keys.Source()}
}

func (f *fakeTransit) EnsureKey(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.keys[name]) == 0 {
		priv, err := f.newKey()
		if err != nil {
			return err
		}
		f.keys[name] = []*rsa.PrivateKey{priv}
	}
	return nil
}

func (f *fakeTransit) RotateKey(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	priv, err := f.newKey()
	if err != nil {
		return err
	}
	f.keys[name] = append(f.keys[name], priv)
	return nil
}

func (f *fakeTransit) LatestPublicKey(_ context.Context, name string) (string, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	versions := f.keys[name]
	if len(versions) == 0 {
		return "", 0, adaptercrypto.ErrTransitKeyNotFound
	}
	version := len(versions)
	der, err := x509.MarshalPKIXPublicKey(&versions[version-1].PublicKey)
	if err != nil {
		return "", 0, err
	}
	pemStr := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	return pemStr, version, nil
}

func (f *fakeTransit) Sign(_ context.Context, name string, version int, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.signCall++
	versions := f.keys[name]
	if version < 1 || version > len(versions) {
		return nil, errors.New("bad version")
	}
	if pss, ok := opts.(*rsa.PSSOptions); ok {
		return rsa.SignPSS(rand.Reader, versions[version-1], crypto.SHA256, digest, pss)
	}
	return rsa.SignPKCS1v15(rand.Reader, versions[version-1], crypto.SHA256, digest)
}

func TestVaultKeyStoreSeparatesXMLFederationUsage(t *testing.T) {
	engine := newFakeTransit()
	ks := adaptercrypto.NewVaultKeyStore(engine, "idmagic-signing-")
	ctx := tenantCtx()
	jwtKey, err := ks.Provision(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	xmlKey, err := ks.Provision(signingports.WithKeyUsage(ctx, signingdomain.KeyUsageXMLFederationSigning), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if jwtKey.Kid == xmlKey.Kid || len(xmlKey.CertificateDER) == 0 {
		t.Fatalf("JWT/XML separation failed: jwt=%s xml=%s cert=%d", jwtKey.Kid, xmlKey.Kid, len(xmlKey.CertificateDER))
	}
}

// API プロセスの再起動は、同じ Vault を背にした鍵ストアを作り直すことで表す。
// 取り込み済みの公開鍵はプロセスの中にしか無いので、作り直した鍵ストアは Vault から
// 同じ鍵を読み直すしかない。フィンガープリントは、SAML と WS-Federation のメタデータが
// 公開する証明書の集合（KeyStoreSignerProvider.Certificates）から取る。
//
//spec:covers EX-SIGNINGKEYS-007-01: Vault プロバイダーで作成済みのテナントの XmlFederationSigning 鍵について、鍵ストアを作り直した後もメタデータが公開する有効な証明書の SHA-256 フィンガープリントが再起動前と一致する。
func TestVaultXMLFederationCertificateIsStableAcrossStoreRestart(t *testing.T) {
	engine := newFakeTransit()
	ctx := tenantCtx()
	fingerprints := func(store *adaptercrypto.VaultKeyStore) [][32]byte {
		t.Helper()
		// 起動時の default テナントの確認と同じく、各プロセスはまず鍵の集合を作る（作成済みなら Vault の鍵を使う）。
		signer := signingkeys.Module{KeyStore: store}.FederationSigner()
		if err := signer.Provision(ctx, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
		certificates, err := signer.Certificates(ctx, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		out := make([][32]byte, 0, len(certificates))
		for _, certificate := range certificates {
			out = append(out, sha256.Sum256(certificate.Raw))
		}
		return out
	}
	before := fingerprints(adaptercrypto.NewVaultKeyStore(engine, "idmagic-signing-"))
	after := fingerprints(adaptercrypto.NewVaultKeyStore(engine, "idmagic-signing-"))
	if len(before) != 1 || len(after) != 1 || before[0] != after[0] {
		t.Fatalf("published fingerprints before=%x after=%x, want the same single certificate", before, after)
	}
}

func (f *fakeTransit) Healthy(context.Context) bool { return f.healthy }

func TestVaultKeyStoreSignsViaEngineAndVerifies(t *testing.T) {
	engine := newFakeTransit()
	ks := adaptercrypto.NewVaultKeyStore(engine, "idmagic-signing-")
	ctx := tenantCtx()

	key, err := ks.Provision(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if key.Provider != signingdomain.KeyProviderVaultTransit {
		t.Fatalf("provider=%s want VaultTransit", key.Provider)
	}
	// 秘密鍵はアプリ側に無い (Vault 内)。crypto.Signer 経由で署名を委譲する。
	signer, ok := key.PrivateKey.(crypto.Signer)
	if !ok {
		t.Fatal("vault key must expose a crypto.Signer")
	}
	digest := make([]byte, 32)
	sig, err := signer.Sign(rand.Reader, digest, &rsa.PSSOptions{Hash: crypto.SHA256, SaltLength: rsa.PSSSaltLengthEqualsHash})
	if err != nil {
		t.Fatal(err)
	}
	pub, ok := key.PublicKey.(*rsa.PublicKey)
	if !ok {
		t.Fatal("public key must be RSA")
	}
	if err := rsa.VerifyPSS(pub, crypto.SHA256, digest, sig, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash}); err != nil {
		t.Fatalf("signature from vault engine must verify: %v", err)
	}
	if engine.signCall == 0 {
		t.Fatal("signing must be delegated to the engine")
	}
}

func TestVaultKeyStoreRotateAdvancesVersion(t *testing.T) {
	engine := newFakeTransit()
	ks := adaptercrypto.NewVaultKeyStore(engine, "idmagic-signing-")
	ctx := tenantCtx()

	first, err := ks.Provision(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	second, err := ks.Rotate(ctx, time.Now().UTC(), 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if first.Kid == second.Kid {
		t.Fatal("rotate must produce a new kid backed by a new vault version")
	}
	keys, err := ks.GetAllKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 {
		t.Fatalf("both versions must remain in JWKS, got %d", len(keys))
	}
}

func TestVaultKeyStoreFailClosedWhenEngineDown(t *testing.T) {
	engine := newFakeTransit()
	ks := adaptercrypto.NewVaultKeyStore(engine, "idmagic-signing-")
	ctx := tenantCtx()
	engine.healthy = false
	if ks.Healthy(ctx) {
		t.Fatal("key store must report unhealthy when the engine is down")
	}
}

// Vault が鍵の回転を拒否したとき、ローテーションは失敗し、回転前の鍵を新しい鍵として返さない。
// 鍵の読み取りは Vault から取った記録の本文を返し、回転だけを 403 で拒否する。
//
//spec:covers REQ-SIGNINGKEYS-001: 管理者が署名鍵をローテーションしたとき、新しい鍵を Active にする。提供元が回転を拒否した場合は、それまでの鍵を新しい鍵として返さない。
func TestVaultKeyStore_RotateFailsWhenVaultDeniesRotation(t *testing.T) {
	readKey := vaultRecording(t).Exchange(t, "read-key-v1").Response
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/rotate") {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"errors":["1 error occurred:\n\t* permission denied\n\n"]}`)
			return
		}
		_, _ = w.Write(readKey.Body)
	}))
	defer server.Close()
	store := adaptercrypto.NewVaultKeyStore(adaptercrypto.NewHTTPTransitEngine(server.URL, recordedToken, ""), "")
	ctx := tenantCtx()
	before, err := store.Provision(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := store.Rotate(ctx, time.Now().UTC(), 7*24*time.Hour)
	if err == nil {
		t.Fatalf("Rotate() = %s, want an error when Vault denies the rotation", rotated.Kid)
	}
	active, err := store.GetActiveKey(ctx, time.Now().UTC())
	if err != nil || active.Kid != before.Kid {
		t.Fatalf("active key after the denied rotation = %v, %v; want %s", active, err, before.Kid)
	}
}
