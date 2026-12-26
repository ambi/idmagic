package proxy_http

import "net/http"

// Router は要求の経路から上流のハンドラーを選ぶ (REQ-MCPGATEWAY-022)。経路は起動時に重ならないことを確かめてある。
type Router struct {
	handlers []*Handler
}

// NewRouter は上流ごとのハンドラーを束ねる。
func NewRouter(handlers ...*Handler) *Router {
	return &Router{handlers: handlers}
}

// ServeHTTP は経路が一致する上流のハンドラーへ渡し、どの上流にも当たらない要求を評価せずに 404 で拒否する。
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if handler := r.route(req.URL.Path, req.URL.EscapedPath()); handler != nil {
		handler.ServeHTTP(w, req)
		return
	}
	http.NotFound(w, req)
}

func (r *Router) route(path, escaped string) *Handler {
	if path == metadataPath {
		// 経路のないメタデータは、上流が一つだけのときだけ一つに決まる (REQ-MCPGATEWAY-005)。
		if len(r.handlers) == 1 {
			return r.handlers[0]
		}
		return nil
	}
	for _, handler := range r.handlers {
		if escaped == handler.path || path == metadataPath+handler.path {
			return handler
		}
	}
	return nil
}

// WriteUnavailable は、設定を確かめられず要求を解釈していないときの応答を書く (REQ-MCPGATEWAY-031)。
func WriteUnavailable(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, nil, codeUnavailable, "gateway settings are unavailable", nil)
}
