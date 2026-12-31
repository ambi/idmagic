// Package postgres implements the Provisioning module's repositories
// on PostgreSQL using hand-written SQL via pgx (sqlc is not
// required for every context). credential_secret
// is stored as plaintext for now (dev/test grade, see infra/schema/postgres.sql
// comment and docs/modules/data-keys/).
package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

func pgText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func fromPgText(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func pgTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func fromPgTimestamptz(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func pgUUID(s *string) pgtype.UUID {
	if s == nil {
		return pgtype.UUID{}
	}
	var u pgtype.UUID
	_ = u.Scan(*s)
	return u
}

func pgUUIDVal(s string) pgtype.UUID {
	var u pgtype.UUID
	_ = u.Scan(s)
	return u
}

func fromPgUUID(u pgtype.UUID) *string {
	if !u.Valid {
		return nil
	}
	s := sharedpg.UUIDString(u)
	return &s
}

// ProvisioningConnectionRepository is the PostgreSQL ports.ProvisioningConnectionRepository.
type ProvisioningConnectionRepository struct{ Pool sharedpg.DB }

var _ provisioningports.ProvisioningConnectionRepository = (*ProvisioningConnectionRepository)(nil)

func (r *ProvisioningConnectionRepository) Register(ctx context.Context, conn *provisioningdomain.ProvisioningConnection, secret string) error {
	if err := conn.Validate(); err != nil {
		return err
	}
	// ApplicationID は経路から届くので、UUID でなければ該当する Application がない。
	if !sharedpg.IsUUIDText(conn.ApplicationID) {
		return provisioningports.ErrApplicationNotFound
	}
	j, err := marshalConnectionJSON(conn)
	if err != nil {
		return err
	}
	_, err = New(r.Pool).InsertProvisioningConnection(ctx, InsertProvisioningConnectionParams{
		ApplicationID:                      conn.ApplicationID,
		TenantID:                           conn.TenantID,
		Status:                             string(conn.Status),
		BaseUrl:                            conn.BaseURL,
		CredentialID:                       conn.Credential.CredentialID,
		AuthMethod:                         string(conn.Credential.AuthMethod),
		CredentialSecret:                   secret,
		CredentialOauth2TokenUrl:           conn.Credential.OAuth2TokenURL,
		CredentialOauth2ClientID:           conn.Credential.OAuth2ClientID,
		CredentialOauth2Scope:              conn.Credential.OAuth2Scope,
		CredentialCreatedAt:                conn.Credential.CreatedAt,
		CredentialRotatedAt:                pgTimestamptz(conn.Credential.RotatedAt),
		Capabilities:                       j.capabilities,
		FeatureFlags:                       j.featureFlags,
		Scope:                              string(conn.Scope),
		GroupPush:                          j.groupPush,
		AttributeMappings:                  j.mappings,
		Matching:                           j.matching,
		DeprovisionPolicy:                  j.deprovision,
		RateLimitPerMinute:                 int32(conn.RateLimitPerMinute), //nolint:gosec // safe downcast
		MaxAttempts:                        int32(conn.MaxAttempts),        //nolint:gosec // safe downcast
		NotificationEmail:                  pgText(conn.NotificationEmail),
		QuarantineAfterConsecutiveFailures: int32(conn.QuarantineAfterConsecutiveFailure), //nolint:gosec // safe downcast
		Health:                             string(conn.Health),
		ConsecutiveFailureCount:            int32(conn.ConsecutiveFailureCount), //nolint:gosec // safe downcast
		LastFullSyncAt:                     pgTimestamptz(conn.LastFullSyncAt),
		QuarantinedAt:                      pgTimestamptz(conn.QuarantinedAt),
		QuarantineReason:                   pgText(conn.QuarantineReason),
		CreatedAt:                          conn.CreatedAt,
		UpdatedAt:                          conn.UpdatedAt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// 接続は必ずアプリケーションと同じテナントにある。このテナントに見えなければ、別のテナントの
		// アプリケーションなので、接続があることを知らせない。
		existing, err := r.Find(ctx, conn.TenantID, conn.ApplicationID)
		if err != nil {
			return err
		}
		if existing == nil {
			return provisioningports.ErrApplicationNotFound
		}
		return provisioningports.ErrConnectionAlreadyExists
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "provisioning_connections_application_fkey" {
		return provisioningports.ErrApplicationNotFound
	}
	return err
}

func (r *ProvisioningConnectionRepository) Update(ctx context.Context, tenantID, applicationID string, change provisioningports.ConnectionChange) (*provisioningdomain.ProvisioningConnection, error) {
	if !sharedpg.IsUUIDText(applicationID) {
		return nil, nil
	}
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*provisioningdomain.ProvisioningConnection, error) {
		_, err := New(tx).LockProvisioningConnection(ctx, LockProvisioningConnectionParams{TenantID: tenantID, ApplicationID: applicationID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		bound := &ProvisioningConnectionRepository{Pool: sharedpg.BindTransaction(tx)}
		conn, err := bound.Find(ctx, tenantID, applicationID)
		if err != nil || conn == nil {
			return nil, err
		}
		secret, err := change(conn)
		if err != nil {
			return nil, err
		}
		return conn, bound.updateLocked(ctx, conn, secret)
	})
}

// updateLocked は、Update が固定した行を書き換える。
func (r *ProvisioningConnectionRepository) updateLocked(ctx context.Context, conn *provisioningdomain.ProvisioningConnection, secret *string) error {
	if err := conn.Validate(); err != nil {
		return err
	}
	j, err := marshalConnectionJSON(conn)
	if err != nil {
		return err
	}
	if secret != nil {
		err = New(r.Pool).UpdateProvisioningConnectionWithSecret(ctx, UpdateProvisioningConnectionWithSecretParams{
			TenantID:                           conn.TenantID,
			ApplicationID:                      conn.ApplicationID,
			Status:                             string(conn.Status),
			BaseUrl:                            conn.BaseURL,
			CredentialID:                       conn.Credential.CredentialID,
			AuthMethod:                         string(conn.Credential.AuthMethod),
			CredentialSecret:                   *secret,
			CredentialOauth2TokenUrl:           conn.Credential.OAuth2TokenURL,
			CredentialOauth2ClientID:           conn.Credential.OAuth2ClientID,
			CredentialOauth2Scope:              conn.Credential.OAuth2Scope,
			CredentialRotatedAt:                pgTimestamptz(conn.Credential.RotatedAt),
			Capabilities:                       j.capabilities,
			FeatureFlags:                       j.featureFlags,
			Scope:                              string(conn.Scope),
			GroupPush:                          j.groupPush,
			AttributeMappings:                  j.mappings,
			Matching:                           j.matching,
			DeprovisionPolicy:                  j.deprovision,
			RateLimitPerMinute:                 int32(conn.RateLimitPerMinute), //nolint:gosec // safe downcast
			MaxAttempts:                        int32(conn.MaxAttempts),        //nolint:gosec // safe downcast
			NotificationEmail:                  pgText(conn.NotificationEmail),
			QuarantineAfterConsecutiveFailures: int32(conn.QuarantineAfterConsecutiveFailure), //nolint:gosec // safe downcast
			Health:                             string(conn.Health),
			ConsecutiveFailureCount:            int32(conn.ConsecutiveFailureCount), //nolint:gosec // safe downcast
			LastFullSyncAt:                     pgTimestamptz(conn.LastFullSyncAt),
			QuarantinedAt:                      pgTimestamptz(conn.QuarantinedAt),
			QuarantineReason:                   pgText(conn.QuarantineReason),
			UpdatedAt:                          conn.UpdatedAt,
		})
		return err
	}
	err = New(r.Pool).UpdateProvisioningConnection(ctx, UpdateProvisioningConnectionParams{
		TenantID:                           conn.TenantID,
		ApplicationID:                      conn.ApplicationID,
		Status:                             string(conn.Status),
		BaseUrl:                            conn.BaseURL,
		Capabilities:                       j.capabilities,
		FeatureFlags:                       j.featureFlags,
		Scope:                              string(conn.Scope),
		GroupPush:                          j.groupPush,
		AttributeMappings:                  j.mappings,
		Matching:                           j.matching,
		DeprovisionPolicy:                  j.deprovision,
		RateLimitPerMinute:                 int32(conn.RateLimitPerMinute), //nolint:gosec // safe downcast
		MaxAttempts:                        int32(conn.MaxAttempts),        //nolint:gosec // safe downcast
		NotificationEmail:                  pgText(conn.NotificationEmail),
		QuarantineAfterConsecutiveFailures: int32(conn.QuarantineAfterConsecutiveFailure), //nolint:gosec // safe downcast
		Health:                             string(conn.Health),
		ConsecutiveFailureCount:            int32(conn.ConsecutiveFailureCount), //nolint:gosec // safe downcast
		LastFullSyncAt:                     pgTimestamptz(conn.LastFullSyncAt),
		QuarantinedAt:                      pgTimestamptz(conn.QuarantinedAt),
		QuarantineReason:                   pgText(conn.QuarantineReason),
		UpdatedAt:                          conn.UpdatedAt,
	})
	return err
}

// connectionJSON holds a ProvisioningConnection's JSONB column payloads.
// Grouped into a struct (rather than many named results) to stay under
// gocritic's function result count limit.
type connectionJSON struct {
	featureFlags, capabilities, groupPush, mappings, matching, deprovision []byte
}

func marshalConnectionJSON(conn *provisioningdomain.ProvisioningConnection) (connectionJSON, error) {
	var j connectionJSON
	var err error
	if j.featureFlags, err = json.Marshal(conn.FeatureFlags); err != nil {
		return j, err
	}
	if conn.Capabilities != nil {
		if j.capabilities, err = json.Marshal(conn.Capabilities); err != nil {
			return j, err
		}
	}
	if conn.GroupPush != nil {
		if j.groupPush, err = json.Marshal(conn.GroupPush); err != nil {
			return j, err
		}
	}
	if j.mappings, err = json.Marshal(conn.AttributeMappings); err != nil {
		return j, err
	}
	if j.matching, err = json.Marshal(conn.Matching); err != nil {
		return j, err
	}
	if j.deprovision, err = json.Marshal(conn.DeprovisionPolicy); err != nil {
		return j, err
	}
	return j, nil
}

func mapConnection(c *provisioningdomain.ProvisioningConnection, featureFlagsRaw, capabilitiesRaw, groupPushRaw, mappingsRaw, matchingRaw, deprovisionRaw []byte) error {
	if err := json.Unmarshal(featureFlagsRaw, &c.FeatureFlags); err != nil {
		return err
	}
	if len(capabilitiesRaw) > 0 {
		var caps provisioningdomain.ProvisioningCapabilities
		if err := json.Unmarshal(capabilitiesRaw, &caps); err != nil {
			return err
		}
		c.Capabilities = &caps
	}
	if len(groupPushRaw) > 0 {
		var gp provisioningdomain.GroupPushConfig
		if err := json.Unmarshal(groupPushRaw, &gp); err != nil {
			return err
		}
		c.GroupPush = &gp
	}
	if err := json.Unmarshal(mappingsRaw, &c.AttributeMappings); err != nil {
		return err
	}
	if err := json.Unmarshal(matchingRaw, &c.Matching); err != nil {
		return err
	}
	if err := json.Unmarshal(deprovisionRaw, &c.DeprovisionPolicy); err != nil {
		return err
	}
	return c.Validate()
}

func mapFindConnection(row *FindProvisioningConnectionRow) (*provisioningdomain.ProvisioningConnection, error) {
	c := &provisioningdomain.ProvisioningConnection{
		ApplicationID: row.ApplicationID,
		TenantID:      row.TenantID,
		Status:        provisioningdomain.ProvisioningConnectionStatus(row.Status),
		BaseURL:       row.BaseUrl,
		Credential: provisioningdomain.ProvisioningConnectionCredentialMetadata{
			CredentialID:   row.CredentialID,
			AuthMethod:     provisioningdomain.ProvisioningAuthMethod(row.AuthMethod),
			OAuth2TokenURL: row.CredentialOauth2TokenUrl,
			OAuth2ClientID: row.CredentialOauth2ClientID,
			OAuth2Scope:    row.CredentialOauth2Scope,
			CreatedAt:      row.CredentialCreatedAt,
			RotatedAt:      fromPgTimestamptz(row.CredentialRotatedAt),
		},
		Scope:                             provisioningdomain.ProvisioningScope(row.Scope),
		RateLimitPerMinute:                int(row.RateLimitPerMinute),
		MaxAttempts:                       int(row.MaxAttempts),
		NotificationEmail:                 fromPgText(row.NotificationEmail),
		QuarantineAfterConsecutiveFailure: int(row.QuarantineAfterConsecutiveFailures),
		Health:                            provisioningdomain.ProvisioningHealth(row.Health),
		ConsecutiveFailureCount:           int(row.ConsecutiveFailureCount),
		LastFullSyncAt:                    fromPgTimestamptz(row.LastFullSyncAt),
		QuarantinedAt:                     fromPgTimestamptz(row.QuarantinedAt),
		QuarantineReason:                  fromPgText(row.QuarantineReason),
		CreatedAt:                         row.CreatedAt,
		UpdatedAt:                         row.UpdatedAt,
	}
	if err := mapConnection(c, row.FeatureFlags, row.Capabilities, row.GroupPush, row.AttributeMappings, row.Matching, row.DeprovisionPolicy); err != nil {
		return nil, err
	}
	return c, nil
}

func mapListConnection(row *ListProvisioningConnectionsByTenantRow) (*provisioningdomain.ProvisioningConnection, error) {
	c := &provisioningdomain.ProvisioningConnection{
		ApplicationID: row.ApplicationID,
		TenantID:      row.TenantID,
		Status:        provisioningdomain.ProvisioningConnectionStatus(row.Status),
		BaseURL:       row.BaseUrl,
		Credential: provisioningdomain.ProvisioningConnectionCredentialMetadata{
			CredentialID:   row.CredentialID,
			AuthMethod:     provisioningdomain.ProvisioningAuthMethod(row.AuthMethod),
			OAuth2TokenURL: row.CredentialOauth2TokenUrl,
			OAuth2ClientID: row.CredentialOauth2ClientID,
			OAuth2Scope:    row.CredentialOauth2Scope,
			CreatedAt:      row.CredentialCreatedAt,
			RotatedAt:      fromPgTimestamptz(row.CredentialRotatedAt),
		},
		Scope:                             provisioningdomain.ProvisioningScope(row.Scope),
		RateLimitPerMinute:                int(row.RateLimitPerMinute),
		MaxAttempts:                       int(row.MaxAttempts),
		NotificationEmail:                 fromPgText(row.NotificationEmail),
		QuarantineAfterConsecutiveFailure: int(row.QuarantineAfterConsecutiveFailures),
		Health:                            provisioningdomain.ProvisioningHealth(row.Health),
		ConsecutiveFailureCount:           int(row.ConsecutiveFailureCount),
		LastFullSyncAt:                    fromPgTimestamptz(row.LastFullSyncAt),
		QuarantinedAt:                     fromPgTimestamptz(row.QuarantinedAt),
		QuarantineReason:                  fromPgText(row.QuarantineReason),
		CreatedAt:                         row.CreatedAt,
		UpdatedAt:                         row.UpdatedAt,
	}
	if err := mapConnection(c, row.FeatureFlags, row.Capabilities, row.GroupPush, row.AttributeMappings, row.Matching, row.DeprovisionPolicy); err != nil {
		return nil, err
	}
	return c, nil
}

func (r *ProvisioningConnectionRepository) Find(ctx context.Context, tenantID, applicationID string) (*provisioningdomain.ProvisioningConnection, error) {
	if !sharedpg.IsUUIDText(applicationID) {
		return nil, nil
	}
	row, err := New(r.Pool).FindProvisioningConnection(ctx, FindProvisioningConnectionParams{
		TenantID:      tenantID,
		ApplicationID: applicationID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return mapFindConnection(row)
}

func (r *ProvisioningConnectionRepository) CredentialSecret(ctx context.Context, tenantID, applicationID string) (string, error) {
	if !sharedpg.IsUUIDText(applicationID) {
		return "", nil
	}
	secret, err := New(r.Pool).GetProvisioningConnectionSecret(ctx, GetProvisioningConnectionSecretParams{
		TenantID:      tenantID,
		ApplicationID: applicationID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return secret, err
}

func (r *ProvisioningConnectionRepository) Delete(ctx context.Context, tenantID, applicationID string) error {
	if !sharedpg.IsUUIDText(applicationID) {
		return nil
	}
	return New(r.Pool).DeleteProvisioningConnection(ctx, DeleteProvisioningConnectionParams{
		TenantID:      tenantID,
		ApplicationID: applicationID,
	})
}

func (r *ProvisioningConnectionRepository) ListAll(ctx context.Context, tenantID string) ([]*provisioningdomain.ProvisioningConnection, error) {
	rows, err := New(r.Pool).ListProvisioningConnectionsByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*provisioningdomain.ProvisioningConnection, 0, len(rows))
	for _, row := range rows {
		conn, err := mapListConnection(row)
		if err != nil {
			return nil, err
		}
		out = append(out, conn)
	}
	return out, nil
}

// RemoteResourceLinkRepository is the PostgreSQL ports.RemoteResourceLinkRepository.
type RemoteResourceLinkRepository struct{ Pool sharedpg.DB }

var _ provisioningports.RemoteResourceLinkRepository = (*RemoteResourceLinkRepository)(nil)

func (r *RemoteResourceLinkRepository) Find(ctx context.Context, connectionID string, sourceType provisioningdomain.ProvisioningSourceType, sourceID string) (*provisioningdomain.RemoteResourceLink, error) {
	row, err := New(r.Pool).FindRemoteResourceLink(ctx, FindRemoteResourceLinkParams{
		ConnectionID: connectionID,
		SourceType:   string(sourceType),
		SourceID:     sourceID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return mapLink(row), nil
}

func (r *RemoteResourceLinkRepository) ListByConnection(ctx context.Context, tenantID, connectionID string, sourceType provisioningdomain.ProvisioningSourceType) ([]*provisioningdomain.RemoteResourceLink, error) {
	rows, err := New(r.Pool).ListRemoteResourceLinksByConnection(ctx, ListRemoteResourceLinksByConnectionParams{
		TenantID: tenantID, ConnectionID: connectionID, SourceType: string(sourceType),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*provisioningdomain.RemoteResourceLink, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapLink(row))
	}
	return out, nil
}

func (r *RemoteResourceLinkRepository) ListByUser(ctx context.Context, tenantID string, connectionIDs []string, userID string) (map[string]*provisioningdomain.RemoteResourceLink, error) {
	rows, err := New(r.Pool).ListRemoteResourceLinksByUser(ctx, ListRemoteResourceLinksByUserParams{
		TenantID: tenantID, ConnectionIds: connectionIDs, UserID: userID,
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string]*provisioningdomain.RemoteResourceLink, len(rows))
	for _, row := range rows {
		out[row.ConnectionID] = mapLink(row)
	}
	return out, nil
}

func (r *RemoteResourceLinkRepository) Delete(ctx context.Context, connectionID string, sourceType provisioningdomain.ProvisioningSourceType, sourceID string) error {
	return New(r.Pool).DeleteRemoteResourceLink(ctx, DeleteRemoteResourceLinkParams{
		ConnectionID: connectionID, SourceType: string(sourceType), SourceID: sourceID,
	})
}

func mapLink(row *ProvisioningRemoteLink) *provisioningdomain.RemoteResourceLink {
	return &provisioningdomain.RemoteResourceLink{
		ConnectionID:      row.ConnectionID,
		TenantID:          row.TenantID,
		SourceType:        provisioningdomain.ProvisioningSourceType(row.SourceType),
		SourceID:          row.SourceID,
		RemoteID:          row.RemoteID,
		ExternalID:        row.ExternalID,
		ETag:              fromPgText(row.Etag),
		Active:            row.Active,
		LastSyncedVersion: row.LastSyncedVersion,
		UpdatedAt:         row.UpdatedAt,
	}
}

func (r *RemoteResourceLinkRepository) Upsert(ctx context.Context, link *provisioningdomain.RemoteResourceLink) error {
	return New(r.Pool).UpsertRemoteResourceLink(ctx, UpsertRemoteResourceLinkParams{
		ConnectionID:      link.ConnectionID,
		TenantID:          link.TenantID,
		SourceType:        string(link.SourceType),
		SourceID:          link.SourceID,
		RemoteID:          link.RemoteID,
		ExternalID:        link.ExternalID,
		Etag:              pgText(link.ETag),
		Active:            link.Active,
		LastSyncedVersion: link.LastSyncedVersion,
		UpdatedAt:         link.UpdatedAt,
	})
}

// ProvisioningTaskRepository is the PostgreSQL ports.ProvisioningTaskRepository.
type ProvisioningTaskRepository struct{ Pool sharedpg.DB }

var _ provisioningports.ProvisioningTaskRepository = (*ProvisioningTaskRepository)(nil)

func mapTask(row *ProvisioningTask) (*provisioningdomain.ProvisioningTask, error) {
	d := &provisioningdomain.ProvisioningTask{
		ID:            row.ID,
		TenantID:      row.TenantID,
		ConnectionID:  row.ConnectionID,
		SourceType:    provisioningdomain.ProvisioningSourceType(row.SourceType),
		SourceID:      row.SourceID,
		SourceVersion: row.SourceVersion,
		Operation:     provisioningdomain.ProvisioningOperation(row.Operation),
		Status:        provisioningdomain.ProvisioningTaskStatus(row.Status),
		JobID:         fromPgUUID(row.JobID),
		LastError:     fromPgText(row.LastError),
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
		CompletedAt:   fromPgTimestamptz(row.CompletedAt),
	}
	return d, d.Validate()
}

func (r *ProvisioningTaskRepository) Save(ctx context.Context, d *provisioningdomain.ProvisioningTask) (bool, error) {
	if err := d.Validate(); err != nil {
		return false, err
	}
	_, err := New(r.Pool).InsertProvisioningTask(ctx, InsertProvisioningTaskParams{
		ID:            d.ID,
		TenantID:      d.TenantID,
		ConnectionID:  d.ConnectionID,
		SourceType:    string(d.SourceType),
		SourceID:      d.SourceID,
		SourceVersion: d.SourceVersion,
		Operation:     string(d.Operation),
		Status:        string(d.Status),
		JobID:         pgUUID(d.JobID),
		LastError:     pgText(d.LastError),
		CreatedAt:     d.CreatedAt,
		UpdatedAt:     d.UpdatedAt,
		CompletedAt:   pgTimestamptz(d.CompletedAt),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (r *ProvisioningTaskRepository) Find(ctx context.Context, tenantID, taskID string) (*provisioningdomain.ProvisioningTask, error) {
	if !sharedpg.IsUUIDText(taskID) {
		return nil, nil
	}
	row, err := New(r.Pool).FindProvisioningTask(ctx, FindProvisioningTaskParams{
		TenantID: tenantID,
		ID:       taskID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return mapTask(row)
}

func (r *ProvisioningTaskRepository) ListByConnection(ctx context.Context, tenantID, connectionID string, status *provisioningdomain.ProvisioningTaskStatus, limit int) ([]*provisioningdomain.ProvisioningTask, error) {
	if !sharedpg.IsUUIDText(connectionID) {
		return nil, nil
	}
	var rows []*ProvisioningTask
	var err error
	if status != nil {
		rows, err = New(r.Pool).ListProvisioningTasksByConnectionAndStatus(ctx, ListProvisioningTasksByConnectionAndStatusParams{
			TenantID:     tenantID,
			ConnectionID: connectionID,
			Status:       string(*status),
			Limit:        int32(limit), //nolint:gosec // safe downcast
		})
	} else {
		rows, err = New(r.Pool).ListProvisioningTasksByConnection(ctx, ListProvisioningTasksByConnectionParams{
			TenantID:     tenantID,
			ConnectionID: connectionID,
			Limit:        int32(limit), //nolint:gosec // safe downcast
		})
	}
	if err != nil {
		return nil, err
	}
	out := make([]*provisioningdomain.ProvisioningTask, 0, len(rows))
	for _, row := range rows {
		d, err := mapTask(row)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// ListPageByConnection implements
// ports.ProvisioningTaskRepository.ListPageByConnection
// : keyset pagination ordered by (created_at, id) descending —
// matching ListByConnection's pre-existing "most recent first" order.
func (r *ProvisioningTaskRepository) ListPageByConnection(ctx context.Context, tenantID, connectionID string, status *provisioningdomain.ProvisioningTaskStatus, sourceType *provisioningdomain.ProvisioningSourceType, afterCreatedAt time.Time, afterID string, limit int) ([]*provisioningdomain.ProvisioningTask, error) {
	if !sharedpg.IsUUIDText(connectionID) {
		return nil, nil
	}
	q := New(r.Pool)
	filterStatus, filterSourceType := "", ""
	if status != nil {
		filterStatus = string(*status)
	}
	if sourceType != nil {
		filterSourceType = string(*sourceType)
	}
	var rows []*ProvisioningTask
	var err error
	first := afterCreatedAt.IsZero() && afterID == ""
	if first {
		rows, err = q.ListProvisioningTasksByConnectionPage(ctx, ListProvisioningTasksByConnectionPageParams{
			TenantID: tenantID, ConnectionID: connectionID, FilterStatus: filterStatus, FilterSourceType: filterSourceType,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	} else {
		rows, err = q.ListProvisioningTasksByConnectionPageAfter(ctx, ListProvisioningTasksByConnectionPageAfterParams{
			TenantID: tenantID, ConnectionID: connectionID, FilterStatus: filterStatus, FilterSourceType: filterSourceType,
			AfterCreatedAt: afterCreatedAt, AfterID: afterID,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	}
	if err != nil {
		return nil, err
	}
	out := make([]*provisioningdomain.ProvisioningTask, 0, len(rows))
	for _, row := range rows {
		d, err := mapTask(row)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func (r *ProvisioningTaskRepository) ListPageBeforeByConnection(ctx context.Context, tenantID, connectionID string, status *provisioningdomain.ProvisioningTaskStatus, sourceType *provisioningdomain.ProvisioningSourceType, beforeCreatedAt time.Time, beforeID string, limit int) ([]*provisioningdomain.ProvisioningTask, error) {
	if !sharedpg.IsUUIDText(connectionID) {
		return nil, nil
	}
	filterStatus, filterSourceType := "", ""
	if status != nil {
		filterStatus = string(*status)
	}
	if sourceType != nil {
		filterSourceType = string(*sourceType)
	}
	rows, err := New(r.Pool).ListProvisioningTasksByConnectionPageBefore(ctx, ListProvisioningTasksByConnectionPageBeforeParams{
		TenantID: tenantID, ConnectionID: connectionID, FilterStatus: filterStatus, FilterSourceType: filterSourceType,
		BeforeCreatedAt: beforeCreatedAt, BeforeID: beforeID,
		PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
	})
	if err != nil {
		return nil, err
	}
	slices.Reverse(rows)
	out := make([]*provisioningdomain.ProvisioningTask, 0, len(rows))
	for _, row := range rows {
		task, err := mapTask(row)
		if err != nil {
			return nil, err
		}
		out = append(out, task)
	}
	return out, nil
}

func (r *ProvisioningTaskRepository) ListUnenqueued(ctx context.Context, afterCreatedAt time.Time, afterID string, limit int) ([]*provisioningdomain.ProvisioningTask, error) {
	var cursor pgtype.Timestamptz
	if !afterCreatedAt.IsZero() {
		cursor = pgTimestamptz(&afterCreatedAt)
	}
	if afterID == "" {
		afterID = "00000000-0000-0000-0000-000000000000"
	}
	rows, err := New(r.Pool).ListUnenqueuedProvisioningTasks(ctx, ListUnenqueuedProvisioningTasksParams{
		AfterCreatedAt: cursor, AfterID: afterID,
		PageLimit: int32(limit), //nolint:gosec // 呼び出し元は正の小さなバッチ件数を渡す。
	})
	if err != nil {
		return nil, err
	}
	out := make([]*provisioningdomain.ProvisioningTask, 0, len(rows))
	for _, row := range rows {
		d, err := mapTask(row)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func (r *ProvisioningTaskRepository) AttachJob(ctx context.Context, tenantID, taskID, jobID string, previousJobID *string) (bool, error) {
	affected, err := New(r.Pool).AttachProvisioningTaskJob(ctx, AttachProvisioningTaskJobParams{
		TenantID:      tenantID,
		ID:            taskID,
		JobID:         pgUUIDVal(jobID),
		PreviousJobID: pgUUID(previousJobID),
	})
	return affected == 1, err
}

func (r *ProvisioningTaskRepository) UpdateStatus(ctx context.Context, tenantID, taskID string, status provisioningdomain.ProvisioningTaskStatus, lastError *string) (bool, error) {
	affected, err := New(r.Pool).UpdateProvisioningTaskStatus(ctx, UpdateProvisioningTaskStatusParams{
		TenantID:  tenantID,
		ID:        taskID,
		Status:    string(status),
		LastError: pgText(lastError),
	})
	return affected == 1, err
}

func (r *ProvisioningTaskRepository) Suspend(ctx context.Context, tenantID, taskID, jobID string) (bool, error) {
	affected, err := New(r.Pool).SuspendProvisioningTask(ctx, SuspendProvisioningTaskParams{
		TenantID: tenantID, ID: taskID, JobID: pgUUIDVal(jobID),
	})
	return affected == 1, err
}

func (r *ProvisioningTaskRepository) RetryDeadLetter(ctx context.Context, tenantID, taskID string) (bool, error) {
	if !sharedpg.IsUUIDText(taskID) {
		return false, nil
	}
	affected, err := New(r.Pool).RetryDeadLetterProvisioningTask(ctx, RetryDeadLetterProvisioningTaskParams{
		TenantID: tenantID,
		ID:       taskID,
	})
	return affected == 1, err
}

func (r *ProvisioningTaskRepository) ScheduleDeprovision(ctx context.Context, s *provisioningdomain.ScheduledDeprovision) (bool, error) {
	affected, err := New(r.Pool).InsertProvisioningScheduledDeprovision(ctx, InsertProvisioningScheduledDeprovisionParams{
		ID:            s.ID,
		TenantID:      s.TenantID,
		ConnectionID:  s.ConnectionID,
		UserID:        s.UserID,
		SourceVersion: s.SourceVersion,
		DueAt:         s.DueAt,
		CreatedAt:     s.CreatedAt,
		UpdatedAt:     s.UpdatedAt,
	})
	return affected == 1, err
}

func (r *ProvisioningTaskRepository) CancelScheduledDeprovisions(ctx context.Context, tenantID, connectionID, userID string, beforeVersion int64, now time.Time) (int, error) {
	affected, err := New(r.Pool).CancelProvisioningScheduledDeprovisions(ctx, CancelProvisioningScheduledDeprovisionsParams{
		Now:           now,
		TenantID:      tenantID,
		ConnectionID:  connectionID,
		UserID:        userID,
		BeforeVersion: beforeVersion,
	})
	return int(affected), err
}

func (r *ProvisioningTaskRepository) ListDueDeprovisions(ctx context.Context, now time.Time, limit int) ([]*provisioningdomain.ScheduledDeprovision, error) {
	rows, err := New(r.Pool).ListDueProvisioningScheduledDeprovisions(ctx, ListDueProvisioningScheduledDeprovisionsParams{
		Now:       now,
		PageLimit: int32(limit), //nolint:gosec // safe downcast
	})
	if err != nil {
		return nil, err
	}
	out := make([]*provisioningdomain.ScheduledDeprovision, 0, len(rows))
	for _, row := range rows {
		out = append(out, &provisioningdomain.ScheduledDeprovision{
			ID: row.ID, TenantID: row.TenantID, ConnectionID: row.ConnectionID, UserID: row.UserID,
			SourceVersion: row.SourceVersion, DueAt: row.DueAt, Status: provisioningdomain.ScheduledDeprovisionStatus(row.Status),
			TaskID: fromPgUUID(row.TaskID), CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
	}
	return out, nil
}

// MaterializeDeprovision は予約の遷移とプロビジョニングタスクの挿入を一文で行う。プロビジョニングタスクの内容は予約の行から
// 組み立てるため、d からは識別子と作成時刻だけを使う。
func (r *ProvisioningTaskRepository) MaterializeDeprovision(ctx context.Context, s *provisioningdomain.ScheduledDeprovision, d *provisioningdomain.ProvisioningTask) (bool, error) {
	if err := d.Validate(); err != nil {
		return false, err
	}
	materialized, err := New(r.Pool).MaterializeProvisioningScheduledDeprovision(ctx, MaterializeProvisioningScheduledDeprovisionParams{
		TaskID:   pgUUIDVal(d.ID),
		Now:      d.CreatedAt,
		TenantID: s.TenantID,
		ID:       s.ID,
	})
	return materialized == 1, err
}

func (r *ProvisioningConnectionRepository) ListTenantsWithActiveConnections(ctx context.Context) ([]string, error) {
	return New(r.Pool).ListTenantsWithActiveProvisioningConnections(ctx)
}

func mapFullResync(row *ProvisioningFullResync) *provisioningdomain.FullResync {
	return &provisioningdomain.FullResync{
		ID: row.ID, TenantID: row.TenantID, ConnectionID: row.ConnectionID, Status: provisioningdomain.FullResyncStatus(row.Status),
		TotalTasks: int(row.TotalTasks), SucceededCount: int(row.SucceededCount), FailedCount: int(row.FailedCount),
		StartedAt: row.StartedAt, CompletedAt: fromPgTimestamptz(row.CompletedAt),
	}
}

func (r *ProvisioningTaskRepository) StartFullResync(ctx context.Context, fr *provisioningdomain.FullResync, tasks []*provisioningdomain.ProvisioningTask) (int, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (int, error) {
		bound := &ProvisioningTaskRepository{Pool: sharedpg.BindTransaction(tx)}
		if err := bound.SaveFullResync(ctx, fr); err != nil {
			return 0, err
		}
		created := 0
		for _, task := range tasks {
			saved, err := bound.SaveFullResyncTask(ctx, fr.ID, task)
			if err != nil {
				return 0, err
			}
			if saved {
				created++
			}
		}
		connections := &ProvisioningConnectionRepository{Pool: bound.Pool}
		_, err := connections.Update(ctx, fr.TenantID, fr.ConnectionID, func(current *provisioningdomain.ProvisioningConnection) (*string, error) {
			current.LastFullSyncAt = new(fr.StartedAt)
			return nil, nil
		})
		return created, err
	})
}

func (r *ProvisioningTaskRepository) SaveFullResync(ctx context.Context, fr *provisioningdomain.FullResync) error {
	return New(r.Pool).InsertProvisioningFullResync(ctx, InsertProvisioningFullResyncParams{
		ID: fr.ID, TenantID: fr.TenantID, ConnectionID: fr.ConnectionID, Status: string(fr.Status),
		TotalTasks:     int32(fr.TotalTasks),     //nolint:gosec // safe downcast
		SucceededCount: int32(fr.SucceededCount), //nolint:gosec // safe downcast
		FailedCount:    int32(fr.FailedCount),    //nolint:gosec // safe downcast
		StartedAt:      fr.StartedAt, CompletedAt: pgTimestamptz(fr.CompletedAt),
	})
}

// SaveFullResyncTask はプロビジョニングタスクの挿入と関連付けを一文で行う。d の job_id、last_error、completed_at は
// 作成直後のプロビジョニングタスクには無いので書き込まない。
func (r *ProvisioningTaskRepository) SaveFullResyncTask(ctx context.Context, fullResyncID string, d *provisioningdomain.ProvisioningTask) (bool, error) {
	if err := d.Validate(); err != nil {
		return false, err
	}
	linked, err := New(r.Pool).InsertProvisioningFullResyncTask(ctx, InsertProvisioningFullResyncTaskParams{
		FullResyncID: fullResyncID, ID: d.ID, TenantID: d.TenantID, ConnectionID: d.ConnectionID,
		SourceType: string(d.SourceType), SourceID: d.SourceID, SourceVersion: d.SourceVersion,
		Operation: string(d.Operation), Status: string(d.Status), CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	})
	return linked == 1, err
}

func (r *ProvisioningTaskRepository) FindFullResyncByTask(ctx context.Context, tenantID, taskID string) (*provisioningdomain.FullResync, error) {
	row, err := New(r.Pool).FindProvisioningFullResyncByTask(ctx, FindProvisioningFullResyncByTaskParams{TenantID: tenantID, TaskID: taskID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return mapFullResync(row), nil
}

func (r *ProvisioningTaskRepository) TallyFullResync(ctx context.Context, tenantID, fullResyncID string) (provisioningdomain.FullResyncTally, error) {
	row, err := New(r.Pool).TallyProvisioningFullResync(ctx, TallyProvisioningFullResyncParams{TenantID: tenantID, FullResyncID: fullResyncID})
	if err != nil {
		return provisioningdomain.FullResyncTally{}, err
	}
	return provisioningdomain.FullResyncTally{Succeeded: int(row.Succeeded), Failed: int(row.Failed)}, nil
}

func (r *ProvisioningTaskRepository) CompleteFullResync(ctx context.Context, fr *provisioningdomain.FullResync) (bool, error) {
	completed, err := New(r.Pool).CompleteProvisioningFullResync(ctx, CompleteProvisioningFullResyncParams{
		TenantID: fr.TenantID, ID: fr.ID,
		SucceededCount: int32(fr.SucceededCount), //nolint:gosec // safe downcast
		FailedCount:    int32(fr.FailedCount),    //nolint:gosec // safe downcast
		CompletedAt:    pgTimestamptz(fr.CompletedAt),
	})
	return completed == 1, err
}

func (r *ProvisioningTaskRepository) ListUnsettledByConnection(ctx context.Context, tenantID, connectionID string, sourceType provisioningdomain.ProvisioningSourceType) ([]*provisioningdomain.ProvisioningTask, error) {
	rows, err := New(r.Pool).ListUnsettledProvisioningTasksByConnection(ctx, ListUnsettledProvisioningTasksByConnectionParams{
		TenantID: tenantID, ConnectionID: connectionID, SourceType: string(sourceType),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*provisioningdomain.ProvisioningTask, 0, len(rows))
	for _, row := range rows {
		d, err := mapTask(row)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func (r *ProvisioningTaskRepository) LatestUserStops(ctx context.Context, tenantID string, connectionIDs []string, userID string, sinceVersion int64) (map[string]*provisioningdomain.ProvisioningTask, error) {
	rows, err := New(r.Pool).ListLatestUserStopTasks(ctx, ListLatestUserStopTasksParams{
		TenantID: tenantID, ConnectionIds: connectionIDs, UserID: userID, SinceVersion: sinceVersion,
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string]*provisioningdomain.ProvisioningTask, len(rows))
	for _, row := range rows {
		task, err := mapTask(row)
		if err != nil {
			return nil, err
		}
		out[task.ConnectionID] = task
	}
	return out, nil
}
