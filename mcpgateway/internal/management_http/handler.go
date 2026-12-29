// Package management_http は、一つのテナントの管理 API と管理画面を受ける。
package management_http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/protocol/jsonobject"
	"github.com/ambi/idmagic/mcpgateway/frontend"
	mcpgatewaydomain "github.com/ambi/idmagic/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/selfhost"
)

const (
	maxSettingsBytes = 8 << 20
	maxRequestBytes  = 64 << 10
	lookupsPerMinute = 20
	// 画面は自身が配るスクリプトだけを動かし、ほかの画面へ埋め込ませない。
	contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
)

// Store は設定と、接続を持つ本人のクレームの値の保存先である。
type Store interface {
	Find(ctx context.Context) (mcpgatewaydomain.Settings, int64, error)
	Subjects(ctx context.Context) (map[string]string, error)
	DeleteSubject(ctx context.Context, userID string) error
}

// Features は、テナントの IdP で使える設定である。画面が使えない項目を示さないために使い、拒否は保存が行う。
type Features struct {
	Audience   bool `json:"audience"`
	Approval   bool `json:"approval"`
	Agent      bool `json:"agent"`
	Downstream bool `json:"downstream"`
}

// Options は一つのテナントの管理の依存である。
type Options struct {
	Tenant, PublicURL, BasePath string
	Login                       *selfhost.Login
	Store                       Store
	// Save は設定を検証して保存し、新しい版を返す。
	Save       func(ctx context.Context, settings mcpgatewaydomain.Settings, version int64, actor string) (int64, error)
	Management selfhost.Management
	// ListTools は上流のツール名を取得する (REQ-MCPGATEWAY-039)。
	ListTools func(ctx context.Context, in ToolListingRequest) (ToolListing, error)
	Features  Features
	Log       *slog.Logger
}

type handler struct {
	Options
	// lookups は、管理者ごとに検出とツール名の取得の回数を数える。
	lookups *mcpgatewaydomain.RequestWindow
}

