// Package management_http は、一つのテナントの管理 API と管理画面を受ける。
package management_http

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"time"

	mcpgatewaydomain "github.com/ambi/idmagic/backend/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/backend/upstreamoauth/selfhost"
)

const (
	maxSettingsBytes  = 8 << 20
	maxConnectorBytes = 64 << 10
	lookupsPerMinute  = 20
	// 画面は自身が配るスクリプトだけを動かし、ほかの画面へ埋め込ませない。
	contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
)

//go:embed ui
var assets embed.FS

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
	// RealmURL は IdMagic のテナントの URL で、別の IdP では空である。画面が IdMagic の管理コンソールへ案内する。
	RealmURL string
	Log      *slog.Logger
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
	mux.HandleFunc("GET "+h.BasePath+"/assets/{name}", serveAsset)
	api := func(method, path string, handle func(http.ResponseWriter, *http.Request, selfhost.Session)) {
		mux.HandleFunc(method+" "+h.BasePath+"/api/"+path, h.authenticated(handle))
	}
	api(http.MethodGet, "session", h.session)
	api(http.MethodPost, "logout", h.logout)
	api(http.MethodGet, "settings", h.settings)
	api(http.MethodPut, "settings", h.saveSettings)
	api(http.MethodGet, "connectors", h.connectors)
	api(http.MethodPost, "connectors", h.createConnector)
	api(http.MethodPost, "connectors/discovered", h.createDiscoveredConnector)
	api(http.MethodPut, "connectors/{id}", h.updateConnector)
	api(http.MethodDelete, "connectors/{id}", h.deleteConnector)
	api(http.MethodPost, "discoveries", h.lookup(h.discover))
	api(http.MethodPost, "tool-listings", h.lookup(h.listTools))
	api(http.MethodGet, "connections", h.connections)
	api(http.MethodDelete, "connections/{user}", h.deleteConnections)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func serveAsset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	contentType := map[string]string{".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8"}[path.Ext(name)]
	if contentType == "" {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", contentType)
	http.ServeFileFS(w, r, assets, "ui/"+name) //nolint:gosec // embed.FS は埋め込んだ ui の下だけを読み、1 段の名前しか受け取らない。
}

func (h handler) page(w http.ResponseWriter, r *http.Request) {
	if _, err := h.Login.Session(r); err != nil {
		http.Redirect(w, r, h.BasePath+"/login?"+url.Values{"return_to": {r.URL.Path}}.Encode(), http.StatusSeeOther)
		return
	}
	// 画面ごとに URL の深さが違うので、資産の URL を絶対の経路にする。
	content, err := assets.ReadFile("ui/index.html")
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(bytes.ReplaceAll(content, []byte("{{base}}"), []byte(html.EscapeString(h.BasePath))))
}

// authenticated は経路のテナントのセッションを求め、変更の要求には Origin と CSRF の値も求める (REQ-MCPGATEWAY-029)。
func (h handler) authenticated(next func(http.ResponseWriter, *http.Request, selfhost.Session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, err := h.Login.Session(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "login_required", "log in to the gateway administration")
			return
		}
		if r.Method != http.MethodGet && (r.Header.Get("Origin") != h.PublicURL || !session.AcceptsCSRF(r.Header.Get("X-Csrf-Token"))) {
			writeError(w, http.StatusForbidden, "forbidden", "the request did not come from the administration screen")
			return
		}
		next(w, r, session)
	}
}

func (h handler) session(w http.ResponseWriter, _ *http.Request, session selfhost.Session) {
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant": h.Tenant, "csrf": session.CSRF, "features": h.Features, "idmagic_realm_url": h.RealmURL,
		"mcp_base_url": h.PublicURL + "/t/" + h.Tenant + "/mcp/", "connections_url": h.PublicURL + "/t/" + h.Tenant + selfhost.Path,
	})
}

func (h handler) logout(w http.ResponseWriter, _ *http.Request, _ selfhost.Session) {
	h.Login.End(w)
	w.WriteHeader(http.StatusNoContent)
}

type settingsDocument struct {
	Version  int64                     `json:"version"`
	Settings mcpgatewaydomain.Settings `json:"settings"`
}

func (h handler) settings(w http.ResponseWriter, r *http.Request, _ selfhost.Session) {
	settings, version, err := h.Store.Find(r.Context())
	if err != nil {
		h.unavailable(w, r, err)
		return
	}
	writeSettings(w, settings, version)
}

func writeSettings(w http.ResponseWriter, settings mcpgatewaydomain.Settings, version int64) {
	if settings.Upstreams == nil {
		settings.Upstreams = []mcpgatewaydomain.UpstreamSettings{}
	}
	if settings.Aggregations == nil {
		settings.Aggregations = []mcpgatewaydomain.AggregationSettings{}
	}
	writeJSON(w, http.StatusOK, settingsDocument{Version: version, Settings: settings})
}

func (h handler) saveSettings(w http.ResponseWriter, r *http.Request, session selfhost.Session) {
	var in settingsDocument
	if !decode(w, r, maxSettingsBytes, &in) {
		return
	}
	version, err := h.Save(r.Context(), in.Settings, in.Version, session.Subject)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.Log.Info("gateway settings saved", "event", "mcp_gateway_settings_saved", "tenant", h.Tenant, "actor", session.Subject, "version", version)
	writeSettings(w, in.Settings, version)
}

