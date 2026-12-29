// VaultKeyStore: HashiCorp Vault Transit secrets engine を使う本番用 KeyProvider。
//
// 秘密鍵マテリアルは Vault 外に出ない。署名は Vault の transit/sign へ委譲し、
// アプリは公開鍵 (JWKS 用) のミラーだけを保持する。tenant scope は ctx
// (tenantports.TenantID) から解決し、Vault の鍵名は prefix、tenantID、用途とスコープから作る。
package keys_vault

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	keysJOSE "github.com/ambi/idmagic/idmagic/signingkeys/internal/keys_jose"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"

	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type tenantKeys struct {
	keys   []*signingdomain.SigningKey
	active string
}

// TransitEngine は VaultKeyStore が必要とする Vault Transit の最小操作。
// 実装は HTTPTransitEngine、テストは fake で差し替える。
type TransitEngine interface {
	// EnsureKey は指定名の RSA-2048 署名鍵が無ければ作成する (冪等)。
	EnsureKey(ctx context.Context, name string) error
	// RotateKey は鍵バージョンを 1 つ進める。
	RotateKey(ctx context.Context, name string) error
	// LatestPublicKey は最新バージョンの公開鍵 (PKIX PEM) と version を返す。
	// 鍵がなければ ErrTransitKeyNotFound を包んだエラーを返す。
	LatestPublicKey(ctx context.Context, name string) (pubPEM string, version int, err error)
	// Sign は prehashed digest に、opts が選ぶ PSS または PKCS1 v1.5 で署名して raw signature を返す。
	Sign(ctx context.Context, name string, version int, digest []byte, opts crypto.SignerOpts) ([]byte, error)
	// Healthy は Vault が到達可能かを返す。
	Healthy(ctx context.Context) bool
}

// ErrTransitKeyNotFound は、Transit に指定名の鍵がないことを表す。
var ErrTransitKeyNotFound = errors.New("vault: transit key not found")

// vaultLoad は、Transit の鍵を読むときに鍵を作るか、バージョンを進めるかを選ぶ。
type vaultLoad int

const (
	// vaultReadExisting は作成済みの鍵だけを読む。鍵がなければ ErrNoActiveKey を返す。
	vaultReadExisting vaultLoad = iota
	// vaultProvision は鍵がなければ作ってから読む。
	vaultProvision
	// vaultAdvance は作成済みの鍵のバージョンを一つ進めてから読む。
	vaultAdvance
)

// VaultKeyStore は TransitEngine を背にした tenant-aware な KeyStore。
type VaultKeyStore struct {
	states   KeyStateStore
	engine   TransitEngine
	prefix   string
	mu       sync.RWMutex
	byTenant map[string]*tenantKeys
}

func NewVaultKeyStore(engine TransitEngine, keyNamePrefix string) *VaultKeyStore {
	return NewVaultKeyStoreWithState(engine, keyNamePrefix, NewMemoryKeyStateStore())
}

func NewVaultKeyStoreWithState(engine TransitEngine, keyNamePrefix string, states KeyStateStore) *VaultKeyStore {
	if keyNamePrefix == "" {
		keyNamePrefix = "idmagic-signing-"
	}
	return &VaultKeyStore{engine: engine, prefix: keyNamePrefix, byTenant: map[string]*tenantKeys{}, states: states}
}

func (s *VaultKeyStore) keyName(tenantID string, usage signingdomain.KeyUsage, scopeID string) string {
	return s.prefix + tenantID + "-" + string(usage) + "-" + scopeID
}

func vaultSetID(tenantID string, usage signingdomain.KeyUsage, scopeID string) string {
	return tenantID + "\x00" + string(usage) + "\x00" + scopeID
}

func (s *VaultKeyStore) GetActiveKey(ctx context.Context, now time.Time) (*signingdomain.SigningKey, error) {
	if usesStoredKeys(ctx) {
		return s.storedActive(ctx, now)
	}
	tenantID, usage, scopeID := tenantports.TenantID(ctx), signingports.KeyUsage(ctx), signingports.KeyScope(ctx)
	if key := s.cachedActive(tenantID, usage, scopeID); key != nil {
		return key, nil
	}
	// プロセスにまだ取り込んでいない集合は Vault の最新鍵を読む。鍵は作らない。
	return s.loadOrRotate(ctx, tenantID, usage, scopeID, vaultReadExisting, clock.Now(), 7*24*time.Hour)
}

func (s *VaultKeyStore) Provision(ctx context.Context, now time.Time) (*signingdomain.SigningKey, error) {
	if usesStoredKeys(ctx) {
		return s.provisionStored(ctx, now)
	}
	tenantID, usage, scopeID := tenantports.TenantID(ctx), signingports.KeyUsage(ctx), signingports.KeyScope(ctx)
	if key := s.cachedActive(tenantID, usage, scopeID); key != nil {
		return key, nil
	}
	// EnsureKey は Vault の既存の鍵を変えないので、別プロセスが作った鍵もそのまま取り込む。
	return s.loadOrRotate(ctx, tenantID, usage, scopeID, vaultProvision, now, 7*24*time.Hour)
}

