package management_http

import (
	"context"
	"net/http"
	"strconv"
	"time"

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

// lookup は、外へ接続する操作の回数を管理者ごとに制限する。
func (h handler) lookup(next func(http.ResponseWriter, *http.Request, selfhost.Session)) func(http.ResponseWriter, *http.Request, selfhost.Session) {
	return func(w http.ResponseWriter, r *http.Request, session selfhost.Session) {
		if retryAfter, allowed := h.lookups.Allow(session.Subject, time.Now()); !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			writeError(w, http.StatusTooManyRequests, "too_many_requests", "wait a minute before you try again")
			return
		}
		next(w, r, session)
	}
}

func (h handler) discover(w http.ResponseWriter, r *http.Request, _ selfhost.Session) {
	var in struct {
		URL string `json:"url"`
	}
	if !decode(w, r, maxConnectorBytes, &in) {
		return
	}
	respond(w, r, h, func(ctx context.Context) (selfhost.Discovery, error) { return h.Management.Discover(ctx, in.URL) })
}

func (h handler) listTools(w http.ResponseWriter, r *http.Request, session selfhost.Session) {
	var in ToolListingRequest
	if !decode(w, r, maxConnectorBytes, &in) {
		return
	}
	in.OwnerClaim = session.Claim
	respond(w, r, h, func(ctx context.Context) (ToolListing, error) { return h.ListTools(ctx, in) })
}

func respond[T any](w http.ResponseWriter, r *http.Request, h handler, act func(context.Context) (T, error)) {
	result, err := act(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h handler) createDiscoveredConnector(w http.ResponseWriter, r *http.Request, session selfhost.Session) {
	var in selfhost.DiscoveredConnector
	if !decode(w, r, maxConnectorBytes, &in) {
		return
	}
	created, err := h.Management.CreateDiscoveredConnector(r.Context(), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.connectorChanged(session, created.ID, "created")
	writeJSON(w, http.StatusCreated, created)
}
