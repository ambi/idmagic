package db_memory

import (
	"context"
	"sync"
	"time"

	"github.com/ambi/idmagic/backend/shared/kernel"
	sharedmem "github.com/ambi/idmagic/backend/shared/storage/db_memory"

	sessiondomain "github.com/ambi/idmagic/backend/authentication/session/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// =====================================================================
// SessionStore (Authentication) — PostgreSQL 実装と同じ contract を持つ in-memory 版
// (wi-253)。有効性判定は domain.LoginSession.Active に委ね、失効は tombstone
// (Revoke) で物理削除しない。
// =====================================================================

type SessionStore struct {
	mu       sync.Mutex
	sessions map[string]*sessiondomain.LoginSession
}

func NewSessionStore() *SessionStore {
	return &SessionStore{sessions: map[string]*sessiondomain.LoginSession{}}
}

func (s *SessionStore) Save(_ context.Context, sess *sessiondomain.LoginSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sharedmem.DefaultScope(&sess.TenantID, kernel.DefaultTenantID)
	stored := *sess
	// 失効は Revoke だけが記録する。失効前に読んだ値の書き戻しが、並行の失効を取り消さないようにする。
	// サインインのリスクは一次認証の時点の値で、書き戻しでは変えない (PostgreSQL と同じ)。
	if existing, ok := s.sessions[sess.ID]; ok {
		stored.RevokedAt, stored.RevokeReason = existing.RevokedAt, existing.RevokeReason
		stored.SignInRiskLevel, stored.SignInRiskSignals = existing.SignInRiskLevel, existing.SignInRiskSignals
	} else {
		stored.RevokedAt, stored.RevokeReason = nil, nil
	}
	s.sessions[sess.ID] = &stored
	return nil
}

// inTenant はリクエストのテナントに属する行だけを対象とする。PostgreSQL 実装は
// すべての lookup と更新を tenant_id で絞るので、この判定を持たない in-memory 版は
// 同じ contract を名乗れない。判定の両側とも空のテナントは既定テナントへ寄せるため、
// テナントを立てない呼び出し元から見た振る舞いは変わらない。
func inTenant(ctx context.Context, sess *sessiondomain.LoginSession) bool {
	tenantID := sess.TenantID
	sharedmem.DefaultScope(&tenantID, kernel.DefaultTenantID)
	return tenantID == tenantports.TenantID(ctx)
}

// Find は有効な (未失効・未期限切れ) セッションだけを返す fail-closed な解決用 lookup。
func (s *SessionStore) Find(ctx context.Context, id string, now time.Time) (*sessiondomain.LoginSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok || !inTenant(ctx, sess) || !sess.Active(now) {
		return nil, nil
	}
	return sess, nil
}

// FindOwned は失効・期限切れを含めて対象の所有者確認に使う lookup。
func (s *SessionStore) FindOwned(ctx context.Context, id, userID string) (*sessiondomain.LoginSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok || !inTenant(ctx, sess) || sess.UserID != userID {
		return nil, nil
	}
	return sess, nil
}

func (s *SessionStore) Revoke(ctx context.Context, id string, reason spec.SessionEndReason, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.sessions[id]; ok && inTenant(ctx, sess) {
		return sess.Revoke(reason, now), nil
	}
	return false, nil
}

// CountActive は tenantID の有効なセッションを、確認待ちを含めて数える。
func (s *SessionStore) CountActive(_ context.Context, tenantID string, now time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int64
	for _, sess := range s.sessions {
		sessTenant := sess.TenantID
		sharedmem.DefaultScope(&sessTenant, kernel.DefaultTenantID)
		if sessTenant == tenantID && sess.Active(now) {
			count++
		}
	}
	return count, nil
}

func (s *SessionStore) Touch(ctx context.Context, id string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.sessions[id]; ok && inTenant(ctx, sess) {
		sess.Touch(now)
	}
	return nil
}

func (s *SessionStore) ListBySub(ctx context.Context, sub string, now time.Time) ([]*sessiondomain.LoginSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []*sessiondomain.LoginSession{}
	for _, sess := range s.sessions {
		if inTenant(ctx, sess) && sess.UserID == sub && !sess.AuthenticationPending && sess.Active(now) {
			out = append(out, sess)
		}
	}
	return out, nil
}

func (s *SessionStore) DeleteAllForSub(ctx context.Context, sub string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, sess := range s.sessions {
		if inTenant(ctx, sess) && sess.UserID == sub {
			delete(s.sessions, id)
		}
	}
	return nil
}

// DeleteExpiredBatch は expires_at が cutoff より前の行を最大 limit 件まで物理削除する
// housekeeping cleanup 用の primitive (wi-253 Plan §7)。
func (s *SessionStore) DeleteExpiredBatch(_ context.Context, cutoff time.Time, limit int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	deleted := 0
	for id, sess := range s.sessions {
		if deleted >= limit {
			break
		}
		if sess.ExpiresAt.Before(cutoff) {
			delete(s.sessions, id)
			deleted++
		}
	}
	return deleted, nil
}
