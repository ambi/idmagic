package ports

import (
	"context"
	"time"
)

// Logout は、ログアウトで失効させるログインセッションである。Issuer は、連携先へ送る通知の発行者である。
type Logout struct {
	TenantID  string
	SessionID string
	Subject   string
	Issuer    string
	At        time.Time
}

// LogoutRevoker は、ログアウトの失効と、連携先への通知の記録を一緒に確定する境界である。
// 失効だけが確定すると、連携先に利用者のセッションが残り、後から通知する手掛かりもない。
type LogoutRevoker interface {
	// RevokeForLogout は SessionStore.Revoke と同じ規則で失効させ、この呼び出しが失効させたときだけ通知を残す。
	RevokeForLogout(ctx context.Context, logout Logout) (revoked bool, err error)
}
