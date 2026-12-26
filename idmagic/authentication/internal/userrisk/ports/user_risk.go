// Package ports は、解消していない利用者のリスクの保存の契約を持つ。
package ports

import (
	"context"
	"time"

	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

// Reason は利用者のリスクを高めた理由である。
type Reason string

const (
	LeakedCredentials         Reason = "leaked_credentials"
	AdminConfirmedCompromised Reason = "admin_confirmed_compromised"
)

// UserRisk は一人の User の解消していないリスクである。Reasons は重複のない昇順の並びである。
type UserRisk struct {
	TenantID  string
	UserID    string
	Level     policydomain.SignInRiskLevel
	Reasons   []Reason
	UpdatedAt time.Time
}

// Repository は User ごとに一件の利用者のリスクを持つ。記録がないことは、リスクがないことを表す。
type Repository interface {
	// Find は記録を返す。なければ nil を返す。
	Find(ctx context.Context, tenantID, userID string) (*UserRisk, error)
	// Raise は、水準を記録との最大に、理由を記録との和にして確定する。どちらも変わらなければ、
	// 時刻も変えずに nil を返す。並行する Raise のどちらの理由も失わない。
	Raise(ctx context.Context, risk UserRisk) (*UserRisk, error)
	// Clear は記録を消し、消した記録を返す。なければ nil を返す。
	Clear(ctx context.Context, tenantID, userID string) (*UserRisk, error)
	// DeleteAllForSub は User の完全削除が呼ぶ。
	DeleteAllForSub(ctx context.Context, userID string) error
}
