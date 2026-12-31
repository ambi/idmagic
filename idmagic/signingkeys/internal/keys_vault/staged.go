package keys_vault

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	keysJOSE "github.com/ambi/idmagic/idmagic/signingkeys/internal/keys_jose"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// usesStoredKeys は、プロセスの再起動と別プロセスの更新を永続状態から読み直す用途を選ぶ。
func usesStoredKeys(ctx context.Context) bool {
	usage := signingports.KeyUsage(ctx)
	return usage == signingdomain.KeyUsageXMLFederationSigning || usage == signingdomain.KeyUsageOIDCSigning || usage == signingdomain.KeyUsageSsfSigning
}

func (s *VaultKeyStore) stateKeys(ctx context.Context, state KeySetState) ([]*signingdomain.SigningKey, error) {
	keys := make([]*signingdomain.SigningKey, 0, len(state.Records))
	for _, record := range state.Records {
		key := record.Key
		var public crypto.PublicKey
		if signingports.KeyUsage(ctx) == signingdomain.KeyUsageXMLFederationSigning {
			cert, err := x509.ParseCertificate(key.CertificateDER)
			if err != nil {
				return nil, err
			}
			public = cert.PublicKey
		} else {
			var err error
			public, err = keysJOSE.PublicKeyFromJWK(key.PublicJWK)
			if err != nil {
				return nil, err
			}
		}
		key.PublicKey = public
		pub, ok := public.(*rsa.PublicKey)
		if !ok || record.Version < 1 {
			return nil, errors.New("invalid Vault public key metadata")
		}
		key.PrivateKey = vaultSigner{engine: s.engine, name: s.keyName(tenantports.TenantID(ctx), signingports.KeyUsage(ctx), signingports.KeyScope(ctx)), version: record.Version, pub: pub}
		keys = append(keys, &key)
	}
	return keys, nil
}

func (s *VaultKeyStore) storedKeys(ctx context.Context) ([]*signingdomain.SigningKey, error) {
	state, err := s.states.Load(ctx)
	if err != nil {
		return nil, err
	}
	return s.stateKeys(ctx, state)
}

func (s *VaultKeyStore) storedActive(ctx context.Context, _ time.Time) (*signingdomain.SigningKey, error) {
	keys, err := s.storedKeys(ctx)
	if err != nil {
		return nil, err
	}
	if active := signingdomain.ActiveKey(keys); active != nil {
		return active, nil
	}
	return nil, signingdomain.ErrNoActiveKey
}

func (s *VaultKeyStore) provisionStored(ctx context.Context, now time.Time) (*signingdomain.SigningKey, error) {
	if now.IsZero() {
		now = clock.Now()
	}
	result, err := s.changeStoredKeys(ctx, "initialize", "", now, 0)
	return result.Next, err
}

// PrepareProvision は、Vault に鍵を先に作り、ctx の集合の状態を tx で書く操作を返す。
// 返す操作には、同じテナントと用途とスコープの ctx を渡す。tx を確定しなければ、Vault の鍵だけが使われずに残る。
func (s *VaultKeyStore) PrepareProvision(ctx context.Context, now time.Time) (func(context.Context, pgx.Tx) error, error) {
	if !usesStoredKeys(ctx) {
		// この用途は Vault の最新の鍵を読むので、データベースに書く状態がない。
		if _, err := s.Provision(ctx, now); err != nil {
			return nil, err
		}
		return func(context.Context, pgx.Tx) error { return nil }, nil
	}
	prepared := NewMemoryKeyStateStore()
	if _, err := NewVaultKeyStoreWithState(s.engine, s.prefix, prepared).Provision(ctx, now); err != nil {
		return nil, err
	}
	initial, err := prepared.Load(ctx)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, tx pgx.Tx) error {
		return s.states.InTransaction(tx).Update(ctx, func(state *KeySetState) error {
			if len(state.Records) == 0 {
				*state = initial
			}
			return nil
		})
	}, nil
}

func (s *VaultKeyStore) Prepare(ctx context.Context, now time.Time) (signingdomain.RotationResult, error) {
	if signingports.KeyUsage(ctx) != signingdomain.KeyUsageXMLFederationSigning {
		return signingdomain.RotationResult{}, signingdomain.ErrKeyNotPrepared
	}
	if _, err := s.storedActive(ctx, now); err != nil {
		return signingdomain.RotationResult{}, err
	}
	return s.changeStoredKeys(ctx, "prepare", "", now, 0)
}

func (s *VaultKeyStore) Activate(ctx context.Context, kid string, now time.Time, grace time.Duration) (signingdomain.RotationResult, error) {
	if signingports.KeyUsage(ctx) != signingdomain.KeyUsageXMLFederationSigning {
		return signingdomain.RotationResult{}, signingdomain.ErrKeyNotPrepared
	}
	return s.changeStoredKeys(ctx, "activate", kid, now, grace)
}

