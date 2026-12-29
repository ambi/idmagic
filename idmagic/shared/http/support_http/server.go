package support_http

import (
	"net/netip"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/labstack/echo/v5"
)

// ServerConfig は、経路を登録する前に Echo へ入れる設定である。
type ServerConfig struct {
	TrustedProxies []netip.Prefix
	// Admission は飽和時の入場制御の上限 (REQ-SYSTEM-018)。Enabled が false のゼロ値では
	// 何も拒否しないので、Classify と Metrics は使われない。
	Admission AdmissionBudget
	Classify  RouteClassifier
	Metrics   AdmissionMetrics
	Contract  *spec.RuntimeContract
}

// ConfigureServer は、どの経路にも共通する Echo の設定を入れる。
//
// 組み立て地点の経路の登録と、一つのモジュールの経路だけを組み立てるテストがこの関数を
// 共有する。テスト側で設定を書き写すと、エラーの写像や非推奨の通知が製品と食い違っても
// テストからは見えない。
func ConfigureServer(e *echo.Echo, config ServerConfig) {
	e.IPExtractor = ClientIPExtractor(config.TrustedProxies)
	// エラーレスポンスの既定形式 (Problem Details) と型付きエラーの写像は経路の
	// 組み立てに属する。ここで入れないと、ハンドラのテストが本番と別のエラー経路を
	// 通ってしまい、500 に落ちる分類漏れがテストからは見えない。ログとメトリクスを
	// 持つ版は、起動時に cmd がこの後で差し替える。
	e.HTTPErrorHandler = ErrorHandler(nil, nil)
	// 入場制御は routing の後、どのハンドラーよりも前に立つ (REQ-SYSTEM-018)。
	// 経路を分類するのにルートパターンが要るので routing より後で、拒否した要求が
	// 状態を一切変えないためにハンドラーより前でなければならない。組み立ての側に
	// 置くのは、E2E がこの配線ごと通るようにするためである。
	e.Use(AdmissionMiddleware(config.Admission, config.Classify, config.Metrics))
	e.Use(DeprecationHeadersMiddleware(config.Contract))
	// 文字列の検査は本文を読むので、拒否する要求の本文を読まない入場制御より内側に置く。
	e.Use(InputTextMiddleware)
}

// RegisterTenantRoutes は、テナント単位の経路をテナントの二つの正規ロケーションへ登録し、
// path style のグループを返す。
//
// subdomain style は origin 直下の bare path、path style は /realms/{realm} 配下であり、
// どちらか一方だけが有効になる。到達経路と endpoint_style の一致は、渡されたテナントの
// 解決の middleware が確かめる。
func RegisterTenantRoutes(e *echo.Echo, hostTenant, pathTenant echo.MiddlewareFunc, register func(*echo.Group)) *echo.Group {
	register(e.Group("", hostTenant))
	pathGroup := e.Group("/realms/:tenant_id", pathTenant)
	register(pathGroup)
	return pathGroup
}
