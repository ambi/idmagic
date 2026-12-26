package domain

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"time"
)

// ClientSecretCredential は client_secret の保存単位。平文は一切保持しない。
// ExpiresAt は rotation overlap の終了、RevokedAt は fail-close の即時失効を表す。
type ClientSecretCredential struct {
	ID         string     `json:"id"`
	ClientID   string     `json:"client_id"`
	SecretHash string     `json:"-"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

type ClientSecretCredentialStatus string

const (
	ClientSecretCredentialActive  ClientSecretCredentialStatus = "active"
	ClientSecretCredentialExpired ClientSecretCredentialStatus = "expired"
	ClientSecretCredentialRevoked ClientSecretCredentialStatus = "revoked"
)

func (c ClientSecretCredential) IsActiveAt(now time.Time) bool {
	return c.StatusAt(now) == ClientSecretCredentialActive
}

func (c ClientSecretCredential) StatusAt(now time.Time) ClientSecretCredentialStatus {
	if c.RevokedAt != nil {
		return ClientSecretCredentialRevoked
	}
	if c.ExpiresAt != nil && !now.Before(*c.ExpiresAt) {
		return ClientSecretCredentialExpired
	}
	return ClientSecretCredentialActive
}

func HashClientSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// AcceptsClientSecret は、トークンエンドポイントがこのシークレットでクライアントを認証するかを返す。
// credential table 未移行の既存 client は legacy hash を読み続ける。全 credential を照合してから
// 結果を判定し、active credential の数による早期 return を避ける。
func (c *OAuth2Client) AcceptsClientSecret(credentials []ClientSecretCredential, secret string, now time.Time) bool {
	matched := false
	for _, credential := range credentials {
		verified := VerifyClientSecret(secret, credential.SecretHash)
		matched = matched || (credential.IsActiveAt(now) && verified)
	}
	if len(credentials) == 0 && c.ClientSecretHash != nil {
		matched = VerifyClientSecret(secret, *c.ClientSecretHash)
	}
	return matched
}

func VerifyClientSecret(secret, encodedHash string) bool {
	actual := HashClientSecret(secret)
	if len(actual) != len(encodedHash) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(actual), []byte(encodedHash)) == 1
}
