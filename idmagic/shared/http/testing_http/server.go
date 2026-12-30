// Package testing_http は、一つのモジュールの経路だけを、組み立て地点と同じ Echo の設定で
// 組み立てるテスト用の部品である。
//
// 組み立て地点の `server_http.Register` は全モジュールを結線するので、それを通すテストは
// 全モジュールに依存し、どのモジュールを変えてもビルドし直される。モジュールに閉じた HTTP の
// 振る舞いは、ここでそのモジュールの経路の登録だけを載せて確かめる。
//
// 経路の外側の設定（エラーの写像、入場制御、非推奨の通知、二つのテナントのロケーション）は
// `support_http` の関数を `Register` と共有し、書き写さない。テナントの解決はモジュールである
// Tenancy が持つので、呼び出し側が middleware を渡す。
//
// 組み立て地点に残すテストの基準は docs/development/testing-http.md の「組み立て地点のテスト」が定める。
package testing_http

import (
	"github.com/labstack/echo/v5"

	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// NewServer は、組み立て地点と同じ Echo の設定を入れ、register が登録する経路を、
// テナントの二つの正規ロケーションへ載せたサーバーを返す。
//
// hostTenant と pathTenant は、Tenancy の HTTPMiddleware が返すテナントの解決である。
func NewServer(hostTenant, pathTenant echo.MiddlewareFunc, register func(*echo.Group)) *echo.Echo {
	e := echo.New()
	support.ConfigureServer(e, support.ServerConfig{Contract: spec.CurrentRuntimeContract()})
	support.RegisterTenantRoutes(e, hostTenant, pathTenant, register)
	return e
}
