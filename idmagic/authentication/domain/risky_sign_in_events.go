package domain

import "time"

// RiskySignInConfirmedSafe は、管理者がリスクのあるサインインを本人のものと確認したことを記録する。
type RiskySignInConfirmedSafe struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	UserID        string    `json:"userId"`
	ActorUserID   string    `json:"actorUserId"`
	RiskySignInID string    `json:"riskySignInId"`
}

func (e *RiskySignInConfirmedSafe) EventType() string     { return "RiskySignInConfirmedSafe" }
func (e *RiskySignInConfirmedSafe) OccurredAt() time.Time { return e.At }

// RiskySignInConfirmedCompromised は、管理者がリスクのあるサインインを本人のものでないと確認したことを
// 記録する。User のセッションの終了は、セッションごとの SessionEnded が別に残る。
type RiskySignInConfirmedCompromised struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	UserID        string    `json:"userId"`
	ActorUserID   string    `json:"actorUserId"`
	RiskySignInID string    `json:"riskySignInId"`
}

func (e *RiskySignInConfirmedCompromised) EventType() string {
	return "RiskySignInConfirmedCompromised"
}
func (e *RiskySignInConfirmedCompromised) OccurredAt() time.Time { return e.At }
