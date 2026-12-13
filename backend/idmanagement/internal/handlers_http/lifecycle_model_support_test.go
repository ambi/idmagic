package handlers_http_test

// 状態遷移表から予測するモデルベースのテストが共有する補助を置く。

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// idmRefusalOf は、拒否の応答を表と同じ `<状態コード> <エラーコード>` の書式で返す。成功なら空を返す。
func idmRefusalOf(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	if response.Code < http.StatusBadRequest {
		return ""
	}
	return fmt.Sprintf("%d %s", response.Code, idmProblemCode(t, response))
}