func (h handler) connectors(w http.ResponseWriter, r *http.Request, _ selfhost.Session) {
	connectors, err := h.Management.Connectors(r.Context())
	if err != nil {
		h.unavailable(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connectors": connectors})
}

func (h handler) createConnector(w http.ResponseWriter, r *http.Request, session selfhost.Session) {
	var in selfhost.ConnectorDefinition
	if !decode(w, r, maxConnectorBytes, &in) {
		return
	}
	created, err := h.Management.CreateConnector(r.Context(), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.connectorChanged(session, created.ID, "created")
	writeJSON(w, http.StatusCreated, created)
}

func (h handler) updateConnector(w http.ResponseWriter, r *http.Request, session selfhost.Session) {
	var in struct {
		Version int64 `json:"version"`
		selfhost.ConnectorDefinition
	}
	if !decode(w, r, maxConnectorBytes, &in) {
		return
	}
	updated, err := h.Management.UpdateConnector(r.Context(), r.PathValue("id"), in.Version, in.ConnectorDefinition)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.connectorChanged(session, updated.ID, "updated")
	writeJSON(w, http.StatusOK, updated)
}

func (h handler) deleteConnector(w http.ResponseWriter, r *http.Request, session selfhost.Session) {
	id := r.PathValue("id")
	settings, _, err := h.Store.Find(r.Context())
	if err != nil {
		h.unavailable(w, r, err)
		return
	}
	if paths := settings.ConnectorPaths(id); len(paths) != 0 {
		writeJSON(w, http.StatusConflict, map[string]any{"error": errorBody{Code: "connector_in_use", Message: "upstreams use this connector", Paths: paths}})
		return
	}
	if err := h.Management.DeleteConnector(r.Context(), id); err != nil {
		h.fail(w, r, err)
		return
	}
	h.connectorChanged(session, id, "deleted")
	w.WriteHeader(http.StatusNoContent)
}

func (h handler) connectorChanged(session selfhost.Session, id, operation string) {
	h.Log.Info("gateway connector changed", "event", "mcp_gateway_connector_changed", "tenant", h.Tenant, "actor", session.Subject, "connector_id", id, "operation", operation)
}

type connectionOwner struct {
	UserID  string `json:"user_id"`
	Subject string `json:"subject"`
	// Connectors は本人が接続したコネクタの名前である。
	Connectors []string   `json:"connectors"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func (h handler) connections(w http.ResponseWriter, r *http.Request, _ selfhost.Session) {
	usages, usageErr := h.Management.Connections(r.Context())
	subjects, subjectErr := h.Store.Subjects(r.Context())
	connectors, connectorErr := h.Management.Connectors(r.Context())
	if err := errors.Join(usageErr, subjectErr, connectorErr); err != nil {
		h.unavailable(w, r, err)
		return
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
	writeJSON(w, http.StatusOK, map[string]any{"connections": owners})
}

func (h handler) deleteConnections(w http.ResponseWriter, r *http.Request, session selfhost.Session) {
	userID := r.PathValue("user")
	deleted, err := h.Management.DeleteConnections(r.Context(), userID)
	if err == nil && deleted != 0 {
		err = h.Store.DeleteSubject(r.Context(), userID)
	}
	if deleted != 0 {
		h.Log.Info("gateway connections deleted", "event", "mcp_gateway_connections_deleted", "tenant", h.Tenant, "actor", session.Subject, "user_id", userID, "count", deleted)
	}
	switch {
	case err != nil:
		h.unavailable(w, r, err)
	case deleted == 0:
		writeError(w, http.StatusNotFound, "not_found", "the user has no connections")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// Paths はコネクタを使っている上流の公開パスである。
	Paths []string `json:"paths,omitempty"`
}

func (h handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	invalid, isInvalid := errors.AsType[mcpgatewaydomain.InvalidSettingsError](err)
	switch {
	case isInvalid:
		writeError(w, http.StatusBadRequest, "invalid_settings", invalid.Error())
	case errors.Is(err, selfhost.ErrInvalidConnector):
		writeError(w, http.StatusBadRequest, "invalid_connector", err.Error())
	case errors.Is(err, selfhost.ErrInvalidDiscoveryTarget):
		writeError(w, http.StatusBadRequest, "invalid_request", "the URL must be a public HTTPS URL")
	case errors.Is(err, selfhost.ErrAuthorizationServerChanged):
		writeError(w, http.StatusConflict, "authorization_server_changed", "the authorization server is no longer the one you confirmed; discover it again")
	case errors.Is(err, selfhost.ErrClientRegistrationFailed):
		writeError(w, http.StatusConflict, "client_registration_failed", "the authorization server did not register the client; enter a client ID and secret")
	case errors.Is(err, mcpgatewaydomain.ErrSettingsConflict), errors.Is(err, selfhost.ErrConnectorConflict):
		writeError(w, http.StatusConflict, "conflict", "another change was saved first or the name is already used; reload and try again")
	case errors.Is(err, selfhost.ErrConnectorNotFound):
		writeError(w, http.StatusNotFound, "not_found", "the connector does not exist")
	default:
		h.unavailable(w, r, err)
	}
}

func (h handler) unavailable(w http.ResponseWriter, r *http.Request, err error) {
	h.Log.ErrorContext(r.Context(), "gateway administration failed", "tenant", h.Tenant, "error", err.Error())
	writeError(w, http.StatusServiceUnavailable, "unavailable", "the operation could not be completed")
}

// decode は一つの JSON を読む。未知のキーを、保存されたと誤解させないために拒否する。
func decode(w http.ResponseWriter, r *http.Request, limit int64, into any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(into)
	if err == nil {
		if _, err = decoder.Token(); errors.Is(err, io.EOF) {
			return true
		}
		if err == nil {
			err = errors.New("the request must hold one JSON document")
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
	writeJSON(w, status, map[string]any{"error": errorBody{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value) //nolint:errchkjson // 書き始めた応答の失敗は、もう伝えられない。
}