func (s *VaultKeyStore) cachedActive(tenantID string, usage signingdomain.KeyUsage, scopeID string) *signingdomain.SigningKey {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tk := s.byTenant[vaultSetID(tenantID, usage, scopeID)]
	if tk == nil {
		return nil
	}
	for _, k := range tk.keys {
		if k.Kid == tk.active {
			return k
		}
	}
	return nil
}

func (s *VaultKeyStore) GetAllKeys(ctx context.Context) ([]*signingdomain.SigningKey, error) {
	if usesStoredKeys(ctx) {
		return s.storedKeys(ctx)
	}
	tenantID := tenantports.TenantID(ctx)
	usage := signingports.KeyUsage(ctx)
	scopeID := signingports.KeyScope(ctx)
	s.mu.RLock()
	defer s.mu.RUnlock()
	tk := s.byTenant[vaultSetID(tenantID, usage, scopeID)]
	if tk == nil {
		return []*signingdomain.SigningKey{}, nil
	}
	out := make([]*signingdomain.SigningKey, len(tk.keys))
	copy(out, tk.keys)
	return out, nil
}

func (s *VaultKeyStore) ListPublicKeys(ctx context.Context, now time.Time) ([]*signingdomain.SigningKey, error) {
	keys, err := s.GetAllKeys(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*signingdomain.SigningKey, 0, len(keys))
	for _, key := range keys {
		if key.ArchivedAt == nil && (key.ExpiresAt == nil || key.ExpiresAt.After(now)) {
			out = append(out, key)
		}
	}
	return out, nil
}

func (s *VaultKeyStore) FindByKID(ctx context.Context, kid string) (*signingdomain.SigningKey, error) {
	if usesStoredKeys(ctx) {
		keys, err := s.storedKeys(ctx)
		if err != nil {
			return nil, err
		}
		for _, key := range keys {
			if key.Kid == kid {
				return key, nil
			}
		}
		return nil, nil //nolint:nilnil // 存在しない鍵。
	}
	tenantID := tenantports.TenantID(ctx)
	usage := signingports.KeyUsage(ctx)
	scopeID := signingports.KeyScope(ctx)
	s.mu.RLock()
	defer s.mu.RUnlock()
	tk := s.byTenant[vaultSetID(tenantID, usage, scopeID)]
	if tk == nil {
		return nil, nil //nolint:nilnil // 契約: 見つからない場合は (nil, nil)。local / postgres と同一。
	}
	for _, k := range tk.keys {
		if k.Kid == kid {
			return k, nil
		}
	}
	return nil, nil //nolint:nilnil // 契約: 見つからない場合は (nil, nil)。
}

