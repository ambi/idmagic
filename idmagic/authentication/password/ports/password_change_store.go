package ports

import (
	"context"
	"time"

	trusteddevicedomain "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/domain"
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

// PasswordChangeResult は、確定した変更の結果である。
type PasswordChangeResult struct {
	// User は、新しいパスワードで保存した User である。
	User *userdomain.User
	// RevokedDevices は、この変更が失効させた信頼済みデバイスである。
	RevokedDevices []*trusteddevicedomain.TrustedDevice
}

// PasswordChangeStore は、User、パスワード履歴、変更前のトークンと信頼済みデバイスの失効を
// 一つのトランザクションで確定する境界である。
type PasswordChangeStore interface {
	// ApplyChange は、User がなければ何も変えずに nil を返す。
	ApplyChange(ctx context.Context, change PasswordChange) (*PasswordChangeResult, error)
}
