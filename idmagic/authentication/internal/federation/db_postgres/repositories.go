package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	federationdomain "github.com/ambi/idmagic/idmagic/authentication/internal/federation/domain"
	federationports "github.com/ambi/idmagic/idmagic/authentication/internal/federation/ports"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

// federationSecretRecordContext/-Table/-Field name the AAD components for envelope
// encryption of the client secret, mirroring
// idmagic/authentication/totp/db_postgres's mfaFactorRecordContext/-Table/-Field.
const (
	federationSecretRecordContext = "Authentication"
	federationSecretTable         = "identity_provider_connections"
	federationSecretField         = "secret_reference"
)

// connectionRecordID is the stable per-row id fed into the encryption AAD.
func connectionRecordID(tenantID, providerID string) string { return tenantID + ":" + providerID }

// ConnectionRepository persists IdentityProviderConnection. Cipher envelope-encrypts a real
// secret value at rest: Save always encrypts a non-empty SecretReference that is
// not a legacy "env:" reference, and never writes it to the legacy plaintext column. A
// SecretReference that still uses the "env:" scheme is left untouched in the legacy column
// (dual-read/dual-write) until a FieldMigrator resolves and re-encrypts it. Cipher may be nil
// (encryption not yet wired), in which case every value is written to the legacy column as-is.
type ConnectionRepository struct {
	Pool   sharedpg.DB
	Cipher federationports.SecretCipher
}

// connectionJSON は、JSONB の列に書く値である。
type connectionJSON struct{ certificates, mapping, domains []byte }

func connectionJSONOf(c *federationdomain.IdentityProviderConnection) (out connectionJSON, err error) {
	if out.certificates, err = json.Marshal(c.SAMLSigningCertificates); err != nil {
		return out, err
	}
	if out.mapping, err = json.Marshal(c.ClaimMapping); err != nil {
		return out, err
	}
	out.domains, err = json.Marshal(c.AllowedEmailDomains)
	return out, err
}

func (r *ConnectionRepository) Create(ctx context.Context, c *federationdomain.IdentityProviderConnection) error {
	if err := c.Validate(); err != nil {
		return err
	}
	columns, err := connectionJSONOf(c)
	if err != nil {
		return err
	}
	secretReference, keyVersion, ciphertext, err := r.resolveSecretColumns(ctx, c.TenantID, c.ID, c.SecretReference)
	if err != nil {
		return err
	}
	return New(r.Pool).CreateIdentityProviderConnection(ctx, CreateIdentityProviderConnectionParams{
		TenantID:                c.TenantID,
		ID:                      c.ID,
		DisplayName:             c.DisplayName,
		Protocol:                string(c.Protocol),
		Status:                  string(c.Status),
		Issuer:                  c.Issuer,
		Column7:                 c.ClientID,
		Column8:                 secretReference,
		SecretKeyVersion:        keyVersion,
		SecretCiphertext:        ciphertext,
		Column11:                c.AuthorizationEndpoint,
		Column12:                c.TokenEndpoint,
		Column13:                c.JWKSURI,
		Column14:                c.SAMLSSOURL,
		Column15:                c.SAMLEntityID,
		SamlSigningCertificates: columns.certificates,
		ClaimMapping:            columns.mapping,
		LinkingPolicy:           string(c.LinkingPolicy),
		JitProvisioning:         c.JITProvisioning,
		AllowedEmailDomains:     columns.domains,
		MetadataRefreshedAt:     toTimestamptz(c.MetadataRefreshedAt),
		CreatedAt:               c.CreatedAt,
		UpdatedAt:               c.UpdatedAt,
		Column24:                string(c.TokenEndpointAuthMethod),
	})
}

