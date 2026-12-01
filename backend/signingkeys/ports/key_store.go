package ports

import (
	"context"
	"time"

	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
)

type (
	keyUsageContextKey struct{}
	keyScopeContextKey struct{}
)

const DefaultKeyScope = "default"

// WithKeyUsage selects the isolated key lifecycle used by a caller.
// 用途を指定しない呼び出し元は、PS256 の Signing のライフサイクルを使う。
func WithKeyUsage(ctx context.Context, usage signingdomain.KeyUsage) context.Context {
	return context.WithValue(ctx, keyUsageContextKey{}, usage)
}

func KeyUsage(ctx context.Context) signingdomain.KeyUsage {
	if usage, ok := ctx.Value(keyUsageContextKey{}).(signingdomain.KeyUsage); ok && usage.Valid() {
		return usage
	}
	return signingdomain.KeyUsageSigning
}

// WithKeyScope selects an independent lifecycle within a tenant and usage.
func WithKeyScope(ctx context.Context, scopeID string) context.Context {
	if scopeID == "" {
		scopeID = DefaultKeyScope
	}
	return context.WithValue(ctx, keyScopeContextKey{}, scopeID)
}

func KeyScope(ctx context.Context) string {
	if scopeID, ok := ctx.Value(keyScopeContextKey{}).(string); ok && scopeID != "" {
		return scopeID
	}
	return DefaultKeyScope
}

// SigningKey は RSA を使い、通常の Signing は PS256、OIDC と ID-JAG の専用用途は RS256 とする。
// 公開鍵 JWK は JWKS 配布用。鍵はテナントに帰属する (TenantID)。
// VaultTransit provider では PrivateKey に crypto.Signer を保持し、署名を provider に委ねる。
// KeyStore はテナント帰属の署名鍵を扱う。tenant scope は ctx (tenantports.TenantID)
// から解決し、列挙・検索・回転・署名鍵選択はすべて ctx のテナントに閉じる。
type KeyStore interface {
	// Provision は ctx の用途とスコープの鍵の集合を始める。Active の鍵がなければ now に作り、
	// あればそれを返す。鍵を使う主体の作成だけが呼ぶ (REQ-SIGNINGKEYS-016)。
	Provision(ctx context.Context, now time.Time) (*signingdomain.SigningKey, error)
	// GetActiveKey は ctx の用途とスコープで有効な鍵を返す。鍵を作らず、なければ
	// signingdomain.ErrNoActiveKey を返す。
	GetActiveKey(ctx context.Context, now time.Time) (*signingdomain.SigningKey, error)
	GetAllKeys(ctx context.Context) ([]*signingdomain.SigningKey, error)
	ListPublicKeys(ctx context.Context, now time.Time) ([]*signingdomain.SigningKey, error)
	FindByKID(ctx context.Context, kid string) (*signingdomain.SigningKey, error)
	// KeyScopes は ctx のテナントと用途で鍵を持つスコープを返す。鍵を作らない。
	KeyScopes(ctx context.Context) ([]string, error)
	Rotate(ctx context.Context, now time.Time, grace time.Duration) (*signingdomain.SigningKey, error)
	ArchiveExpired(ctx context.Context, before time.Time) ([]*signingdomain.SigningKey, error)
	// Disable は鍵素材を保持して公開から除く。bool は排他下で Archived へ遷移したかを返す。
	Disable(ctx context.Context, kid string) (*signingdomain.SigningKey, bool, error)
	// Provider はこの KeyStore の KeyProvider を返す (ヘルス表示用)。
	Provider() signingdomain.KeyProvider
	// Healthy は ctx テナントの provider が到達可能かを返す。false のとき
	// fail-closed で新規署名を止める。
	Healthy(ctx context.Context) bool
}

// DueKeyRotator is an optional atomic compare-and-rotate capability used by
// externally scheduled batches. Implementations re-evaluate cadence inside
// their tenant-scoped serialization boundary.
type DueKeyRotator interface {
	RotateIfDue(ctx context.Context, now time.Time, cadence, grace time.Duration) (*signingdomain.SigningKey, error)
}

// FederationKeyStore は、XML 鍵の公開と署名への選択を別々に確定する。
type FederationKeyStore interface {
	Prepare(ctx context.Context, now time.Time) (signingdomain.RotationResult, error)
	Activate(ctx context.Context, kid string, now time.Time, grace time.Duration) (signingdomain.RotationResult, error)
}
