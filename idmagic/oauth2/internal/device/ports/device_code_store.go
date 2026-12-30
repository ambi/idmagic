package ports

import (
	"context"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
)

type DeviceCodeStore interface {
	// Create は新しいデバイス認可を保存する。同じ識別子の行があれば失敗し、その行を変えない。
	Create(ctx context.Context, rec *oauthdomain.DeviceAuthorization) error
	FindByDeviceCodeHash(ctx context.Context, hash string) (*oauthdomain.DeviceAuthorization, error)
	FindByUserCode(ctx context.Context, userCode string) (*oauthdomain.DeviceAuthorization, error)
	// Update は保存先の最新の記録を change に渡し、change が返した記録を同じ確定の中で保存して返す。
	// 先に読んだ記録を保存しないので、その後に確定した承認、拒否、ポーリングを書き戻さない。
	// 記録がなければ change を呼ばずに (nil, nil) を返し、change がエラーを返せば何も保存しない。
	// change の中からこのストアを呼ばない。
	Update(ctx context.Context, deviceCodeHash string, change func(*oauthdomain.DeviceAuthorization) (*oauthdomain.DeviceAuthorization, error)) (*oauthdomain.DeviceAuthorization, error)
	Exchange(ctx context.Context, deviceCodeHash string) (*oauthdomain.DeviceAuthorization, error)
	// DeleteAllForSub は anonymize cascade から呼ばれる。
	// 対象 sub に既に紐付いた DeviceAuthorization を物理削除する。
	DeleteAllForSub(ctx context.Context, sub string) error
}