// Update は行を固定して読み直し、change を当てて同じトランザクションで保存する。データ暗号化鍵の取得は別の接続や
// 外部の鍵管理を使うので、シークレットは固定の前に暗号化し、固定の間は暗号化も復号もしない。
func (r *ConnectionRepository) Update(
	ctx context.Context, tenantID, id, secret string, change func(*federationdomain.IdentityProviderConnection) error,
) (*federationdomain.IdentityProviderConnection, error) {
	secretReference, keyVersion, ciphertext, err := r.resolveSecretColumns(ctx, tenantID, id, secret)
	if err != nil {
		return nil, err
	}
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*federationdomain.IdentityProviderConnection, error) {
		q := New(tx)
		key := LockIdentityProviderConnectionParams{TenantID: tenantID, ID: id}
		if _, err := q.LockIdentityProviderConnection(ctx, key); errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		row, err := q.FindIdentityProviderConnection(ctx, FindIdentityProviderConnectionParams(key))
		if err != nil {
			return nil, err
		}
		c, err := connectionFromRow(row)
		if err != nil {
			return nil, err
		}
		if err := change(c); err != nil {
			return nil, err
		}
		if err := c.Validate(); err != nil {
			return nil, err
		}
		columns, err := connectionJSONOf(c)
		if err != nil {
			return nil, err
		}
		if err := q.UpdateIdentityProviderConnection(ctx, UpdateIdentityProviderConnectionParams{
			TenantID: tenantID, ID: id,
			DisplayName:             c.DisplayName,
			Protocol:                string(c.Protocol),
			Status:                  string(c.Status),
			Issuer:                  c.Issuer,
			ClientID:                c.ClientID,
			ReplaceSecret:           secret != "",
			SecretReference:         secretReference,
			SecretKeyVersion:        keyVersion,
			SecretCiphertext:        ciphertext,
			AuthorizationEndpoint:   c.AuthorizationEndpoint,
			TokenEndpoint:           c.TokenEndpoint,
			JwksUri:                 c.JWKSURI,
			SamlSsoUrl:              c.SAMLSSOURL,
			SamlEntityID:            c.SAMLEntityID,
			SamlSigningCertificates: columns.certificates,
			ClaimMapping:            columns.mapping,
			LinkingPolicy:           string(c.LinkingPolicy),
			JitProvisioning:         c.JITProvisioning,
			AllowedEmailDomains:     columns.domains,
			MetadataRefreshedAt:     toTimestamptz(c.MetadataRefreshedAt),
			UpdatedAt:               c.UpdatedAt,
			TokenEndpointAuthMethod: string(c.TokenEndpointAuthMethod),
		}); err != nil {
			return nil, err
		}
		c.ClientSecretConfigured = c.ClientSecretConfigured || secret != ""
		return c, nil
	})
}

// resolveSecretColumns computes the authoritative (secret_reference, secret_key_version,
// secret_ciphertext) trio to write. A blank SecretReference means "no secret configured" (both
// forms NULL). A legacy "env:" reference — or any value at all when Cipher is nil — is written
// to the legacy plaintext column unchanged. Anything else is treated as a real secret value and
// is always encrypted, never written in plaintext (mirrors MfaFactorRepository.Save).
func (r *ConnectionRepository) resolveSecretColumns(
	ctx context.Context, tenantID, id, secret string,
) (secretReference string, keyVersion pgtype.Int4, ciphertext []byte, err error) {
	switch {
	case secret == "":
		return "", pgtype.Int4{}, nil, nil
	case r.Cipher == nil || strings.HasPrefix(secret, "env:"):
		return secret, pgtype.Int4{}, nil, nil
	default:
		version, ct, err := r.Cipher.Encrypt(
			ctx, tenantID, federationSecretRecordContext, federationSecretTable,
			connectionRecordID(tenantID, id), federationSecretField, secret,
		)
		if err != nil {
			return "", pgtype.Int4{}, nil, err
		}
		return "", pgtype.Int4{Int32: int32(version), Valid: true}, ct, nil //nolint:gosec // G115: DEK version is a small monotonic counter, well under int32 max
	}
}

