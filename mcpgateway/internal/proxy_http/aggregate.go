package proxy_http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	mcpgatewaydomain "github.com/ambi/idmagic/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp/rules"
)

const (
	aggregateToolSeparator = "_"
	// aggregateListPages は集約の一覧で上流ごとにたどるページの上限である (REQ-MCPGATEWAY-034)。
	aggregateListPages   = 10
	aggregateListTimeout = 30 * time.Second
)

// Member は集約に載せる一つの上流である。Handler は集約の公開 URL を宛先とするトークンを検証し、
// 上流の規則、上限、資格情報で判定と転送を行う (REQ-MCPGATEWAY-034)。
type Member struct {
	Path string
	// Tools は載せるツールの元の名前で、空ならすべてを載せる。
	Tools   []string
	Handler *Handler
}

func (m Member) includes(tool string) bool {
	return len(m.Tools) == 0 || slices.Contains(m.Tools, tool)
}

// aggregatedMember は名前空間付きの名前から、載せた上流と元のツール名を選ぶ。
func (h *Handler) aggregatedMember(name string) (Member, string, bool) {
	path, tool, found := strings.Cut(name, aggregateToolSeparator)
	index := slices.IndexFunc(h.options.Members, func(member Member) bool { return member.Path == path })
	if !found || tool == "" || index == -1 || !h.options.Members[index].includes(tool) {
		return Member{}, "", false
	}
	return h.options.Members[index], tool, true
}

// enforceAggregated は要求の名前だけを元の名前に変え、トークンの検証から後を上流のハンドラーに任せる。
func (h *Handler) enforceAggregated(w http.ResponseWriter, r *http.Request, record *requestRecord, member Member, tool string, message mcpgatewaydomain.Message, body []byte) {
	renamed, err := mcp.WithToolName(body, tool)
	if err != nil {
		writeError(w, http.StatusBadRequest, message.ID, mcpgatewaydomain.CodeInvalidRequest, "the request could not be forwarded", nil)
		return
	}
	record.aggregatedUpstream = member.Path
	inner := r.Clone(r.Context())
	if !message.Legacy || inner.Header.Get("Mcp-Name") != "" {
		inner.Header.Set("Mcp-Name", mcp.MirroredHeaderValue(tool))
	}
	// 集約は上流ごとのセッションを持たないので、呼び出し元の識別子を上流へ渡さない。
	inner.Header.Del("Mcp-Session-Id")
	inner.Body, inner.ContentLength = io.NopCloser(bytes.NewReader(renamed)), int64(len(renamed))
	member.Handler.enforce(w, inner, record)
}

// refuseAggregated は、トークンの検証の後に、集約が答えられない要求を拒む。
func (h *Handler) refuseAggregated(w http.ResponseWriter, message mcpgatewaydomain.Message) bool {
	switch {
	case message.Method == mcp.MethodToolsCall:
		writeError(w, http.StatusOK, message.ID, mcp.CodeInvalidParams, "unknown tool", nil)
	case message.Method == mcp.MethodToolsList && message.HasCursor:
		writeError(w, http.StatusOK, message.ID, mcp.CodeInvalidParams, "the aggregated tool list has no pages", nil)
	default:
		return false
	}
	return true
}

// aggregatedTools は載せた上流の一覧を並行して取得し、公開パスの順に束ねる。取得できない上流は除き、ログにだけ残す。
func (h *Handler) aggregatedTools(r *http.Request, record *requestRecord, scopes []string, body []byte) []json.RawMessage {
	ctx, cancel := context.WithTimeout(r.Context(), aggregateListTimeout)
	defer cancel()
	results := make([][]json.RawMessage, len(h.options.Members))
	var group sync.WaitGroup
	for i, member := range h.options.Members {
		group.Go(func() {
			tools, err := member.tools(ctx, r.Header, record, scopes, body)
			if err != nil {
				h.options.Audit.LogAttrs(ctx, slog.LevelWarn, "aggregated upstream omitted from tools/list",
					slog.String("correlation_id", record.correlationID), slog.String("upstream_path", member.Path), slog.String("error", err.Error()))
				return
			}
			results[i] = tools
		})
	}
	group.Wait()
	tools := []json.RawMessage{}
	for _, listed := range results {
		tools = append(tools, listed...)
	}
	return tools
}

func (m Member) tools(ctx context.Context, headers http.Header, record *requestRecord, scopes []string, body []byte) ([]json.RawMessage, error) {
	h := m.Handler
	publicName := func(name string) string { return m.Path + aggregateToolSeparator + name }
	keep := func(name string) bool {
		return m.includes(name) && h.options.Rules.Permits(name, h.options.Scopes, scopes) && utf8.RuneCountInString(publicName(name)) <= rules.MaxToolNameChars
	}
	tools := []json.RawMessage{}
	if len(h.options.REST) != 0 {
		for _, tool := range h.options.REST {
			if !keep(tool.Name) {
				continue
			}
			definition := tool.Definition()
			definition["name"] = publicName(tool.Name)
			encoded, err := json.Marshal(definition)
			if err != nil {
				return nil, err
			}
			tools = append(tools, encoded)
		}
		return tools, nil
	}
	page := body
	for range aggregateListPages {
		response, err := h.openToolsList(ctx, headers, record, page) //nolint:bodyclose // ToolsListPage が本文を閉じる。
		if err != nil {
			return nil, err
		}
		listed, next, err := mcp.ToolsListPage(response, record.rpcID, keep)
		if err != nil {
			return nil, err
		}
		for _, definition := range listed {
			renamed, err := mcp.RenameTool(definition, publicName(mcp.ToolName(definition)))
			if err != nil {
				return nil, err
			}
			tools = append(tools, renamed)
		}
		if next == nil {
			break
		}
		if page, err = mcp.WithToolsListCursor(body, *next); err != nil {
			return nil, err
		}
	}
	return tools, nil
}

// openToolsList は一覧の要求を上流へ送る。MCP のヘッダーだけを渡し、提示された資格情報を渡さない。
func (h *Handler) openToolsList(ctx context.Context, headers http.Header, record *requestRecord, body []byte) (*http.Response, error) {
	own := &requestRecord{correlationID: record.correlationID, principal: record.principal}
	request, err := http.NewRequestWithContext(context.WithValue(ctx, recordKey{}, own), http.MethodPost, h.options.Upstream.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"Accept", "Mcp-Protocol-Version", "Mcp-Method"} {
		if value := headers.Get(name); value != "" {
			request.Header.Set(name, value)
		}
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Request-ID", record.correlationID)
	response, err := h.transport.RoundTrip(request)
	if err == nil && response == nil {
		err = errors.New("the upstream returned no response")
	}
	return response, err
}
