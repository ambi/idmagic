package server_http

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

// referenceClasses は生成物に並べるクラスの順序。捨てられる順、つまり縮退の
// ステージが早い順に並べる。読み手が最初に知りたいのは「何が最初に落ちるか」である。
var referenceClasses = declaredReferenceClasses

// RenderPriorityClassReference renders the operator-facing route priority
// reference from the assembled router and the classification the admission
// middleware actually applies. Nothing here is hand-kept: the routes come from
// Register and the classes from ClassifyRoute, so the document cannot drift
// from the behaviour it describes without `mise run check-route-reference`
// failing (REQ-SYSTEM-019).
//
// It exists because the classification is otherwise readable only as an
// ordered prefix table in Go, where answering "which class is this route in"
// means resolving rule precedence by hand — and getting that wrong is
// invisible until the process saturates.
func RenderPriorityClassReference() string {
	routes := map[support.PriorityClass]map[string]map[string]struct{}{}
	for _, route := range echoRoutes() {
		class := ClassifyRoute(route.Path)
		path := referencePath(route.Path)
		if routes[class] == nil {
			routes[class] = map[string]map[string]struct{}{}
		}
		if routes[class][path] == nil {
			routes[class][path] = map[string]struct{}{}
		}
		routes[class][path][route.Method] = struct{}{}
	}

	var b strings.Builder
	b.WriteString("# 経路の優先度リファレンス\n\n")
	b.WriteString("この文書は、組み立て済みのルーターと、流入制御のミドルウェアが適用する優先度の分類から\n")
	b.WriteString("`mise run generate-route-reference` が生成する。手で編集しない。\n")
	b.WriteString("この文書と分類が食い違うと `mise run check-route-reference` が失敗する。\n\n")
	b.WriteString("API プロセスが飽和すると、優先度の低いクラスから順にリクエストを拒否し、503、`Retry-After`、\n")
	b.WriteString("`urn:idmagic:error:service_overloaded` の Problem Details を返す。\n")
	b.WriteString("拒否は経路の振り分けの後、どのハンドラーよりも前に起きるので、拒否したリクエストは状態を変えない。\n")
	b.WriteString("閾値、デフォルト値、運用上の理由は `docs/modules/system/decisions.md` にあり、\n")
	b.WriteString("それらが実装するロードシェディング順序は `docs/design/performance/capacity.md` が規範として定める。\n\n")
	b.WriteString("接頭辞なしと `/realms/{tenant_id}/…` の下の両方から到達できる経路は一度だけ載せる。\n")
	b.WriteString("どちらの形も同じクラスに属する。\n\n")

	b.WriteString("## クラス\n\n")
	b.WriteString("| クラス | ロードシェディングのステージ | 同時実行数の上限 | 飽和したときの動作 |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	for _, entry := range referenceClasses {
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", entry.class, entry.stage, entry.limitKey, entry.behavior)
	}

	b.WriteString("\n## 分類規則\n\n")
	b.WriteString("パラメーター名を `{}` に揃え、`/realms/{}` の接頭辞を除いたパスへ、表の上から順に適用する。最初に一致した規則を使い、メソッドでは分けない。\n")
	b.WriteString("接頭辞一致は、そのパス自体か `/` で区切られた配下だけに一致する。どの規則にも一致しない経路は未分類として検査が拒否する。\n\n")
	b.WriteString("| 順序 | パス | 一致方式 | クラス |\n| --- | --- | --- | --- |\n")
	for i, rule := range routeClassRules {
		match := "接頭辞"
		if rule.exact {
			match = "完全一致"
		}
		fmt.Fprintf(&b, "| %d | `%s` | %s | `%s` |\n", i+1, rule.path, match, rule.class)
	}

	for _, entry := range referenceClasses {
		paths := routes[entry.class]
		fmt.Fprintf(&b, "\n## `%s`\n\n", entry.class)
		if len(paths) == 0 {
			b.WriteString("このクラスに属する経路はない。\n")
			continue
		}
		fmt.Fprintf(&b, "経路の数：%d\n\n", len(paths))
		b.WriteString("| 経路 | メソッド |\n")
		b.WriteString("| --- | --- |\n")
		for _, path := range slices.Sorted(maps.Keys(paths)) {
			methods := slices.Sorted(maps.Keys(paths[path]))
			fmt.Fprintf(&b, "| `%s` | %s |\n", path, strings.Join(methods, ", "))
		}
	}
	return b.String()
}

func ValidatePriorityClassCoverage() error {
	return validatePriorityClassCoverage(echoRoutes())
}

func validatePriorityClassCoverage(routes []echo.RouteInfo) error {
	var unclassified []string
	for _, route := range routes {
		if route.Method != echo.RouteNotFound && ClassifyRoute(route.Path) == support.ClassUnclassified {
			unclassified = append(unclassified, route.Method+" "+route.Path)
		}
	}
	if len(unclassified) > 0 {
		slices.Sort(unclassified)
		return fmt.Errorf("unclassified routes: %s", strings.Join(unclassified, ", "))
	}
	return nil
}

// echoRoutes assembles the router with no dependencies and returns the routes
// it registered. Deps only decides what a handler can do, never which routes
// exist, so a zero value enumerates the same set production serves — the same
// assumption TestAssembledRoutesMatchGeneratedOpenAPI already relies on.
func echoRoutes() []echo.RouteInfo {
	e := echo.New()
	Register(e, Deps{})
	assembled := make([]echo.RouteInfo, 0, len(e.Router().Routes()))
	for _, route := range e.Router().Routes() {
		// echo v5.3+ auto-registers an implicit not-found route per group; it
		// is router bookkeeping, not an API operation.
		if route.Method == echo.RouteNotFound {
			continue
		}
		assembled = append(assembled, route)
	}
	return assembled
}

// referencePath renders one route pattern for the generated document: the
// tenant path prefix removed, and echo's `:name` parameters written the way the
// generated OpenAPI writes them.
func referencePath(pattern string) string {
	path := strings.TrimPrefix(pattern, "/realms/:tenant_id")
	if path == "" {
		path = "/"
	}
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		if after, ok := strings.CutPrefix(segment, ":"); ok {
			segments[i] = "{" + after + "}"
		}
	}
	return strings.Join(segments, "/")
}
