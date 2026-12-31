package ports

import (
	"context"
	"time"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
)

// PasswordChange は、本人によるパスワードの変更として一緒に確定する作用である。
type PasswordChange struct {
	UserID string
	Now    time.Time
	// Apply は、行を固定して読み直した最新の User に新しいパスワードを当てる。外部の作用を起こさない。
	Apply userports.UserChange
	// PasswordEncoded はパスワード履歴へ追加する encoded hash である。
	PasswordEncoded string
}

// PasswordChangeStore は、User、パスワード履歴、変更前のトークンの失効を一つのトランザクションで確定する境界である。
type PasswordChangeStore interface {
	// ApplyChange は保存した User を返す。User がなければ何も変えずに nil を返す。
	ApplyChange(ctx context.Context, change PasswordChange) (*userdomain.User, error)
}
