package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
)

// 保存先などの依存も空にして、失効の未配線をほかの依存へのアクセスより前に拒否することを確かめる。
// 最初の保存やイベントへ進めば panic となるため、セッションを失効させてからの拒否では通らない。
// 資格情報を変える操作は、保存先が失効も一緒に確定するので、この依存を持たない。
//
//spec:covers REQ-AUTHENTICATION-028: 全セッションの失効が、端末の失効の依存を必須にし、未配線では作用の前に拒否する。
func TestRevokingAllSessionsRefusesWithoutADeviceRevoker(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		run  func() error
	}{
		{"本人による全セッションの失効", func() error {
			return sessionusecases.RevokeOtherSessions(ctx, sessionusecases.SessionDeps{}, "alice", "current", now)
		}},
		{"管理者による全セッションの失効", func() error {
			return sessionusecases.AdminRevokeUserSessions(ctx, sessionusecases.SessionDeps{}, "admin", "alice", now)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(); !errors.Is(err, trusteddeviceusecases.ErrTrustedDeviceRevokerMissing) {
				t.Fatalf("error=%v, want ErrTrustedDeviceRevokerMissing", err)
			}
		})
	}
}