// resolveStoredSecret dual-reads a row's secret: ciphertext present means decrypt it (the
// resulting plaintext is used directly by callers, no further "env:" resolution needed);
// otherwise the legacy secret_reference column value (an "env:" reference, or empty) is
// returned unchanged, exactly as before this migration.
func (r *ConnectionRepository) resolveStoredSecret(
	ctx context.Context, tenantID, providerID, legacyReference string, keyVersion pgtype.Int4, ciphertext []byte,
) (string, error) {
	if !keyVersion.Valid || len(ciphertext) == 0 {
		return legacyReference, nil
	}
	if r.Cipher == nil {
		return "", errors.New("identity provider secret cipher is not configured")
	}
	return r.Cipher.Decrypt(
		ctx, tenantID, federationSecretRecordContext, federationSecretTable,
		connectionRecordID(tenantID, providerID), federationSecretField,
		int(keyVersion.Int32), ciphertext,
	)
}

func (r *ConnectionRepository) mapConnection(ctx context.Context, row *FindIdentityProviderConnectionRow) (*federationdomain.IdentityProviderConnection, error) {
	secretReference, err := r.resolveStoredSecret(ctx, row.TenantID, row.ID, row.SecretReference, row.SecretKeyVersion, row.SecretCiphertext)
	if err != nil {
		return nil, err
	}
	c, err := connectionFromRow(row)
	if err != nil {
		return nil, err
	}
	c.SecretReference, c.ClientSecretConfigured = secretReference, false
	return c, c.Validate()
}

// connectionFromRow は、シークレットを復号せず、設定の有無だけを ClientSecretConfigured に写す。
func connectionFromRow(row *FindIdentityProviderConnectionRow) (*federationdomain.IdentityProviderConnection, error) {
	c := &federationdomain.IdentityProviderConnection{
		TenantID:                row.TenantID,
		ID:                      row.ID,
		DisplayName:             row.DisplayName,
		Protocol:                federationdomain.Protocol(row.Protocol),
		Status:                  federationdomain.ConnectionStatus(row.Status),
		Issuer:                  row.Issuer,
		ClientID:                row.ClientID,
		ClientSecretConfigured:  row.SecretReference != "" || len(row.SecretCiphertext) > 0,
		AuthorizationEndpoint:   row.AuthorizationEndpoint,
		TokenEndpoint:           row.TokenEndpoint,
		TokenEndpointAuthMethod: federationdomain.TokenEndpointAuthMethod(row.TokenEndpointAuthMethod),
		JWKSURI:                 row.JwksUri,
		SAMLSSOURL:              row.SamlSsoUrl,
		SAMLEntityID:            row.SamlEntityID,
		LinkingPolicy:           federationdomain.LinkingPolicy(row.LinkingPolicy),
		JITProvisioning:         row.JitProvisioning,
		MetadataRefreshedAt:     fromTimestamptz(row.MetadataRefreshedAt),
		CreatedAt:               row.CreatedAt,
		UpdatedAt:               row.UpdatedAt,
	}
	if err := json.Unmarshal(row.SamlSigningCertificates, &c.SAMLSigningCertificates); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.ClaimMapping, &c.ClaimMapping); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.AllowedEmailDomains, &c.AllowedEmailDomains); err != nil {
		return nil, err
	}
	return c, c.Validate()
}

func (r *ConnectionRepository) mapConnectionListRow(ctx context.Context, row *ListIdentityProviderConnectionsRow) (*federationdomain.IdentityProviderConnection, error) {
	secretReference, err := r.resolveStoredSecret(ctx, row.TenantID, row.ID, row.SecretReference, row.SecretKeyVersion, row.SecretCiphertext)
	if err != nil {
		return nil, err
	}
	c := &federationdomain.IdentityProviderConnection{
		TenantID:                row.TenantID,
		ID:                      row.ID,
		DisplayName:             row.DisplayName,
		Protocol:                federationdomain.Protocol(row.Protocol),
		Status:                  federationdomain.ConnectionStatus(row.Status),
		Issuer:                  row.Issuer,
		ClientID:                row.ClientID,
		SecretReference:         secretReference,
		AuthorizationEndpoint:   row.AuthorizationEndpoint,
		TokenEndpoint:           row.TokenEndpoint,
		TokenEndpointAuthMethod: federationdomain.TokenEndpointAuthMethod(row.TokenEndpointAuthMethod),
		JWKSURI:                 row.JwksUri,
		SAMLSSOURL:              row.SamlSsoUrl,
		SAMLEntityID:            row.SamlEntityID,
		LinkingPolicy:           federationdomain.LinkingPolicy(row.LinkingPolicy),
		JITProvisioning:         row.JitProvisioning,
		MetadataRefreshedAt:     fromTimestamptz(row.MetadataRefreshedAt),
		CreatedAt:               row.CreatedAt,
		UpdatedAt:               row.UpdatedAt,
	}
	if err := json.Unmarshal(row.SamlSigningCertificates, &c.SAMLSigningCertificates); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.ClaimMapping, &c.ClaimMapping); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.AllowedEmailDomains, &c.AllowedEmailDomains); err != nil {
		return nil, err
	}
	return c, c.Validate()
}

