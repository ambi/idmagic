package management_http

import (
	"bytes"
	"html"
	"io/fs"
	"net/http"
	"path"
)

// servePage は、files にあるビルド済みの画面を返す。画面ごとに URL の深さが違うので、資産の URL を絶対の経路にする。
func servePage(w http.ResponseWriter, files fs.FS, basePath string) {
	content, err := fs.ReadFile(files, "dist/index.html")
	if err != nil {
		// 画面をビルドせずに go build した実行ファイルである。管理 API とゲートウェイの働きは変わらない。
		http.Error(w, "this binary was built without the administration screen; build it with: mise run build-mcp-gateway", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(bytes.ReplaceAll(content, []byte("{{base}}"), []byte(html.EscapeString(basePath))))
}

// assets は、画面が読むスクリプトとスタイルだけを配る。
func assets(files fs.FS) http.HandlerFunc {
	contentTypes := map[string]string{".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8"}
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		contentType := contentTypes[path.Ext(name)]
		content, err := fs.ReadFile(files, "dist/assets/"+name)
		if contentType == "" || err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(content) //nolint:gosec // 要求が選べるのは埋め込んだファイルだけで、要求の値を本文に写さない。
	}
}
