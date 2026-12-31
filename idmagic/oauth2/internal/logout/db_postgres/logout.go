package db_postgres

import (
	"context"
	"errors"
	"time"
	"uuid"

	oauth2pg "github.com/ambi/idmagic/idmagic/oauth2/internal/db_postgres"
	logoutdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/logout/domain"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ClientSessionStore struct{ Pool sharedpg.DB }

func (s *ClientSessionStore) DeleteForClient(ctx context.Context, tenantID, clientID string) error {
	return oauth2pg.New(s.Pool).DeleteClientSessionsForClient(ctx, oauth2pg.DeleteClientSessionsForClientParams{TenantID: tenantID, ClientID: clientID})
}

func (s *ClientSessionStore) Upsert(ctx context.Context, session *logoutdomain.ClientSession) error {
	return oauth2pg.New(s.Pool).UpsertClientSession(ctx, oauth2pg.UpsertClientSessionParams{
		TenantID: session.TenantID, Sid: session.Sid, ClientID: session.ClientID,
		FirstIssuedAt: session.FirstIssuedAt, LastIssuedAt: session.LastIssuedAt,
	})
}

func (s *ClientSessionStore) ListBySid(ctx context.Context, tenantID, sid string) ([]*logoutdomain.ClientSession, error) {
	rows, err := oauth2pg.New(s.Pool).ListClientSessionsBySid(ctx, oauth2pg.ListClientSessionsBySidParams{TenantID: tenantID, Sid: sid})
	if err != nil {
		return nil, err
	}
	result := make([]*logoutdomain.ClientSession, 0, len(rows))
	for _, row := range rows {
		result = append(result, &logoutdomain.ClientSession{TenantID: row.TenantID, Sid: row.Sid, ClientID: row.ClientID, FirstIssuedAt: row.FirstIssuedAt, LastIssuedAt: row.LastIssuedAt})
	}
	return result, nil
}

type NotificationStore struct{ Pool sharedpg.DB }

func (s *NotificationStore) Create(ctx context.Context, notification *logoutdomain.LogoutNotification) error {
	jobID, err := nullableUUID(notification.JobID)
	if err != nil {
		return err
	}
	return oauth2pg.New(s.Pool).CreateLogoutNotification(ctx, oauth2pg.CreateLogoutNotificationParams{
		ID: notification.ID, TenantID: notification.TenantID, Sid: notification.Sid,
		ClientID: notification.ClientID, LogoutTokenJti: notification.LogoutTokenJTI,
		TargetUri: notification.TargetURI, State: string(notification.State), Attempts: notification.Attempts,
		LastError: nullableText(notification.LastError), JobID: jobID, CreatedAt: notification.CreatedAt,
		DeliveredAt: nullableTime(notification.DeliveredAt),
		Subject:     textOrNull(notification.Subject), Issuer: textOrNull(notification.Issuer),
		SigningAlgorithm: textOrNull(string(notification.SigningAlgorithm)),
	})
}

func (s *NotificationStore) ListUndispatched(ctx context.Context, after *logoutdomain.LogoutNotification, limit int) ([]*logoutdomain.LogoutNotification, error) {
	params := oauth2pg.ListUndispatchedLogoutNotificationsParams{AfterID: uuid.Nil().String(), PageLimit: int32(limit)} //nolint:gosec // G115: 呼び出し側が固定する小さな件数である。
	if after != nil {
		params.AfterCreatedAt, params.AfterID = after.CreatedAt, after.ID
	}
	rows, err := oauth2pg.New(s.Pool).ListUndispatchedLogoutNotifications(ctx, params)
	if err != nil {
		return nil, err
	}
	notifications := make([]*logoutdomain.LogoutNotification, 0, len(rows))
	for _, row := range rows {
		notifications = append(notifications, notificationFromRow(row))
	}
	return notifications, nil
}

func (s *NotificationStore) LinkJob(ctx context.Context, tenantID, id, jobID string) (bool, error) {
	job, err := nullableUUID(&jobID)
	if err != nil {
		return false, err
	}
	rows, err := oauth2pg.New(s.Pool).LinkLogoutNotificationJob(ctx, oauth2pg.LinkLogoutNotificationJobParams{TenantID: tenantID, ID: id, JobID: job})
	return rows == 1, err
}

func (s *NotificationStore) RecordAttempt(ctx context.Context, notification *logoutdomain.LogoutNotification) (bool, error) {
	rows, err := oauth2pg.New(s.Pool).RecordLogoutNotificationAttempt(ctx, oauth2pg.RecordLogoutNotificationAttemptParams{
		TenantID: notification.TenantID, ID: notification.ID, State: string(notification.State),
		Attempts: notification.Attempts, LastError: nullableText(notification.LastError),
		DeliveredAt: nullableTime(notification.DeliveredAt),
	})
	return rows == 1, err
}

func (s *NotificationStore) FindByID(ctx context.Context, tenantID, id string) (*logoutdomain.LogoutNotification, error) {
	row, err := oauth2pg.New(s.Pool).FindLogoutNotificationByID(ctx, oauth2pg.FindLogoutNotificationByIDParams{TenantID: tenantID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return notificationFromRow(row), nil
}

func notificationFromRow(row *oauth2pg.Oauth2LogoutNotification) *logoutdomain.LogoutNotification {
	return &logoutdomain.LogoutNotification{
		ID: row.ID, TenantID: row.TenantID, Sid: row.Sid, ClientID: row.ClientID,
		LogoutTokenJTI: row.LogoutTokenJti, TargetURI: row.TargetUri,
		State: logoutdomain.LogoutNotificationState(row.State), Attempts: row.Attempts,
		LastError: textPointer(row.LastError), JobID: uuidPointer(row.JobID),
		CreatedAt: row.CreatedAt, DeliveredAt: timePointer(row.DeliveredAt),
		Subject: row.Subject.String, Issuer: row.Issuer.String,
		SigningAlgorithm: signingdomain.SignatureAlgorithm(row.SigningAlgorithm.String),
	}
}

// textOrNull は、空の文字列を値なしとして保存する。
func textOrNull(value string) pgtype.Text { return pgtype.Text{String: value, Valid: value != ""} }

func nullableText(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}

func nullableUUID(value *string) (pgtype.UUID, error) {
	if value == nil {
		return pgtype.UUID{}, nil
	}
	var result pgtype.UUID
	if err := result.Scan(*value); err != nil {
		return pgtype.UUID{}, err
	}
	return result, nil
}

func nullableTime(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}

func textPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func uuidPointer(value pgtype.UUID) *string {
	if !value.Valid {
		return nil
	}
	converted := sharedpg.UUIDString(value)
	return &converted
}

func timePointer(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}