func (s *VaultKeyStore) KeyScopes(ctx context.Context) ([]string, error) {
	if usesStoredKeys(ctx) {
		return s.states.Scopes(ctx)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return setScopes(ctx, s.byTenant), nil
}

func (s *VaultKeyStore) Rotate(ctx context.Context, now time.Time, grace time.Duration) (*signingdomain.SigningKey, error) {
	if usesStoredKeys(ctx) {
		result, err := s.changeStoredKeys(ctx, "rotate", "", now, grace)
		return result.Next, err
	}
	// 作成済みの集合だけを回す。Vault の現在のバージョンを読んで鍵があることを確かめ、旧バージョンを検証用に残す。
	tenantID, usage, scopeID := tenantports.TenantID(ctx), signingports.KeyUsage(ctx), signingports.KeyScope(ctx)
	if _, err := s.loadOrRotate(ctx, tenantID, usage, scopeID, vaultReadExisting, now, grace); err != nil {
		return nil, err
	}
	return s.loadOrRotate(ctx, tenantID, usage, scopeID, vaultAdvance, now, grace)
}

func (s *VaultKeyStore) Disable(ctx context.Context, kid string) (*signingdomain.SigningKey, bool, error) {
	if usesStoredKeys(ctx) {
		return s.disableStoredKey(ctx, kid)
	}
	tenantID := tenantports.TenantID(ctx)
	usage := signingports.KeyUsage(ctx)
	scopeID := signingports.KeyScope(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	tk := s.byTenant[vaultSetID(tenantID, usage, scopeID)]
	if tk == nil {
		return nil, false, nil
	}
	for i, k := range tk.keys {
		if k.Kid != kid {
			continue
		}
		if tk.active == kid {
			return nil, false, signingdomain.ErrActiveSigningKeyCannotBeDisabled
		}
		if k.ArchivedAt != nil {
			return k, false, nil
		}
		at := clock.Now()
		snapshot := *k
		snapshot.ArchivedAt = &at
		tk.keys[i] = &snapshot
		return &snapshot, true, nil

	}
	return nil, false, nil
}

func (s *VaultKeyStore) ArchiveExpired(ctx context.Context, before time.Time) ([]*signingdomain.SigningKey, error) {
	if usesStoredKeys(ctx) {
		return s.archiveStoredKeys(ctx, before)
	}
	tenantID := tenantports.TenantID(ctx)
	usage := signingports.KeyUsage(ctx)
	scopeID := signingports.KeyScope(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	tk := s.byTenant[vaultSetID(tenantID, usage, scopeID)]
	if tk == nil {
		return nil, nil
	}
	archived := []*signingdomain.SigningKey{}
	for _, key := range tk.keys {
		if key.ArchivedAt == nil && key.ExpiresAt != nil && !key.ExpiresAt.After(before) {
			at := before.UTC()
			key.ArchivedAt = &at
			archived = append(archived, key)
		}
	}
	return archived, nil
}

func (s *VaultKeyStore) Provider() signingdomain.KeyProvider {
	return signingdomain.KeyProviderVaultTransit
}

func (s *VaultKeyStore) Healthy(ctx context.Context) bool {
	return s.engine.Healthy(ctx) && s.states.Healthy(ctx)
}

// loadOrRotate は Vault の鍵を用意し、最新公開鍵をミラーに取り込んで active にする。
// advance=true のときは新しいバージョンへ回転してから取り込む。
func (s *VaultKeyStore) loadOrRotate(ctx context.Context, tenantID string, usage signingdomain.KeyUsage, scopeID string, mode vaultLoad, now time.Time, grace time.Duration) (*signingdomain.SigningKey, error) {
	if now.IsZero() {
		now = clock.Now()
	}
	if grace < 0 {
		return nil, errors.New("signing key grace period must not be negative")
	}
	name := s.keyName(tenantID, usage, scopeID)
	switch mode {
	case vaultProvision:
		if err := s.engine.EnsureKey(ctx, name); err != nil {
			return nil, err
		}
	case vaultAdvance:
		if err := s.engine.RotateKey(ctx, name); err != nil {
			return nil, err
		}
	case vaultReadExisting:
	}
	pubPEM, version, err := s.engine.LatestPublicKey(ctx, name)
	if errors.Is(err, ErrTransitKeyNotFound) {
		return nil, signingdomain.ErrNoActiveKey
	}
	if err != nil {
		return nil, err
	}
	pub, err := parseRSAPublicKeyPEM(pubPEM)
	if err != nil {
		return nil, err
	}
	publicJWK := keysJOSE.PublicJWK(pub)
	kid, err := keysJOSE.Thumbprint(publicJWK)
	if err != nil {
		return nil, err
	}
	publicJWK["kid"] = kid
	publicJWK["alg"] = string(signingdomain.AlgorithmFor(usage))
	publicJWK["use"] = "sig"
	key := &signingdomain.SigningKey{
		TenantID:   tenantID,
		Kid:        kid,
		Alg:        signingdomain.AlgorithmFor(usage),
		Provider:   signingdomain.KeyProviderVaultTransit,
		Usage:      usage,
		ScopeID:    scopeID,
		PrivateKey: vaultSigner{engine: s.engine, name: name, version: version, pub: pub},
		PublicKey:  pub,
		PublicJWK:  publicJWK,
		Active:     true,
		CreatedAt:  now,
	}
	if usage == signingdomain.KeyUsageXMLFederationSigning {
		signer, ok := key.PrivateKey.(crypto.Signer)
		if !ok {
			return nil, errors.New("vault signing key does not implement crypto.Signer")
		}
		key.CertificateDER, err = keysJOSE.NewFederationCertificate(tenantID, kid, signer, now)
		if err != nil {
			return nil, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tk := s.byTenant[vaultSetID(tenantID, usage, scopeID)]
	if tk == nil {
		tk = &tenantKeys{}
		s.byTenant[vaultSetID(tenantID, usage, scopeID)] = tk
	}
	// 同一 kid が既に取り込まれていれば active にするだけ。
	for _, existing := range tk.keys {
		if existing.Kid == kid {
			tk.active = kid
			return existing, nil
		}
	}
	for _, k := range tk.keys {
		k.Active = false
		k.RetiredAt = &now
		expires := now.Add(grace)
		k.ExpiresAt = &expires
	}
	tk.keys = append(tk.keys, key)
	tk.active = kid
	return key, nil
}

// vaultSigner は crypto.Signer を実装し、署名を Vault transit へ委譲する。
type vaultSigner struct {
	engine  TransitEngine
	name    string
	version int
	pub     *rsa.PublicKey
}

func (s vaultSigner) Public() crypto.PublicKey { return s.pub }

func (s vaultSigner) Sign(_ io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	return s.engine.Sign(context.Background(), s.name, s.version, digest, opts)
}

func parseRSAPublicKeyPEM(pemStr string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, errors.New("vault public key is not PEM")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	rsaPub, ok := pub.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("vault public key is not RSA")
	}
	return rsaPub, nil
}
