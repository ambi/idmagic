package handlers_http_test

// 状態遷移表から予測するモデルベースのテストが共有する補助を置く。

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ambi/idmagic/backend/shared/testing_statematrix"
)

// idmRefusalOf は、拒否の応答を表と同じ `<状態コード> <エラーコード>` の書式で返す。成功なら空を返す。
func idmRefusalOf(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	if response.Code < http.StatusBadRequest {
		return ""
	}
	return fmt.Sprintf("%d %s", response.Code, idmProblemCode(t, response))
}

// requireKnownCells は、既知の食い違いの一覧のキーが表のセルを指すことを確かめる。キーはセルの
// String() で、条件の作り方を分けるときは `／<作り方>` を続ける。表の書き換えで消えたセルの項目が
// 残ると、食い違いの記録だけが残って何も確かめなくなるので、失敗させる。
func requireKnownCells[V any](t *testing.T, machine testing_statematrix.Machine, divergences map[string]V) {
	t.Helper()
	cells := map[string]bool{}
	for _, cell := range machine.Cells() {
		cells[cell.String()] = true
	}
	for key := range divergences {
		cell, _, _ := strings.Cut(key, "／")
		if !cells[cell] {
			t.Fatalf("既知の食い違いの項目 %q が指すセルが表にない", key)
		}
	}
}
