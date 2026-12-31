package ports

import (
	"context"
	"errors"
	"time"

	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// ErrMfaFactorExists は、同じ利用者と種類の要素がすでにあることを表す。
var ErrMfaFactorExists = errors.New("the mfa factor already exists")

// ErrTOTPStepConsumed は、コードのステップが受付済みか古いか、要素がすでにないことを表す。
var ErrTOTPStepConsumed = errors.New("the totp step has already been accepted")

type MfaFactorRepository interface {
	ListBySub(ctx context.Context, sub string) ([]*totpdomain.MfaFactor, error)
	Find(ctx context.Context, sub string, factorType spec.MfaFactorType) (*totpdomain.MfaFactor, error)
	// Create は新しい要素を登録する。同じ利用者と種類の要素があれば ErrMfaFactorExists を返し、その要素を変えない。
	Create(ctx context.Context, factor *totpdomain.MfaFactor) error
	// ConsumeTOTPStep は step が最後に受け付けたステップより新しいときだけ、step と使用時刻を
	// 記録して true を返す。比較と記録は不可分で、並行に呼んでも同じ step で true になるのは
	// 一度だけである。使用済みか古い step、または要素がなければ false を返す。
	ConsumeTOTPStep(ctx context.Context, sub string, step int64, now time.Time) (bool, error)
	Delete(ctx context.Context, sub string, factorType spec.MfaFactorType) error
	// DeleteAllForSub は anonymize cascade から呼ばれる。
	// 対象 sub の MFA factor をすべて物理削除する。
	DeleteAllForSub(ctx context.Context, sub string) error
}