// New は管理 API と管理画面のハンドラーを返す。
func New(options Options) http.Handler {
	h := handler{Options: options, lookups: &mcpgatewaydomain.RequestWindow{Max: lookupsPerMinute, Window: time.Minute}}
	mux := http.NewServeMux()
	options.Login.Register(mux)
	mux.HandleFunc("GET "+h.BasePath, h.page)
	for _, screen := range []string{"servers", "virtual-servers", "oauth-clients", "connected-accounts"} {
		mux.HandleFunc("GET "+h.BasePath+"/"+screen, h.page)
		mux.HandleFunc("GET "+h.BasePath+"/"+screen+"/{view...}", h.page)
	}
	mux.HandleFunc("GET "+h.BasePath+"/assets/{name}", assets(frontend.Files))
	for _, o := range operations() {
		mux.HandleFunc(o.method+" "+h.BasePath+"/api/"+o.path, h.endpoint(o))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func (h handler) page(w http.ResponseWriter, r *http.Request) {
	if _, err := h.Login.Session(r); err != nil {
		http.Redirect(w, r, h.BasePath+"/login?"+url.Values{"return_to": {r.URL.Path}}.Encode(), http.StatusSeeOther)
		return
	}
	servePage(w, frontend.Files, h.BasePath)
}

type sessionDocument struct {
	Tenant         string   `json:"tenant"`
	CSRF           string   `json:"csrf"`
	Features       Features `json:"features"`
	MCPBaseURL     string   `json:"mcp_base_url"`
	ConnectionsURL string   `json:"connections_url"`
}

func (h handler) session(c call, _ none) (sessionDocument, error) {
	return sessionDocument{
		Tenant: h.Tenant, CSRF: c.session.CSRF, Features: h.Features,
		MCPBaseURL: h.PublicURL + "/t/" + h.Tenant + "/mcp/", ConnectionsURL: h.PublicURL + "/t/" + h.Tenant + selfhost.Path,
	}, nil
}

func (h handler) logout(c call, _ none) (none, error) {
	h.Login.End(c.w)
	return none{}, nil
}

type settingsDocument struct {
	Version  int64                     `json:"version"`
	Settings mcpgatewaydomain.Settings `json:"settings"`
}

func (h handler) settings(c call, _ none) (settingsDocument, error) {
	settings, version, err := h.Store.Find(c.Context())
	return newSettingsDocument(settings, version), err
}

func newSettingsDocument(settings mcpgatewaydomain.Settings, version int64) settingsDocument {
	if settings.Upstreams == nil {
		settings.Upstreams = []mcpgatewaydomain.UpstreamSettings{}
	}
	if settings.Aggregations == nil {
		settings.Aggregations = []mcpgatewaydomain.AggregationSettings{}
	}
	return settingsDocument{Version: version, Settings: settings}
}

func (h handler) saveSettings(c call, in settingsDocument) (settingsDocument, error) {
	version, err := h.Save(c.Context(), in.Settings, in.Version, c.session.Subject)
	if err != nil {
		return settingsDocument{}, err
	}
	h.Log.Info("gateway settings saved", "event", "mcp_gateway_settings_saved", "tenant", h.Tenant, "actor", c.session.Subject, "version", version)
	return newSettingsDocument(in.Settings, version), nil
}

type connectorsDocument struct {
	Connectors []selfhost.ConnectorView `json:"connectors"`
}

func (h handler) connectors(c call, _ none) (connectorsDocument, error) {
	connectors, err := h.Management.Connectors(c.Context())
	return connectorsDocument{Connectors: connectors}, err
}

func (h handler) createConnector(c call, in selfhost.ConnectorDefinition) (selfhost.ConnectorView, error) {
	return h.connectorChanged(c, "created")(h.Management.CreateConnector(c.Context(), in))
}

func (h handler) createDiscoveredConnector(c call, in selfhost.DiscoveredConnector) (selfhost.ConnectorView, error) {
	return h.connectorChanged(c, "created")(h.Management.CreateDiscoveredConnector(c.Context(), in))
}

type connectorUpdate struct {
	Version int64 `json:"version"`
	selfhost.ConnectorDefinition
}

func (h handler) updateConnector(c call, in connectorUpdate) (selfhost.ConnectorView, error) {
	return h.connectorChanged(c, "updated")(h.Management.UpdateConnector(c.Context(), c.PathValue("id"), in.Version, in.ConnectorDefinition))
}

// connectorInUseError は、保存済みの設定の上流がコネクタを使っていることを表す (REQ-MCPGATEWAY-035)。
type connectorInUseError struct{ paths []string }

func (connectorInUseError) Error() string { return "upstreams use this connector" }

func (h handler) deleteConnector(c call, _ none) (none, error) {
	id := c.PathValue("id")
	settings, _, err := h.Store.Find(c.Context())
	if err != nil {
		return none{}, err
	}
	if paths := settings.ConnectorPaths(id); len(paths) != 0 {
		return none{}, connectorInUseError{paths: paths}
	}
	_, err = h.connectorChanged(c, "deleted")(selfhost.ConnectorView{ID: id}, h.Management.DeleteConnector(c.Context(), id))
	return none{}, err
}

// connectorChanged は、成功したコネクタの変更をログへ書く。
func (h handler) connectorChanged(c call, operation string) func(selfhost.ConnectorView, error) (selfhost.ConnectorView, error) {
	return func(connector selfhost.ConnectorView, err error) (selfhost.ConnectorView, error) {
		if err == nil {
			h.Log.Info("gateway connector changed", "event", "mcp_gateway_connector_changed", "tenant", h.Tenant, "actor", c.session.Subject, "connector_id", connector.ID, "operation", operation)
		}
		return connector, err
	}
}

type connectionOwner struct {
	UserID  string `json:"user_id"`
	Subject string `json:"subject"`
	// Connectors は本人が接続したコネクタの名前である。
	Connectors []string   `json:"connectors"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

type connectionsDocument struct {
	Connections []connectionOwner `json:"connections"`
}

func (h handler) connections(c call, _ none) (connectionsDocument, error) {
	usages, usageErr := h.Management.Connections(c.Context())
	subjects, subjectErr := h.Store.Subjects(c.Context())
	connectors, connectorErr := h.Management.Connectors(c.Context())
	if err := errors.Join(usageErr, subjectErr, connectorErr); err != nil {
		return connectionsDocument{}, err
	}
	names := map[string]string{}
	for _, connector := range connectors {
		names[connector.ID] = connector.Name
	}
	owners := []connectionOwner{}
	for _, usage := range usages {
		// 接続は本人の順に並ぶので、同じ本人の行は隣り合う。
		if len(owners) == 0 || owners[len(owners)-1].UserID != usage.UserID {
			owners = append(owners, connectionOwner{UserID: usage.UserID, Subject: subjects[usage.UserID]})
		}
		owner := &owners[len(owners)-1]
		owner.Connectors = append(owner.Connectors, names[usage.ConnectorID])
		if usage.LastUsedAt != nil && (owner.LastUsedAt == nil || usage.LastUsedAt.After(*owner.LastUsedAt)) {
			owner.LastUsedAt = usage.LastUsedAt
		}
	}
	return connectionsDocument{Connections: owners}, nil
}

// errNoConnections は、指定された本人が接続を持たないことを表す。
var errNoConnections = errors.New("the user has no connections")

func (h handler) deleteConnections(c call, _ none) (none, error) {
	userID := c.PathValue("user")
	deleted, err := h.Management.DeleteConnections(c.Context(), userID)
	if err == nil && deleted != 0 {
		err = h.Store.DeleteSubject(c.Context(), userID)
	}
	if deleted != 0 {
		h.Log.Info("gateway connections deleted", "event", "mcp_gateway_connections_deleted", "tenant", h.Tenant, "actor", c.session.Subject, "user_id", userID, "count", deleted)
	}
	if err == nil && deleted == 0 {
		err = errNoConnections
	}
	return none{}, err
}

type errorDocument struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// Paths はコネクタを使っている上流の公開パスである。
	Paths []string `json:"paths,omitempty"`
}

// fail は処理の失敗を応答にする。操作が宣言していない状態コードになる失敗は、想定していないものとして 503 にする。
func (h handler) fail(c call, err error) {
	status, body := failure(err)
	if status == http.StatusServiceUnavailable || !slices.Contains(c.operation.statuses(), status) {
		h.Log.ErrorContext(c.Context(), "gateway administration failed", "tenant", h.Tenant, "error", err.Error())
		status, body = http.StatusServiceUnavailable, unavailable
	}
	writeJSON(c.w, status, errorDocument{Error: body})
}

var unavailable = errorBody{Code: "unavailable", Message: "the operation could not be completed"}

func failure(err error) (int, errorBody) {
	if invalid, ok := errors.AsType[mcpgatewaydomain.InvalidSettingsError](err); ok {
		return http.StatusBadRequest, errorBody{Code: "invalid_settings", Message: invalid.Error()}
	}
	if used, ok := errors.AsType[connectorInUseError](err); ok {
		return http.StatusConflict, errorBody{Code: "connector_in_use", Message: used.Error(), Paths: used.paths}
	}
	switch {
	case errors.Is(err, selfhost.ErrInvalidConnector):
		return http.StatusBadRequest, errorBody{Code: "invalid_connector", Message: err.Error()}
	case errors.Is(err, selfhost.ErrInvalidDiscoveryTarget):
		return http.StatusBadRequest, errorBody{Code: "invalid_request", Message: "the URL must be a public HTTPS URL"}
	case errors.Is(err, selfhost.ErrAuthorizationServerChanged):
		return http.StatusConflict, errorBody{Code: "authorization_server_changed", Message: "the authorization server is no longer the one you confirmed; discover it again"}
	case errors.Is(err, selfhost.ErrClientRegistrationFailed):
		return http.StatusConflict, errorBody{Code: "client_registration_failed", Message: "the authorization server did not register the client; enter a client ID and secret"}
	case errors.Is(err, mcpgatewaydomain.ErrSettingsConflict), errors.Is(err, selfhost.ErrConnectorConflict):
		return http.StatusConflict, errorBody{Code: "conflict", Message: "another change was saved first or the name is already used; reload and try again"}
	case errors.Is(err, selfhost.ErrConnectorNotFound):
		return http.StatusNotFound, errorBody{Code: "not_found", Message: "the connector does not exist"}
	case errors.Is(err, errNoConnections):
		return http.StatusNotFound, errorBody{Code: "not_found", Message: err.Error()}
	default:
		return http.StatusServiceUnavailable, unavailable
	}
}

// decode は一つの JSON を読む。未知のキーを、保存されたと誤解させないために拒否する。
func decode(w http.ResponseWriter, r *http.Request, limit int64, into any) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err == nil && !jsonobject.ValidText(body) {
		err = errors.New("text must be valid UTF-8 and must not contain the NUL character")
	}
	if err == nil {
		decoder := json.NewDecoder(bytes.NewReader(body))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(into); err == nil {
			if _, err = decoder.Token(); errors.Is(err, io.EOF) {
				return true
			}
			if err == nil {
				err = errors.New("the request must hold one JSON document")
			}
		}
	}
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", "the request is too large")
		return false
	}
	writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	return false
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorDocument{Error: errorBody{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value) //nolint:errchkjson // 書き始めた応答の失敗は、もう伝えられない。
}
