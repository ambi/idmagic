package management_http

import (
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/selfhost"
)

// ToolsStatus はツール名の取得の結果である (REQ-MCPGATEWAY-039)。
type ToolsStatus string

const (
	ToolsFetched            ToolsStatus = "fetched"
	ToolsConnectionRequired ToolsStatus = "connection_required"
	ToolsUnauthorized       ToolsStatus = "unauthorized"
	ToolsForbidden          ToolsStatus = "forbidden"
	ToolsUnreachable        ToolsStatus = "unreachable"
	ToolsInvalidResponse    ToolsStatus = "invalid_response"
)

// ToolListingRequest は取得する上流である。
type ToolListingRequest struct {
	Upstream    string `json:"upstream"`
	ConnectorID string `json:"connector_id,omitempty"`
	// OwnerClaim はログインした管理者の、接続の本人を表すクレームの値である。要求の本文からは受け取らない。
	OwnerClaim string `json:"-"`
}

// ToolListing は取得したツールである。Tools と Complete は fetched のときだけ意味を持つ。
type ToolListing struct {
	Status   ToolsStatus  `json:"status"`
	Tools    []ListedTool `json:"tools,omitempty"`
	Complete bool         `json:"complete"`
}

// ListedTool は上流が返したツールである。注釈は上流の自己申告で、許可の根拠にしない。
type ListedTool struct {
	Name            string `json:"name"`
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    *bool  `json:"read_only_hint,omitempty"`
	DestructiveHint *bool  `json:"destructive_hint,omitempty"`
}

type discoveryRequest struct {
	URL string `json:"url"`
}

func (h handler) discover(c call, in discoveryRequest) (selfhost.Discovery, error) {
	return h.Management.Discover(c.Context(), in.URL)
}

func (h handler) listTools(c call, in ToolListingRequest) (ToolListing, error) {
	in.OwnerClaim = c.session.Claim
	return h.ListTools(c.Context(), in)
}
