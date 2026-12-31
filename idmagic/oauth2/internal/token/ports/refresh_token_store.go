package ports

import (
	"context"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
)

type RefreshTokenStore interface {
	FindByHash(ctx context.Context, hash string) (*oauthdomain.RefreshTokenRecord, error)
	// Create は新しいリフレッシュトークンを保存する。同じ ID の行があれば失敗し、失効した記録を変えない。
	Create(ctx context.Context, rec *oauthdomain.RefreshTokenRecord) error
	// Rotate は parentId を rotated にしつつ新レコードを atomic に保存。
	// 親が Rotated、Revoked、または存在しない場合は新レコードを保存せず (nil, nil) を返す。
	// エラーはストレージ障害だけに使う。
	Rotate(ctx context.Context, parentID string, newRec *oauthdomain.RefreshTokenRecord) (*oauthdomain.RefreshTokenRecord, error)
	// RevokeFamily は family 内のまだ Revoked でない RefreshTokenRecord を Revoked にし、
	// この呼び出しで新たに Revoked へ遷移した TokenID の一覧を返す。既に Revoked だった
	// 行は含めないので、繰り返し呼んでも同じ id を返さない (呼び出し側が TokenRevoked を
	// token ごとに一度だけ発行できる)。
	RevokeFamily(ctx context.Context, familyID string) ([]string, error)
	// RevokeBySid は、テナントの sid (OIDC session id) を共有する全 family/client の RefreshTokenRecord を
	// Revoked にする。繰り返しても同じ結果になる。戻った後に、並行な Rotate の子は有効なまま残らない。
	RevokeBySid(ctx context.Context, tenantID, sid string) error
	// RevokeForGrant は、利用者がクライアントに与えたすべての family を Revoked にし、この呼び出しで
	// 新たに Revoked へ遷移した TokenID の一覧を返す。戻った後に、並行な Rotate の子は有効なまま残らない。
	RevokeForGrant(ctx context.Context, tenantID, userID, clientID string) ([]string, error)
	// DeleteAllForSub は anonymize cascade から呼ばれる。
	// 対象 sub の RefreshToken を物理削除する。
	DeleteAllForSub(ctx context.Context, sub string) error
}
