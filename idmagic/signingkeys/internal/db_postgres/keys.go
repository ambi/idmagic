package db_postgres

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"time"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	sharedpostgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	signingcrypto "github.com/ambi/idmagic/idmagic/signingkeys/internal/keys_jose"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// KeyStore (OAuth2: 署名鍵)。tenant scope は ctx (tenantports.TenantID) から解決する。
// 秘密鍵マテリアルを app DB に置く dev/test 用の provider。本番は VaultTransit を使う。
type KeyStore struct {
	Pool   sharedpostgres.DB
	newKey func() (*rsa.PrivateKey, error)
}

func NewKeyStore(_ context.Context, pool sharedpostgres.DB) (*KeyStore, error) {
	return NewKeyStoreWithKeySource(pool, signingcrypto.GenerateRSAKey), nil
}

func NewKeyStoreWithKeySource(pool sharedpostgres.DB, source func() (*rsa.PrivateKey, error)) *KeyStore {
	return &KeyStore{Pool: pool, newKey: source}
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func timeToPg(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func (s *KeyStore) Provision(ctx context.Context, now time.Time) (*signingdomain.SigningKey, error) {
	// 起動のたびに呼ばれるので、作成済みの集合では RSA の鍵を生成しない。
	// 同時に始めた相手が先に作ったときは、rotateForTenant がロックの中で確かめ直す。
	if active, err := s.GetActiveKey(ctx, now); !errors.Is(err, signingdomain.ErrNoActiveKey) {
		return active, err
	}
	return s.rotateForTenant(ctx, tenantports.TenantID(ctx), now, 7*24*time.Hour, nil, true)
}

// PrepareProvision は、時間のかかる RSA の鍵の生成を先に済ませ、ctx の集合を tx で始める操作を返す。
// 返す操作には、同じテナントと用途とスコープの ctx を渡す。
func (s *KeyStore) PrepareProvision(_ context.Context, now time.Time) (func(context.Context, pgx.Tx) error, error) {
	material, err := s.newKey()
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, tx pgx.Tx) error {
		bound := NewKeyStoreWithKeySource(sharedpostgres.BindTransaction(tx), func() (*rsa.PrivateKey, error) { return material, nil })
		_, err := bound.Provision(ctx, now)
		return err
	}, nil
}

func (s *KeyStore) GetActiveKey(ctx context.Context, _ time.Time) (*signingdomain.SigningKey, error) {
	tenantID := tenantports.TenantID(ctx)
	usage := signingports.KeyUsage(ctx)
	scopeID := signingports.KeyScope(ctx)

	row, err := New(s.Pool).GetActiveKey(ctx, GetActiveKeyParams{
		TenantID: tenantID,
		KeyUsage: string(usage),
		ScopeID:  scopeID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, signingdomain.ErrNoActiveKey
	}
	if err != nil {
		return nil, err
	}

	var publicJWK, privateJWK map[string]any
	if err := json.Unmarshal(row.PublicJwk, &publicJWK); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.PrivateJwk, &privateJWK); err != nil {
		return nil, err
	}
	pub, priv, err := signingcrypto.ImportRSAJWK(publicJWK, privateJWK)
	if err != nil {
		return nil, err
	}

	return &signingdomain.SigningKey{
		Kid:            row.Kid,
		TenantID:       row.TenantID,
		Alg:            signingdomain.SignatureAlgorithm(row.Alg),
		Provider:       signingdomain.KeyProvider(row.Provider),
		Usage:          signingdomain.KeyUsage(row.KeyUsage),
		ScopeID:        row.ScopeID,
		PublicJWK:      publicJWK,
		PublicKey:      pub,
		PrivateKey:     priv,
		CertificateDER: row.CertificateDer, Active: row.Active, Prepared: row.Prepared, CreatedAt: row.CreatedAt,
		RetiredAt:  timePtr(row.RetiredAt),
		ExpiresAt:  timePtr(row.ExpiresAt),
		ArchivedAt: timePtr(row.ArchivedAt),
	}, nil
}

func (s *KeyStore) GetAllKeys(ctx context.Context) ([]*signingdomain.SigningKey, error) {
	return loadKeySet(ctx, New(s.Pool))
}

func loadKeySet(ctx context.Context, q *Queries) ([]*signingdomain.SigningKey, error) {
	tenantID := tenantports.TenantID(ctx)
	usage := signingports.KeyUsage(ctx)
	scopeID := signingports.KeyScope(ctx)
	rows, err := q.GetAllKeys(ctx, GetAllKeysParams{
		TenantID: tenantID,
		KeyUsage: string(usage),
		ScopeID:  scopeID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*signingdomain.SigningKey, 0, len(rows))
	for _, row := range rows {
		var publicJWK, privateJWK map[string]any
		if err := json.Unmarshal(row.PublicJwk, &publicJWK); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(row.PrivateJwk, &privateJWK); err != nil {
			return nil, err
		}
		pub, priv, err := signingcrypto.ImportRSAJWK(publicJWK, privateJWK)
		if err != nil {
			return nil, err
		}
		out = append(out, &signingdomain.SigningKey{
			Kid:            row.Kid,
			TenantID:       row.TenantID,
			Alg:            signingdomain.SignatureAlgorithm(row.Alg),
			Provider:       signingdomain.KeyProvider(row.Provider),
			Usage:          signingdomain.KeyUsage(row.KeyUsage),
			ScopeID:        row.ScopeID,
			PublicJWK:      publicJWK,
			PublicKey:      pub,
			PrivateKey:     priv,
			CertificateDER: row.CertificateDer, Active: row.Active, Prepared: row.Prepared, CreatedAt: row.CreatedAt,
			RetiredAt:  timePtr(row.RetiredAt),
			ExpiresAt:  timePtr(row.ExpiresAt),
			ArchivedAt: timePtr(row.ArchivedAt),
		})
	}
	return out, nil
}

func (s *KeyStore) ListPublicKeys(ctx context.Context, now time.Time) ([]*signingdomain.SigningKey, error) {
	tenantID := tenantports.TenantID(ctx)
	usage := signingports.KeyUsage(ctx)
	scopeID := signingports.KeyScope(ctx)

	expiresAt := now
	rows, err := New(s.Pool).ListPublicKeys(ctx, ListPublicKeysParams{
		TenantID:  tenantID,
		KeyUsage:  string(usage),
		ScopeID:   scopeID,
		ExpiresAt: timeToPg(&expiresAt),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*signingdomain.SigningKey, 0, len(rows))
	for _, row := range rows {
		var publicJWK, privateJWK map[string]any
		if err := json.Unmarshal(row.PublicJwk, &publicJWK); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(row.PrivateJwk, &privateJWK); err != nil {
			return nil, err
		}
		pub, priv, err := signingcrypto.ImportRSAJWK(publicJWK, privateJWK)
		if err != nil {
			return nil, err
		}
		out = append(out, &signingdomain.SigningKey{
			Kid:            row.Kid,
			TenantID:       row.TenantID,
			Alg:            signingdomain.SignatureAlgorithm(row.Alg),
			Provider:       signingdomain.KeyProvider(row.Provider),
			Usage:          signingdomain.KeyUsage(row.KeyUsage),
			ScopeID:        row.ScopeID,
			PublicJWK:      publicJWK,
			PublicKey:      pub,
			PrivateKey:     priv,
			CertificateDER: row.CertificateDer, Active: row.Active, Prepared: row.Prepared, CreatedAt: row.CreatedAt,
			RetiredAt:  timePtr(row.RetiredAt),
			ExpiresAt:  timePtr(row.ExpiresAt),
			ArchivedAt: timePtr(row.ArchivedAt),
		})
	}
	return out, nil
}

func (s *KeyStore) FindByKID(ctx context.Context, kid string) (*signingdomain.SigningKey, error) {
	return findByKID(ctx, New(s.Pool), kid)
}

func findByKID(ctx context.Context, q *Queries, kid string) (*signingdomain.SigningKey, error) {
	tenantID := tenantports.TenantID(ctx)
	usage := signingports.KeyUsage(ctx)
	scopeID := signingports.KeyScope(ctx)
	row, err := q.FindKeyByKID(ctx, FindKeyByKIDParams{
		Kid:      kid,
		TenantID: tenantID,
		KeyUsage: string(usage),
		ScopeID:  scopeID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var publicJWK, privateJWK map[string]any
	if err := json.Unmarshal(row.PublicJwk, &publicJWK); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.PrivateJwk, &privateJWK); err != nil {
		return nil, err
	}
	pub, priv, err := signingcrypto.ImportRSAJWK(publicJWK, privateJWK)
	if err != nil {
		return nil, err
	}

	return &signingdomain.SigningKey{
		Kid:            row.Kid,
		TenantID:       row.TenantID,
		Alg:            signingdomain.SignatureAlgorithm(row.Alg),
		Provider:       signingdomain.KeyProvider(row.Provider),
		Usage:          signingdomain.KeyUsage(row.KeyUsage),
		ScopeID:        row.ScopeID,
		PublicJWK:      publicJWK,
		PublicKey:      pub,
		PrivateKey:     priv,
		CertificateDER: row.CertificateDer, Active: row.Active, Prepared: row.Prepared, CreatedAt: row.CreatedAt,
		RetiredAt:  timePtr(row.RetiredAt),
		ExpiresAt:  timePtr(row.ExpiresAt),
		ArchivedAt: timePtr(row.ArchivedAt),
	}, nil
}

func (s *KeyStore) Rotate(ctx context.Context, now time.Time, grace time.Duration) (*signingdomain.SigningKey, error) {
	return s.rotateForTenant(ctx, tenantports.TenantID(ctx), now, grace, nil, false)
}

func (s *KeyStore) RotateIfDue(ctx context.Context, now time.Time, cadence, grace time.Duration) (*signingdomain.SigningKey, error) {
	if cadence <= 0 {
		return nil, errors.New("signing key rotation cadence must be positive")
	}
	dueBefore := now.Add(-cadence)
	return s.rotateForTenant(ctx, tenantports.TenantID(ctx), now, grace, &dueBefore, false)
}

func (s *KeyStore) KeyScopes(ctx context.Context) ([]string, error) {
	return New(s.Pool).ListKeyScopes(ctx, ListKeyScopesParams{TenantID: tenantports.TenantID(ctx), KeyUsage: string(signingports.KeyUsage(ctx))})
}

func (s *KeyStore) Disable(ctx context.Context, kid string) (*signingdomain.SigningKey, bool, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := New(tx)
	if err := lockKeySet(ctx, q); err != nil {
		return nil, false, err
	}
	key, err := findByKID(ctx, q, kid)
	if err != nil || key == nil {
		return key, false, err
	}
	if key.Active {
		return nil, false, signingdomain.ErrActiveSigningKeyCannotBeDisabled
	}
	if key.ArchivedAt != nil {
		return key, false, nil
	}
	at, err := q.DisableKey(ctx, DisableKeyParams{Kid: kid, TenantID: tenantports.TenantID(ctx)})
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	key.Prepared = false
	key.ArchivedAt = timePtr(at)
	return key, true, nil
}

func (s *KeyStore) ArchiveExpired(ctx context.Context, before time.Time) ([]*signingdomain.SigningKey, error) {
	tenantID := tenantports.TenantID(ctx)
	usage := signingports.KeyUsage(ctx)
	scopeID := signingports.KeyScope(ctx)

	expiresAt := before.UTC()
	rows, err := New(s.Pool).ArchiveExpiredKeys(ctx, ArchiveExpiredKeysParams{
		ArchivedAt: timeToPg(&expiresAt),
		TenantID:   tenantID,
		KeyUsage:   string(usage),
		ScopeID:    scopeID,
	})
	if err != nil {
		return nil, err
	}

	archived := make([]*signingdomain.SigningKey, 0, len(rows))
	for _, row := range rows {
		var publicJWK, privateJWK map[string]any
		if err := json.Unmarshal(row.PublicJwk, &publicJWK); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(row.PrivateJwk, &privateJWK); err != nil {
			return nil, err
		}
		pub, priv, err := signingcrypto.ImportRSAJWK(publicJWK, privateJWK)
		if err != nil {
			return nil, err
		}
		archived = append(archived, &signingdomain.SigningKey{
			Kid:            row.Kid,
			TenantID:       row.TenantID,
			Alg:            signingdomain.SignatureAlgorithm(row.Alg),
			Provider:       signingdomain.KeyProvider(row.Provider),
			Usage:          signingdomain.KeyUsage(row.KeyUsage),
			ScopeID:        row.ScopeID,
			PublicJWK:      publicJWK,
			PublicKey:      pub,
			PrivateKey:     priv,
			CertificateDER: row.CertificateDer, Active: row.Active, Prepared: row.Prepared, CreatedAt: row.CreatedAt,
			RetiredAt:  timePtr(row.RetiredAt),
			ExpiresAt:  timePtr(row.ExpiresAt),
			ArchivedAt: timePtr(row.ArchivedAt),
		})
	}
	return archived, nil
}

func (s *KeyStore) Provider() signingdomain.KeyProvider { return signingdomain.KeyProviderDatabase }

func (s *KeyStore) Healthy(ctx context.Context) bool { return s.Pool.Ping(ctx) == nil }

func (s *KeyStore) rotateForTenant(ctx context.Context, tenantID string, now time.Time, grace time.Duration, dueBefore *time.Time, initialize bool) (*signingdomain.SigningKey, error) {
	usage := signingports.KeyUsage(ctx)
	scopeID := signingports.KeyScope(ctx)
	if now.IsZero() {
		return nil, errors.New("signing key rotation requires the current time")
	}
	if grace < 0 {
		return nil, errors.New("signing key grace period must not be negative")
	}
	expires := now.Add(grace)
	material, err := s.newKey()
	if err != nil {
		return nil, err
	}
	priv, publicJWK, privateJWK, kid, err := signingcrypto.RSAJWKPairFor(material, signingdomain.AlgorithmFor(usage))
	if err != nil {
		return nil, err
	}
	publicJSON, err := json.Marshal(publicJWK)
	if err != nil {
		return nil, err
	}
	privateJSON, err := json.Marshal(privateJWK)
	if err != nil {
		return nil, err
	}
	var certificateDER []byte
	if usage == signingdomain.KeyUsageXMLFederationSigning {
		certificateDER, err = signingcrypto.NewFederationCertificate(tenantID, kid, priv, now)
		if err != nil {
			return nil, err
		}
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := New(tx)
	if err := q.LockSigningKeyRotation(ctx, LockSigningKeyRotationParams{
		Column1: pgtype.Text{String: tenantID, Valid: true},
		Column2: pgtype.Text{String: string(usage), Valid: true},
		Column3: pgtype.Text{String: scopeID, Valid: true},
	}); err != nil {
		return nil, err
	}
	keys, err := loadKeySet(ctx, q)
	if err != nil {
		return nil, err
	}
	active := signingdomain.ActiveKey(keys)
	if initialize && active != nil {
		return active, nil
	}
	if !initialize && active == nil {
		// ローテーションは作成済みの集合だけを変え、集合を始めない。
		return nil, signingdomain.ErrNoActiveKey
	}
	if active != nil && (signingdomain.RequiresPrepublication(usage, scopeID) || signingdomain.PreparedKey(keys) != nil) {
		return nil, signingdomain.ErrPrepublicationRequired
	}
	if dueBefore != nil {
		createdAt, err := q.GetActiveKeyCreatedAtForUpdate(ctx, GetActiveKeyCreatedAtForUpdateParams{
			TenantID: tenantID,
			KeyUsage: string(usage),
			ScopeID:  scopeID,
		})
		if err == nil && createdAt.After(*dueBefore) {
			if err := tx.Commit(ctx); err != nil {
				return nil, err
			}
			return nil, nil
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}

	retireExpires := expires
	if err := q.RetireActiveKey(ctx, RetireActiveKeyParams{
		RetiredAt: timeToPg(&now),
		ExpiresAt: timeToPg(&retireExpires),
		TenantID:  tenantID,
		KeyUsage:  string(usage),
		ScopeID:   scopeID,
	}); err != nil {
		return nil, err
	}

	if err := q.InsertSigningKey(ctx, InsertSigningKeyParams{
		Kid:            kid,
		Alg:            string(signingdomain.AlgorithmFor(usage)),
		TenantID:       tenantID,
		KeyUsage:       string(usage),
		ScopeID:        scopeID,
		PublicJwk:      publicJSON,
		PrivateJwk:     privateJSON,
		CertificateDer: certificateDER,
		Active:         true, Prepared: false, CreatedAt: now,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &signingdomain.SigningKey{
		TenantID: tenantID, Kid: kid, Alg: signingdomain.AlgorithmFor(usage),
		Provider: signingdomain.KeyProviderDatabase, Usage: usage,
		ScopeID:    scopeID,
		PrivateKey: priv, PublicKey: &priv.PublicKey,
		PublicJWK: publicJWK, CertificateDER: certificateDER, Active: true, CreatedAt: now,
	}, nil
}
