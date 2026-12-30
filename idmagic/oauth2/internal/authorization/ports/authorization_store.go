package ports

import (
	"context"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

type AuthorizationRequestStore interface {
	// Create は新しい認可の要求を保存する。同じ識別子の行があれば失敗し、その行を変えない。
	Create(ctx context.Context, req *oauthdomain.AuthorizationRequest) error
	Find(ctx context.Context, id string) (*oauthdomain.AuthorizationRequest, error)
	UpdateState(ctx context.Context, id string, state spec.AuthorizationCodeFlowState) error
	AttachAuthentication(ctx context.Context, id, sub string, authTime int64, amr []string, acr, sid string) error
	// ReplaceScope は、認証した主体の割当に絞ったスコープで要求のスコープを置き換える (REQ-OAUTH2-124)。
	ReplaceScope(ctx context.Context, id, scope string) error
	// SetPendingResponse は form_post で返す応答のパラメーターを保存する。
	SetPendingResponse(ctx context.Context, id string, parameters map[string]string) error
	// TakePendingResponse は保存した応答のパラメーターを原子的に取り出して消す。なければ nil。
	// 並行に呼ばれても、一つの応答を返すのは一度だけである。
	TakePendingResponse(ctx context.Context, id string) (map[string]string, error)
}

type AuthorizationCodeStore interface {
	// Create は新しい認可コードを保存する。同じコードの行があれば失敗し、使用済みの記録を変えない。
	Create(ctx context.Context, code *oauthdomain.AuthorizationCodeRecord) error
	Find(ctx context.Context, code string) (*oauthdomain.AuthorizationCodeRecord, error)
	// Redeem は code を atomic に redeemed にする。既に redeemed なら nil。
	Redeem(ctx context.Context, code string, now time.Time) (*oauthdomain.AuthorizationCodeRecord, error)
	// MarkExpired は state='issued' の code を atomic に expired にする。
	// 既に redeemed または expired なら何もせず nil を返す (再提示の replay 検出は
	// 呼び出し側が別に行うので、ここでは issued からの遷移だけを扱う)。
	MarkExpired(ctx context.Context, code string) (*oauthdomain.AuthorizationCodeRecord, error)
	// LinkFamily は成功交換時の refresh family を逆引きインデックスに紐付ける。
	LinkFamily(ctx context.Context, code, familyID string) error
	// LinkAccessToken は成功交換で発行したアクセストークンの jti を code に紐付ける。
	// code がなければエラーを返す。
	LinkAccessToken(ctx context.Context, code, jti string) error
}

type PARStore interface {
	// Create は新しい PAR の記録を保存する。同じ識別子の行があれば失敗し、その行を変えない。
	Create(ctx context.Context, rec *oauthdomain.PARRecord) error
	Find(ctx context.Context, requestURI string) (*oauthdomain.PARRecord, error)
	// Consume は now で期限内かつ未使用の要求を使用済みにして返す。なければ nil を返す。
	Consume(ctx context.Context, requestURI string, now time.Time) (*oauthdomain.PARRecord, error)
}