func (r *ConnectionRepository) Find(ctx context.Context, tenantID, id string) (*federationdomain.IdentityProviderConnection, error) {
	row, err := New(r.Pool).FindIdentityProviderConnection(ctx, FindIdentityProviderConnectionParams{
		TenantID: tenantID,
		ID:       id,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.mapConnection(ctx, row)
}

func (r *ConnectionRepository) List(ctx context.Context, tenantID string) ([]*federationdomain.IdentityProviderConnection, error) {
	rows, err := New(r.Pool).ListIdentityProviderConnections(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*federationdomain.IdentityProviderConnection, 0, len(rows))
	for _, row := range rows {
		c, err := r.mapConnectionListRow(ctx, row)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (r *ConnectionRepository) Delete(ctx context.Context, tenantID, id string) error {
	return New(r.Pool).DeleteIdentityProviderConnection(ctx, DeleteIdentityProviderConnectionParams{
		TenantID: tenantID,
		ID:       id,
	})
}

type IdentityRepository struct{ Pool sharedpg.DB }

func (r *IdentityRepository) Create(ctx context.Context, identity *federationdomain.FederatedIdentity) error {
	if err := identity.Validate(); err != nil {
		return err
	}
	err := New(r.Pool).CreateFederatedIdentity(ctx, CreateFederatedIdentityParams{
		TenantID:        identity.TenantID,
		ProviderID:      identity.ProviderID,
		ExternalSubject: identity.ExternalSubject,
		LocalUserID:     identity.LocalUserID,
		LinkedAt:        identity.LinkedAt,
		LastLoginAt:     toTimestamptz(identity.LastLoginAt),
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return federationports.ErrLinkConflict
	}
	return err
}

func mapIdentity(row *FederatedIdentity) (*federationdomain.FederatedIdentity, error) {
	identity := &federationdomain.FederatedIdentity{
		TenantID:        row.TenantID,
		ProviderID:      row.ProviderID,
		ExternalSubject: row.ExternalSubject,
		LocalUserID:     row.LocalUserID,
		LinkedAt:        row.LinkedAt,
		LastLoginAt:     fromTimestamptz(row.LastLoginAt),
	}
	return identity, identity.Validate()
}

func (r *IdentityRepository) FindBySubject(ctx context.Context, tenantID, providerID, subject string) (*federationdomain.FederatedIdentity, error) {
	row, err := New(r.Pool).FindFederatedIdentityBySubject(ctx, FindFederatedIdentityBySubjectParams{
		TenantID:        tenantID,
		ProviderID:      providerID,
		ExternalSubject: subject,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return mapIdentity(row)
}

func (r *IdentityRepository) FindByUserProvider(ctx context.Context, tenantID, providerID, userID string) (*federationdomain.FederatedIdentity, error) {
	row, err := New(r.Pool).FindFederatedIdentityByUserProvider(ctx, FindFederatedIdentityByUserProviderParams{
		TenantID:    tenantID,
		ProviderID:  providerID,
		LocalUserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return mapIdentity(row)
}

func (r *IdentityRepository) ListByUser(ctx context.Context, tenantID, userID string) ([]*federationdomain.FederatedIdentity, error) {
	rows, err := New(r.Pool).ListFederatedIdentitiesByUser(ctx, ListFederatedIdentitiesByUserParams{
		TenantID:    tenantID,
		LocalUserID: userID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*federationdomain.FederatedIdentity, 0, len(rows))
	for _, row := range rows {
		identity, err := mapIdentity(row)
		if err != nil {
			return nil, err
		}
		out = append(out, identity)
	}
	return out, nil
}

func (r *IdentityRepository) ExistsForProvider(ctx context.Context, tenantID, providerID string) (bool, error) {
	return New(r.Pool).FederatedIdentityExistsForProvider(ctx, FederatedIdentityExistsForProviderParams{
		TenantID: tenantID, ProviderID: providerID,
	})
}

func (r *IdentityRepository) Delete(ctx context.Context, tenantID, providerID, userID string) error {
	return New(r.Pool).DeleteFederatedIdentity(ctx, DeleteFederatedIdentityParams{
		TenantID:    tenantID,
		ProviderID:  providerID,
		LocalUserID: userID,
	})
}

type AttemptStore struct{ Pool sharedpg.DB }

func (s *AttemptStore) Create(ctx context.Context, a *federationdomain.FederatedLoginAttempt) error {
	return New(s.Pool).SaveFederatedLoginAttempt(ctx, SaveFederatedLoginAttemptParams{
		TenantID:   a.TenantID,
		State:      a.State,
		ProviderID: a.ProviderID,
		Protocol:   string(a.Protocol),
		Column5:    a.Nonce,
		Column6:    a.PKCEVerifier,
		Column7:    a.RequestID,
		Column8:    a.ReturnTo,
		Column9:    a.LinkUserID,
		CreatedAt:  a.CreatedAt,
		ExpiresAt:  a.ExpiresAt,
		ConsumedAt: toTimestamptz(a.ConsumedAt),
	})
}

func (s *AttemptStore) Consume(ctx context.Context, tenantID, state string, now time.Time) (*federationdomain.FederatedLoginAttempt, error) {
	row, err := New(s.Pool).ConsumeFederatedLoginAttempt(ctx, ConsumeFederatedLoginAttemptParams{
		TenantID:   tenantID,
		State:      state,
		ConsumedAt: toTimestamptz(&now),
	})
	if err == nil {
		var linkUserID string
		if row.LinkUserID != nil {
			if str, ok := row.LinkUserID.(string); ok {
				linkUserID = str
			}
		}
		return &federationdomain.FederatedLoginAttempt{
			State:        row.State,
			TenantID:     row.TenantID,
			ProviderID:   row.ProviderID,
			Protocol:     federationdomain.Protocol(row.Protocol),
			Nonce:        row.Nonce,
			PKCEVerifier: row.PkceVerifier,
			RequestID:    row.RequestID,
			ReturnTo:     row.ReturnTo,
			LinkUserID:   linkUserID,
			CreatedAt:    row.CreatedAt,
			ExpiresAt:    row.ExpiresAt,
			ConsumedAt:   fromTimestamptz(row.ConsumedAt),
		}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	_, err = New(s.Pool).GetFederatedLoginAttemptConsumedAt(ctx, GetFederatedLoginAttemptConsumedAtParams{
		TenantID: tenantID,
		State:    state,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, federationports.ErrAttemptNotFound
	}
	if err != nil {
		return nil, err
	}
	return nil, federationports.ErrAttemptConsumed
}

type ReplayStore struct{ Pool sharedpg.DB }

func (s *ReplayStore) Reserve(ctx context.Context, tenantID, id string, now time.Time, ttl time.Duration) (bool, error) {
	if now.IsZero() || ttl <= 0 {
		return false, fmt.Errorf("federation: reserve replay: now must be set and ttl must be positive (now=%v, ttl=%v)", now, ttl)
	}
	q := New(s.Pool)
	_ = q.DeleteExpiredReplays(ctx, DeleteExpiredReplaysParams{
		TenantID:   tenantID,
		ResponseID: id,
		Now:        now,
	})

	_, err := q.ReserveReplay(ctx, ReserveReplayParams{
		TenantID:   tenantID,
		ResponseID: id,
		ExpiresAt:  now.Add(ttl),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func toTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func fromTimestamptz(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}
