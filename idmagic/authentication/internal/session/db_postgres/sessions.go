package db_postgres

import (
	"context"
	"errors"
	"time"

	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// defaultSessionListLimit は ListBySub の先頭ページ件数。repository contract は
// continuation cursor (auth_time, id) を表現できる keyset index を使うが、self-service
// UI の初期実装は先頭ページだけを利用する。
const defaultSessionListLimit = 50

// SessionRepository (Authentication) — PostgreSQL を LoginSession の単一正本とする。
// tenant scoping は他の authentication postgres repository と同じ
// 慣習に合わせ、呼び出し側の ctx から tenantports.TenantID で取得する。
// セッション ID は Cookie やパスから届くので、UUID でなければ存在しない行として扱う。
type SessionRepository struct {
	Pool sharedpg.DB
	// RevokeTokensInTx は、失効と一緒に確定する、セッションで発行したトークンの失効である。
	// 所有者の OAuth2 を知らずに済むよう、組み立て地点が結ぶ。nil ならセッションだけを失効させる。
	RevokeTokensInTx RevokeSessionTokensInTx
}

// RevokeSessionTokensInTx は、ログインセッション sid で発行したトークンを tx の中で失効させる。
type RevokeSessionTokensInTx func(ctx context.Context, tx pgx.Tx, tenantID, sid string) error

func (r *SessionRepository) queries() *Queries { return New(r.Pool) }

func (r *SessionRepository) Create(ctx context.Context, sess *sessiondomain.LoginSession) error {
	if err := sess.Validate(); err != nil {
		return err
	}
	pendingPurpose := sess.PendingPurpose
	if pendingPurpose == "" {
		pendingPurpose = sessiondomain.LoginPendingNone
	}
	return r.queries().CreateAuthenticationSession(ctx, CreateAuthenticationSessionParams{
		ID:                    sess.ID,
		TenantID:              sess.TenantID,
		UserID:                sess.UserID,
		AuthTime:              sess.AuthTime,
		Amr:                   sess.AMR,
		Acr:                   sess.ACR,
		AuthenticationPending: sess.AuthenticationPending,
		PendingPurpose:        string(pendingPurpose),
		EnrollmentDeadline:    timestamptzOrNil(sess.EnrollmentDeadline),
		EnrollmentBypassID:    uuidOrNil(sess.EnrollmentBypassID),
		StepUpAt:              sess.StepUpAt,
		SignInRiskLevel:       pgtype.Text{String: sess.SignInRiskLevel, Valid: sess.SignInRiskLevel != ""},
		SignInRiskSignals:     signalsOrEmpty(sess.SignInRiskSignals),
		ExpiresAt:             sess.ExpiresAt,
	})
}

// Update は行を FOR UPDATE で固定して読み直し、change を当てて同じトランザクションで保存する。
// 固定を待つ間に失効した行は条件に合わなくなるので、失効したセッションには change を当てない。
func (r *SessionRepository) Update(ctx context.Context, sessionID string, now time.Time, change sessionports.SessionChange) (*sessiondomain.LoginSession, error) {
	if !sharedpg.IsUUIDText(sessionID) {
		return nil, nil
	}
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*sessiondomain.LoginSession, error) {
		q := New(tx)
		row, err := q.FindActiveAuthenticationSessionForUpdate(ctx, FindActiveAuthenticationSessionForUpdateParams{
			ID: sessionID, TenantID: tenantports.TenantID(ctx), ExpiresAt: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		session, err := sessionFromActiveRow((*FindActiveAuthenticationSessionRow)(row))
		if err != nil {
			return nil, err
		}
		changed, err := change(session)
		if err != nil {
			return nil, err
		}
		if !changed {
			return session, nil
		}
		if err := session.Validate(); err != nil {
			return nil, err
		}
		if err := q.UpdateAuthenticationSession(ctx, UpdateAuthenticationSessionParams{
			ID: row.ID, TenantID: row.TenantID,
			Amr:                   session.AMR,
			Acr:                   session.ACR,
			AuthenticationPending: session.AuthenticationPending,
			PendingPurpose:        string(session.PendingPurpose),
			EnrollmentDeadline:    timestamptzOrNil(session.EnrollmentDeadline),
			EnrollmentBypassID:    uuidOrNil(session.EnrollmentBypassID),
			StepUpAt:              session.StepUpAt,
			ExpiresAt:             session.ExpiresAt,
		}); err != nil {
			return nil, err
		}
		return session, nil
	})
}

// signalsOrEmpty は NOT NULL の配列の列へ nil を渡さない。
func signalsOrEmpty(signals []string) []string {
	if signals == nil {
		return []string{}
	}
	return signals
}

// signalsOrNil は空の配列を nil に戻し、保存の前の値と往復で一致させる。
func signalsOrNil(signals []string) []string {
	if len(signals) == 0 {
		return nil
	}
	return signals
}

func (r *SessionRepository) Find(ctx context.Context, sessionID string, now time.Time) (*sessiondomain.LoginSession, error) {
	if !sharedpg.IsUUIDText(sessionID) {
		return nil, nil
	}
	row, err := r.queries().FindActiveAuthenticationSession(ctx, FindActiveAuthenticationSessionParams{
		ID:        sessionID,
		TenantID:  tenantports.TenantID(ctx),
		ExpiresAt: now,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return sessionFromActiveRow(row)
}

func (r *SessionRepository) FindOwned(ctx context.Context, sessionID, userID string) (*sessiondomain.LoginSession, error) {
	if !sharedpg.IsUUIDText(sessionID) || !sharedpg.IsUUIDText(userID) {
		return nil, nil
	}
	row, err := r.queries().FindOwnedAuthenticationSession(ctx, FindOwnedAuthenticationSessionParams{
		ID:       sessionID,
		TenantID: tenantports.TenantID(ctx),
		UserID:   userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return sessionFromOwnedRow(row)
}

func (r *SessionRepository) Revoke(ctx context.Context, sessionID string, reason spec.SessionEndReason, now time.Time) (bool, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (bool, error) {
		return r.revokeInTx(ctx, tx, sessionID, reason, now)
	})
}

// revokeInTx は、セッションとそのトークンを tx の中で失効させる。セッションが失効済みか掃除済みでもトークンを
// 失効させるので、トークンだけが残っていても、やり直しで失効する。
func (r *SessionRepository) revokeInTx(ctx context.Context, tx pgx.Tx, sessionID string, reason spec.SessionEndReason, now time.Time) (bool, error) {
	if !sharedpg.IsUUIDText(sessionID) {
		return false, nil
	}
	revoked, err := New(tx).RevokeAuthenticationSession(ctx, RevokeAuthenticationSessionParams{
		ID:           sessionID,
		TenantID:     tenantports.TenantID(ctx),
		RevokeReason: pgtype.Text{String: string(reason), Valid: true},
		RevokedAt:    pgtype.Timestamptz{Time: now, Valid: true},
	})
	if err != nil {
		return false, err
	}
	if r.RevokeTokensInTx != nil && reason.WithdrawsTokens() {
		if err := r.RevokeTokensInTx(ctx, tx, tenantports.TenantID(ctx), sessionID); err != nil {
			return false, err
		}
	}
	return revoked > 0, nil
}

// CountActive は、再集計が置き換える使用量の行と同じ tenantID の有効なセッションを数える。
func (r *SessionRepository) CountActive(ctx context.Context, tenantID string, now time.Time) (int64, error) {
	return r.queries().CountActiveAuthenticationSessions(ctx, CountActiveAuthenticationSessionsParams{
		TenantID: tenantID, ExpiresAt: now,
	})
}

func (r *SessionRepository) Touch(ctx context.Context, sessionID string, now time.Time) error {
	if !sharedpg.IsUUIDText(sessionID) {
		return nil
	}
	cutoff := now.Add(-sessiondomain.LoginSessionTouchInterval)
	return r.queries().TouchAuthenticationSession(ctx, TouchAuthenticationSessionParams{
		ID:           sessionID,
		TenantID:     tenantports.TenantID(ctx),
		LastSeenAt:   now,
		LastSeenAt_2: cutoff,
	})
}

func (r *SessionRepository) ListBySub(ctx context.Context, sub string, now time.Time) ([]*sessiondomain.LoginSession, error) {
	if !sharedpg.IsUUIDText(sub) {
		return []*sessiondomain.LoginSession{}, nil
	}
	rows, err := r.queries().ListActiveAuthenticationSessionsByUser(ctx, ListActiveAuthenticationSessionsByUserParams{
		TenantID:  tenantports.TenantID(ctx),
		UserID:    sub,
		ExpiresAt: now,
		Limit:     defaultSessionListLimit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*sessiondomain.LoginSession, 0, len(rows))
	for _, row := range rows {
		session := &sessiondomain.LoginSession{
			ID: row.ID, TenantID: row.TenantID, UserID: row.UserID, AuthTime: row.AuthTime,
			AMR: row.Amr, ACR: row.Acr, AuthenticationPending: row.AuthenticationPending,
			PendingPurpose:     sessiondomain.LoginPendingPurpose(row.PendingPurpose),
			EnrollmentDeadline: timestamptzPtr(row.EnrollmentDeadline), EnrollmentBypassID: uuidPtr(row.EnrollmentBypassID),
			StepUpAt: row.StepUpAt, ExpiresAt: row.ExpiresAt, LastSeenAt: row.LastSeenAt,
			SignInRiskLevel: row.SignInRiskLevel.String, SignInRiskSignals: signalsOrNil(row.SignInRiskSignals),
			RevokedAt: timestamptzPtr(row.RevokedAt), RevokeReason: sessionEndReasonPtr(row.RevokeReason),
		}
		if err := session.Validate(); err != nil {
			return nil, err
		}
		out = append(out, session)
	}
	return out, nil
}

func (r *SessionRepository) DeleteAllForSub(ctx context.Context, sub string) error {
	if !sharedpg.IsUUIDText(sub) {
		return nil
	}
	return r.queries().DeleteAllAuthenticationSessionsForUser(ctx, DeleteAllAuthenticationSessionsForUserParams{
		TenantID: tenantports.TenantID(ctx),
		UserID:   sub,
	})
}

func (r *SessionRepository) DeleteExpiredBatch(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	deleted, err := r.queries().DeleteExpiredAuthenticationSessionsBatch(ctx, DeleteExpiredAuthenticationSessionsBatchParams{
		ExpiresAt: cutoff,
		Limit:     int32(limit), //nolint:gosec // G115: limit is a small housekeeping batch size, well under int32 max
	})
	return int(deleted), err
}

func sessionEndReasonPtr(t pgtype.Text) *spec.SessionEndReason {
	if !t.Valid {
		return nil
	}
	r := spec.SessionEndReason(t.String)
	return &r
}

func sessionFromActiveRow(row *FindActiveAuthenticationSessionRow) (*sessiondomain.LoginSession, error) {
	session := &sessiondomain.LoginSession{
		ID: row.ID, TenantID: row.TenantID, UserID: row.UserID, AuthTime: row.AuthTime,
		AMR: row.Amr, ACR: row.Acr, AuthenticationPending: row.AuthenticationPending,
		PendingPurpose:     sessiondomain.LoginPendingPurpose(row.PendingPurpose),
		EnrollmentDeadline: timestamptzPtr(row.EnrollmentDeadline), EnrollmentBypassID: uuidPtr(row.EnrollmentBypassID),
		StepUpAt: row.StepUpAt, ExpiresAt: row.ExpiresAt, LastSeenAt: row.LastSeenAt,
		SignInRiskLevel: row.SignInRiskLevel.String, SignInRiskSignals: signalsOrNil(row.SignInRiskSignals),
		RevokedAt: timestamptzPtr(row.RevokedAt), RevokeReason: sessionEndReasonPtr(row.RevokeReason),
	}
	return session, session.Validate()
}

func sessionFromOwnedRow(row *FindOwnedAuthenticationSessionRow) (*sessiondomain.LoginSession, error) {
	session := &sessiondomain.LoginSession{
		ID: row.ID, TenantID: row.TenantID, UserID: row.UserID, AuthTime: row.AuthTime,
		AMR: row.Amr, ACR: row.Acr, AuthenticationPending: row.AuthenticationPending,
		PendingPurpose:     sessiondomain.LoginPendingPurpose(row.PendingPurpose),
		EnrollmentDeadline: timestamptzPtr(row.EnrollmentDeadline), EnrollmentBypassID: uuidPtr(row.EnrollmentBypassID),
		StepUpAt: row.StepUpAt, ExpiresAt: row.ExpiresAt, LastSeenAt: row.LastSeenAt,
		SignInRiskLevel: row.SignInRiskLevel.String, SignInRiskSignals: signalsOrNil(row.SignInRiskSignals),
		RevokedAt: timestamptzPtr(row.RevokedAt), RevokeReason: sessionEndReasonPtr(row.RevokeReason),
	}
	return session, session.Validate()
}