func (s *VaultKeyStore) changeStoredKeys(ctx context.Context, action, kid string, now time.Time, grace time.Duration) (signingdomain.RotationResult, error) {
	var result signingdomain.RotationResult
	if grace < 0 {
		return result, errors.New("signing key grace period must not be negative")
	}
	err := s.states.Update(ctx, func(state *KeySetState) error {
		keys, err := s.stateKeys(ctx, *state)
		if err != nil {
			return err
		}
		active := signingdomain.ActiveKey(keys)
		if action == "initialize" && active != nil {
			result.Next = active
			return nil
		}
		if (action == "rotate" || action == "prepare") && active == nil {
			// ローテーションと準備は作成済みの集合だけを変え、集合を始めない。
			return signingdomain.ErrNoActiveKey
		}
		if action == "prepare" {
			if key := signingdomain.PreparedKey(keys); key != nil {
				result = signingdomain.RotationResult{Next: key, Previous: active}
				return nil
			}
		}
		if action == "activate" {
			result, err = signingdomain.ActivatePrepared(keys, kid, now, grace)
			if err != nil {
				return err
			}
		} else {
			if action == "rotate" && active != nil && (signingdomain.RequiresPrepublication(signingports.KeyUsage(ctx), signingports.KeyScope(ctx)) || signingdomain.PreparedKey(keys) != nil) {
				return signingdomain.ErrPrepublicationRequired
			}
			if !s.engine.Healthy(ctx) {
				return errors.New("vault key provider unavailable")
			}
			name := s.keyName(tenantports.TenantID(ctx), signingports.KeyUsage(ctx), signingports.KeyScope(ctx))
			if err := s.engine.EnsureKey(ctx, name); err != nil {
				return err
			}
			if active != nil {
				if err := s.engine.RotateKey(ctx, name); err != nil {
					return err
				}
			}
			publicPEM, version, err := s.engine.LatestPublicKey(ctx, name)
			if err != nil {
				return err
			}
			pub, err := parseRSAPublicKeyPEM(publicPEM)
			if err != nil {
				return err
			}
			jwk := keysJOSE.PublicJWK(pub)
			newKid, err := keysJOSE.Thumbprint(jwk)
			if err != nil {
				return err
			}
			alg := signingdomain.AlgorithmFor(signingports.KeyUsage(ctx))
			jwk["kid"], jwk["alg"], jwk["use"] = newKid, string(alg), "sig"
			signer := vaultSigner{engine: s.engine, name: name, version: version, pub: pub}
			var certificate []byte
			if signingports.KeyUsage(ctx) == signingdomain.KeyUsageXMLFederationSigning {
				certificate, err = keysJOSE.NewFederationCertificate(tenantports.TenantID(ctx), newKid, signer, now)
				if err != nil {
					return err
				}
			}
			key := &signingdomain.SigningKey{TenantID: tenantports.TenantID(ctx), Kid: newKid, Usage: signingports.KeyUsage(ctx), ScopeID: signingports.KeyScope(ctx), Alg: alg, Provider: signingdomain.KeyProviderVaultTransit, Prepared: true, CreatedAt: now, PublicJWK: jwk, PublicKey: pub, PrivateKey: signer, CertificateDER: certificate}
			keys = append(keys, key)
			state.Records = append(state.Records, KeyRecord{Key: *key, Version: version})
			if action == "prepare" {
				result = signingdomain.RotationResult{Next: key, Previous: active, Changed: true}
			} else {
				result, err = signingdomain.ActivatePrepared(keys, newKid, now, grace)
				if err != nil {
					return err
				}
			}
		}
		for i, key := range keys {
			state.Records[i].Key = *key
		}
		return nil
	})
	return result, err
}

func (s *VaultKeyStore) disableStoredKey(ctx context.Context, kid string) (*signingdomain.SigningKey, bool, error) {
	var disabled *signingdomain.SigningKey
	changed := false
	err := s.states.Update(ctx, func(state *KeySetState) error {
		for i := range state.Records {
			key := &state.Records[i].Key
			if key.Kid != kid {
				continue
			}
			if key.Active {
				return signingdomain.ErrActiveSigningKeyCannotBeDisabled
			}
			if key.ArchivedAt == nil {
				now := clock.Now()
				key.Prepared = false
				key.ArchivedAt = &now
				changed = true
			}
			snapshot := *key
			disabled = &snapshot
		}
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return disabled, changed, nil
}

func (s *VaultKeyStore) archiveStoredKeys(ctx context.Context, before time.Time) ([]*signingdomain.SigningKey, error) {
	var archived []*signingdomain.SigningKey
	err := s.states.Update(ctx, func(state *KeySetState) error {
		for i := range state.Records {
			key := &state.Records[i].Key
			if key.ArchivedAt == nil && key.ExpiresAt != nil && !key.ExpiresAt.After(before) {
				at := before
				key.ArchivedAt = &at
				snapshot := *key
				archived = append(archived, &snapshot)
			}
		}
		return nil
	})
	return archived, err
}
