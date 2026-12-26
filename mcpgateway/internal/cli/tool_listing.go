package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"
	"unicode/utf8"

	mcpgatewaydomain "github.com/ambi/idmagic/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/mcpgateway/internal/management_http"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp/rules"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/selfhost"
)

// 取得の上限は REQ-MCPGATEWAY-039 が定める。
const (
	toolListingTimeout   = 30 * time.Second
	toolListingPages     = 10
	toolListingPageBytes = 4 << 20
	toolListingTools     = 100
)

// listTools は上流の tools/list を、本人の接続か、資格情報なしで取得する (REQ-MCPGATEWAY-039)。何も保存しない。
func (t *managedTenant) listTools(ctx context.Context, in management_http.ToolListingRequest) (management_http.ToolListing, error) {
	upstream, err := url.Parse(in.Upstream)
	if err != nil || (upstream.Scheme != "https" && upstream.Scheme != "http") || upstream.Host == "" || upstream.User != nil || upstream.Fragment != "" {
		return management_http.ToolListing{}, mcpgatewaydomain.InvalidSettingsError{Reason: errors.New("upstream must be an absolute HTTP or HTTPS URL")}
	}
	send := t.transport.RoundTrip
	if in.ConnectorID != "" {
		forward := t.connections.forward(in.ConnectorID) //nolint:bodyclose // 応答は readToolsPage が閉じる。
		send = func(request *http.Request) (*http.Response, error) {
			return forward(request.Context(), mcpgatewaydomain.Principal{ConnectionSubject: in.OwnerClaim}, request)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, toolListingTimeout)
	defer cancel()
	var (
		listed   []mcp.ListedTool
		cursor   *string
		complete bool
	)
	for page := range toolListingPages {
		tools, next, status := readToolsPage(ctx, send, upstream.String(), cursor)
		if status != management_http.ToolsFetched {
			if page == 0 {
				return management_http.ToolListing{Status: status}, nil
			}
			break
		}
		listed = append(listed, tools...)
		if next == nil {
			complete = true
			break
		}
		cursor = next
	}
	return toolListing(listed, complete), nil
}

func toolListing(listed []mcp.ListedTool, complete bool) management_http.ToolListing {
	seen := make(map[string]bool, len(listed))
	tools := []management_http.ListedTool{}
	for _, tool := range listed {
		if tool.Name == "" || utf8.RuneCountInString(tool.Name) > rules.MaxToolNameChars || seen[tool.Name] {
			return management_http.ToolListing{Status: management_http.ToolsInvalidResponse}
		}
		seen[tool.Name] = true
		if len(tools) < toolListingTools {
			tools = append(tools, management_http.ListedTool{Name: tool.Name, Title: tool.Title, ReadOnlyHint: tool.ReadOnlyHint, DestructiveHint: tool.DestructiveHint})
		}
	}
	return management_http.ToolListing{Status: management_http.ToolsFetched, Tools: tools, Complete: complete && len(tools) == len(listed)}
}

func readToolsPage(ctx context.Context, send func(*http.Request) (*http.Response, error), upstream string, cursor *string) ([]mcp.ListedTool, *string, management_http.ToolsStatus) {
	body, err := mcp.ToolsListRequest(cursor)
	if err != nil {
		return nil, nil, management_http.ToolsInvalidResponse
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, upstream, bytes.NewReader(body))
	if err != nil {
		return nil, nil, management_http.ToolsInvalidResponse
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Mcp-Protocol-Version", mcp.ProtocolVersion)
	request.Header.Set("Mcp-Method", mcp.MethodToolsList)
	response, err := send(request)
	switch {
	case errors.Is(err, selfhost.ErrConnectionRequired), errors.Is(err, selfhost.ErrReauthorizationRequired):
		return nil, nil, management_http.ToolsConnectionRequired
	case errors.Is(err, selfhost.ErrUpstreamCredentialsRejected):
		return nil, nil, management_http.ToolsUnauthorized
	case errors.Is(err, selfhost.ErrAccessDenied):
		// 本人を表すクレームがないか、コネクタが無効である。
		return nil, nil, management_http.ToolsForbidden
	case err != nil:
		return nil, nil, management_http.ToolsUnreachable
	}
	defer func() { _ = response.Body.Close() }()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, nil, management_http.ToolsUnauthorized
	case http.StatusForbidden:
		return nil, nil, management_http.ToolsForbidden
	default:
		return nil, nil, management_http.ToolsInvalidResponse
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, toolListingPageBytes+1))
	if err != nil {
		return nil, nil, management_http.ToolsUnreachable
	}
	if len(raw) > toolListingPageBytes {
		return nil, nil, management_http.ToolsInvalidResponse
	}
	tools, next, err := mcp.ParseToolsListPage(raw)
	if err != nil {
		return nil, nil, management_http.ToolsInvalidResponse
	}
	return tools, next, management_http.ToolsFetched
}
