// refresh token の domain。ローテーション + ファミリー失効の基盤。
package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"slices"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/security/entropy"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

const (
	refreshTokenBytes       = 48
	refreshTokenTTL         = 14 * 24 * time.Hour
	refreshTokenAbsoluteTTL = 30 * 24 * time.Hour
)

type GeneratedRefreshToken struct {
	Token  string
	Record *RefreshTokenRecord
}

func HashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ExchangeScopes は、認可コードか device_code の交換で付与するスコープと、リフレッシュトークンを
// 発行するかを返す。発行は refresh_token のグラントを許可したクライアントの offline_access に限る。
// グラントのないクライアントのリフレッシュトークンはトークンエンドポイントが拒否して使えないので、
// 付与するスコープからも offline_access を除く。scopes は書き換えない。
func ExchangeScopes(grants []spec.GrantType, scopes []string) (granted []string, refresh bool) {
	if !slices.Contains(grants, spec.GrantRefreshToken) {
		return slices.DeleteFunc(slices.Clone(scopes), func(scope string) bool { return scope == "offline_access" }), false
	}
	return scopes, slices.Contains(scopes, "offline_access")
}

func GenerateInitialRefreshToken(clientID, sub string, scopes []string, sc *SenderConstraint, sid, resource *string, now time.Time, random entropy.Source) (*GeneratedRefreshToken, error) {
	b := make([]byte, refreshTokenBytes)
	if err := random.Read(b); err != nil {
		return nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	familyID, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	rec := &RefreshTokenRecord{
		ID:                id,
		Hash:              HashRefreshToken(token),
		FamilyID:          familyID,
		ClientID:          clientID,
		UserID:            sub,
		Scopes:            scopes,
		IssuedAt:          now,
		ExpiresAt:         now.Add(refreshTokenTTL),
		AbsoluteExpiresAt: now.Add(refreshTokenAbsoluteTTL),
		SenderConstraint:  sc,
		Sid:               sid,
		Resource:          resource,
	}
	if err := rec.Validate(); err != nil {
		return nil, err
	}
	return &GeneratedRefreshToken{Token: token, Record: rec}, nil
}

func RotateRefreshToken(parent *RefreshTokenRecord, now time.Time, random entropy.Source) (*GeneratedRefreshToken, error) {
	b := make([]byte, refreshTokenBytes)
	if err := random.Read(b); err != nil {
		return nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	// expires_at は短い方を採用 (absolute_expires_at で打ち切り)。
	expires := now.Add(refreshTokenTTL)
	if expires.After(parent.AbsoluteExpiresAt) {
		expires = parent.AbsoluteExpiresAt
	}
	parentID := parent.ID
	rec := &RefreshTokenRecord{
		ID:                id,
		TenantID:          parent.TenantID,
		Hash:              HashRefreshToken(token),
		FamilyID:          parent.FamilyID,
		ParentID:          &parentID,
		ClientID:          parent.ClientID,
		UserID:            parent.UserID,
		Scopes:            parent.Scopes,
		IssuedAt:          now,
		ExpiresAt:         expires,
		AbsoluteExpiresAt: parent.AbsoluteExpiresAt,
		SenderConstraint:  parent.SenderConstraint,
		Sid:               parent.Sid,
		Resource:          parent.Resource,
		AuthTime:          parent.AuthTime,
		AMR:               slices.Clone(parent.AMR),
		ACR:               parent.ACR,
	}
	if err := rec.Validate(); err != nil {
		return nil, err
	}
	return &GeneratedRefreshToken{Token: token, Record: rec}, nil
}

func IsRefreshTokenReplay(rec *RefreshTokenRecord) bool {
	return rec.Rotated || rec.Revoked
}

func IsRefreshTokenAbsoluteExpired(rec *RefreshTokenRecord, now time.Time) bool {
	return !now.Before(rec.AbsoluteExpiresAt)
}
