package ports

import (
	"context"
	"encoding/json"
	"time"
)

// WebAuthnSession は、開始から完了までの間に保持する WebAuthn のセレモニーの状態である。
// Payload は WebAuthn の実装が直列化した JSON で、ストアは中身を解釈せずにそのまま保存する。
type WebAuthnSession struct {
	Payload json.RawMessage
}

// WebAuthnSessionStore は WebAuthn ceremony の challenge を短命に
// 保持する ephemeral store。登録は sub、ログインは pending login session id
// をキーにする。Take は一度きり (取得と同時に削除) の消費で replay を防ぐ。
type WebAuthnSessionStore interface {
	// Replace は key の進行中の要求を置き換える。最後に始めた要求だけを有効にするため、前の値は引き継がない。
	Replace(ctx context.Context, key string, session WebAuthnSession, expiresAt time.Time) error
	// Take は key に対応するセッションを取り出し、同時に削除する。無いか now で期限切れなら (nil, nil)。
	Take(ctx context.Context, key string, now time.Time) (*WebAuthnSession, error)
}
