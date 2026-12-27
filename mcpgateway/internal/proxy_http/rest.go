package proxy_http

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	mcpgatewaydomain "github.com/ambi/idmagic/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp"
)

const (
	restTimeout       = 120 * time.Second
	restResponseLimit = 16 << 20
)

func (h *Handler) prepareREST(w http.ResponseWriter, record *requestRecord, message mcpgatewaydomain.Message) bool {
	if message.Method == mcp.MethodToolsList && message.HasCursor {
		writeError(w, http.StatusOK, message.ID, mcp.CodeInvalidParams, "the REST tool list has no pages", nil)
		return false
	}
	if message.Method != mcp.MethodToolsCall {
		return true
	}
	index := slices.IndexFunc(h.options.REST, func(tool mcp.RESTTool) bool { return tool.Name == message.ToolName })
	if index == -1 {
		writeError(w, http.StatusOK, message.ID, mcp.CodeInvalidParams, "unknown tool", nil)
		return false
	}
	request, err := h.options.REST[index].Request(h.options.Upstream.String(), message.Arguments)
	if err != nil {
		writeError(w, http.StatusOK, message.ID, mcp.CodeInvalidParams, "invalid tool arguments", nil)
		return false
	}
	record.rest = &request
	return true
}

// serveLocal は上流の MCP サーバーを持たない入口（REST の上流と集約）で、ツールの呼び出しのほかの方法に手元で答える。
func (h *Handler) serveLocal(w http.ResponseWriter, r *http.Request, record *requestRecord, message mcpgatewaydomain.Message, scopes []string, body []byte) {
	record.outcome = outcomePermitted
	if message.Notification() {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	result := map[string]any{}
	switch message.Method {
	case mcp.MethodToolsList:
		var tools any
		if len(h.options.Members) != 0 {
			tools = h.aggregatedTools(r, record, scopes, body)
		} else {
			tools = h.restDefinitions(scopes)
		}
		result = map[string]any{"tools": tools, "ttlMs": 0, "cacheScope": "private"}
	case "server/discover":
		result = map[string]any{
			"resultType": "complete", "supportedVersions": []string{mcp.ProtocolVersion},
			"capabilities": map[string]any{"tools": map[string]any{}}, "ttlMs": 0, "cacheScope": "private",
			"_meta": map[string]any{"io.modelcontextprotocol/serverInfo": map[string]any{"name": "idmagic-mcp-gateway", "version": "1"}},
		}
	case "initialize":
		result = map[string]any{
			"protocolVersion": message.Version, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": "idmagic-mcp-gateway", "version": "1"},
		}
	}
	writeRESTResult(w, message.ID, result)
}

func (h *Handler) restDefinitions(scopes []string) []map[string]any {
	tools := []map[string]any{}
	for _, tool := range h.options.REST {
		if h.options.Rules.Permits(tool.Name, h.options.Scopes, scopes) {
			tools = append(tools, tool.Definition())
		}
	}
	return tools
}

func (h *Handler) forwardREST(w http.ResponseWriter, r *http.Request, record *requestRecord) {
	in := record.rest
	request, err := http.NewRequestWithContext(r.Context(), in.Method, in.URL, bytes.NewReader(in.Body))
	if err != nil {
		h.upstreamFailed(w, r, errors.New("REST request could not be created"))
		return
	}
	request.GetBody = nil
	request.Header = in.Headers.Clone()
	request.Header.Set("X-Request-ID", record.correlationID)
	var response *http.Response
	if h.options.UpstreamOAuth != nil {
		response, err = h.options.UpstreamOAuth(r.Context(), record.principal, request)
	} else {
		request.Header.Set("Authorization", "DPoP "+record.downstream.Token)
		request.Header.Set("DPoP", record.downstream.Proof)
		response, err = h.options.Transport.RoundTrip(request)
	}
	if response != nil && response.Body != nil {
		defer func() { _ = response.Body.Close() }()
	}
	if err != nil || response == nil {
		if h.options.UpstreamOAuth != nil && h.connectionFailure(w, record, err) {
			return
		}
		h.upstreamFailed(w, r, errors.New("REST upstream is unavailable"))
		return
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, restResponseLimit+1))
	if err != nil || len(body) > restResponseLimit {
		h.upstreamFailed(w, r, errors.New("REST upstream response exceeded its budget"))
		return
	}
	record.outcome = outcomeForwarded
	writeRESTResult(w, record.rpcID, map[string]any{
		"content": []map[string]string{{"type": "text", "text": string(body)}},
		"isError": response.StatusCode < 200 || response.StatusCode >= 300,
	})
}

func writeRESTResult(w http.ResponseWriter, id json.RawMessage, result map[string]any) {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	if err != nil {
		http.Error(w, "response could not be encoded", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}
