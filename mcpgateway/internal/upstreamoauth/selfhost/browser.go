package selfhost

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"math"
	"net/http"
	"net/url"
	"time"

	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/events"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth"
	upstreamoauthusecases "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/usecases"
)

const (
	Path          = "/connections"
	sessionCookie = "__Host-gateway-connections"
	loginCookie   = "__Host-gateway-login"
)

// IdentityVerifier verifies a token from the configured IdMagic issuer.
type (
	IdentityVerifier func(ctx context.Context, token, audience, nonce string) (string, error)
	EventVerifier    func(ctx context.Context, token, audience string) (map[string]any, error)
)

// BrowserOptions は本人の接続画面の構成である。
type BrowserOptions struct {
	TenantID, Issuer string
	// PublicURL は公開のオリジンで、BasePath はその下の画面の経路である。
	PublicURL, BasePath string
	Module              upstreamoauth.Module
	// Login のセッションの Subject は、接続の本人の UUID である。
	Login *Login
	// VerifyEvent が nil なら、利用者の状態変更の受信口を持たない。
	VerifyEvent EventVerifier
	// UserID は、状態変更の通知の主体を接続の本人の UUID へ対応付ける。
	UserID func(subject string) (string, bool)
	Emit   func(events.Event)
	// Owners があれば、接続を持つ本人のクレームの値を保存する。
	Owners OwnerStore
}

// OwnerStore は、接続を持つ本人のクレームの値を、管理者の一覧のために保存する。
type OwnerStore interface {
	SaveSubject(ctx context.Context, userID, subject string) error
	DeleteSubject(ctx context.Context, userID string) error
}

type Browser struct {
	BrowserOptions
	deps upstreamoauthusecases.Deps
}

// NewBrowser は設定ファイルの構成の接続画面を返す。IdMagic の主体の UUID をそのまま本人にする。
func NewBrowser(config Config, issuer, tenant string, module upstreamoauth.Module, cipher upstreamoauth.SecretCipher, client *http.Client, verify IdentityVerifier, verifyEvent EventVerifier, emit func(events.Event)) (*Browser, error) {
	secret, err := readSecret(config.LoginClientSecretFile)
	if err != nil {
		return nil, err
	}
	if verify == nil || verifyEvent == nil {
		return nil, errors.New("upstream OAuth requires verified user and security events")
	}
	login := &Login{
		TenantID: tenant, Issuer: issuer, PublicURL: config.PublicURL, BasePath: Path,
		ClientID: config.LoginClientID, ClientSecret: secret, Scopes: []string{"openid"},
		SessionCookie: sessionCookie, LoginCookie: loginCookie, Cipher: cipher, Client: client,
		Endpoints: func(context.Context) (string, string, error) { return issuer + "/authorize", issuer + "/token", nil },
		Admit: func(ctx context.Context, token, nonce string) (Identity, error) {
			subject, err := verify(ctx, token, config.LoginClientID, nonce)
			if err != nil || !sharedpg.IsUUIDText(subject) {
				return Identity{}, ErrLoginDenied
			}
			active, err := module.Lifecycle.Active(ctx, tenant, subject)
			if err != nil || !active {
				return Identity{}, ErrLoginDenied
			}
			return Identity{Subject: subject}, nil
		},
	}
	return NewConnectionScreen(BrowserOptions{
		TenantID: tenant, Issuer: issuer, PublicURL: config.PublicURL, BasePath: Path, Module: module, Login: login,
		VerifyEvent: verifyEvent, UserID: func(subject string) (string, bool) { return subject, sharedpg.IsUUIDText(subject) }, Emit: emit,
	}), nil
}

// NewConnectionScreen は本人の接続画面を返す。
func NewConnectionScreen(options BrowserOptions) *Browser {
	module := options.Module
	return &Browser{
		BrowserOptions: options,
		deps:           upstreamoauthusecases.Deps{Connectors: module.Connectors, Connections: module.Connections, Attempts: module.Attempts, Upstream: module.Upstream, Emit: options.Emit},
	}
}

func (b *Browser) Handler() http.Handler {
	mux := http.NewServeMux()
	b.Login.Register(mux)
	mux.HandleFunc("GET "+b.BasePath, b.list)
	mux.HandleFunc("POST "+b.BasePath+"/{connector}/authorize", b.authorize)
	mux.HandleFunc("GET "+b.BasePath+"/{connector}/callback", b.callback)
	mux.HandleFunc("GET "+b.BasePath+"/{connector}/client", b.clientDocument)
	mux.HandleFunc("POST "+b.BasePath+"/{connector}/unlink", b.unlink)
	if b.VerifyEvent != nil {
		mux.HandleFunc("POST "+b.BasePath+"/security-events", b.securityEvent)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func (b *Browser) clientURLs() upstreamoauthusecases.ClientURLs {
	return connectionURLs(b.PublicURL + b.BasePath)
}

// connectionURLs は、接続画面の URL の下に置くコネクタごとの URL を返す。
func connectionURLs(screen string) upstreamoauthusecases.ClientURLs {
	return upstreamoauthusecases.ClientURLs{
		Public:   screen,
		Callback: func(id string) string { return screen + "/" + url.PathEscape(id) + "/callback" },
		Document: func(id string) string { return screen + "/" + url.PathEscape(id) + "/client" },
	}
}

// clientDocument は認可サーバーへクライアント ID の文書を返す (REQ-UPSTREAMOAUTH-022)。
func (b *Browser) clientDocument(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("connector")
	if !sharedpg.IsUUIDText(id) {
		http.NotFound(w, r)
		return
	}
	document, err := upstreamoauthusecases.GetClientDocument(r.Context(), b.deps, b.TenantID, b.clientURLs(), id)
	if errors.Is(err, upstreamoauthusecases.ErrConnectorNotFound) || errors.Is(err, upstreamoauthusecases.ErrAccessDenied) {
		http.NotFound(w, r)
		return
	}
	body, encodeErr := json.Marshal(document)
	if err != nil || encodeErr != nil {
		http.Error(w, "document unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

func (b *Browser) session(w http.ResponseWriter, r *http.Request) (Session, bool) {
	state, err := b.Login.Session(r)
	if err != nil {
		http.Redirect(w, r, b.BasePath+"/login", http.StatusSeeOther)
		return state, false
	}
	active, err := b.Module.Lifecycle.Active(r.Context(), b.TenantID, state.Subject)
	if err != nil || !active {
		http.Error(w, "connection access denied", http.StatusForbidden)
		return state, false
	}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != b.PublicURL || r.ParseForm() != nil || !state.AcceptsCSRF(r.PostForm.Get("csrf")) {
			http.Error(w, "connection access denied", http.StatusForbidden)
			return state, false
		}
	}
	return state, true
}

var connectionPage = template.Must(template.New("connections").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Connected accounts</title></head><body><main><h1>Connected accounts</h1>{{if .Result}}<p role="status">{{.Result}}</p>{{end}}<ul>{{range .Items}}<li><h2>{{.Connector.Name}}</h2>{{if .Connection}}<p>{{.Connection.Status}}</p>{{else}}<p>Not connected</p>{{end}}<form method="post" action="{{$.BasePath}}/{{.Connector.ID}}/authorize"><input type="hidden" name="csrf" value="{{$.CSRF}}"><button>Connect</button></form>{{if .Connection}}<form method="post" action="{{$.BasePath}}/{{.Connector.ID}}/unlink"><input type="hidden" name="csrf" value="{{$.CSRF}}"><button>Disconnect</button></form>{{end}}</li>{{end}}</ul></main></body></html>`))

func (b *Browser) list(w http.ResponseWriter, r *http.Request) {
	state, ok := b.session(w, r)
	if !ok {
		return
	}
	items, err := upstreamoauthusecases.ListMyConnections(r.Context(), b.deps, b.TenantID, state.Subject)
	if err != nil {
		http.Error(w, "connections unavailable", http.StatusServiceUnavailable)
		return
	}
	result := r.URL.Query().Get("result")
	switch result {
	case "linked", "denied", "invalid_state", "exchange_failed", "unlinked":
	default:
		result = ""
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = connectionPage.Execute(w, struct {
		Items                  []upstreamoauthusecases.MyConnection
		CSRF, Result, BasePath string
	}{items, state.CSRF, result, b.BasePath})
}

func (b *Browser) authorize(w http.ResponseWriter, r *http.Request) {
	state, ok := b.session(w, r)
	if !ok {
		return
	}
	id := r.PathValue("connector")
	target, err := upstreamoauthusecases.StartLink(r.Context(), b.deps, upstreamoauthusecases.StartLinkInput{TenantID: b.TenantID, ConnectorID: id, UserID: state.Subject, RedirectURI: b.clientURLs().Callback(id)})
	if err != nil {
		http.Error(w, "connection unavailable", http.StatusForbidden)
		return
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (b *Browser) callback(w http.ResponseWriter, r *http.Request) {
	state, ok := b.session(w, r)
	if !ok {
		return
	}
	id := r.PathValue("connector")
	query := r.URL.Query()
	if b.Owners != nil {
		// 接続より先に保存し、本人を見分けられない接続を残さない。
		if err := b.Owners.SaveSubject(r.Context(), state.Subject, state.Claim); err != nil {
			http.Error(w, "connection unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	result, _ := upstreamoauthusecases.CompleteLink(r.Context(), b.deps, upstreamoauthusecases.CompleteLinkInput{TenantID: b.TenantID, ConnectorID: id, UserID: state.Subject, State: query.Get("state"), Code: query.Get("code"), UpstreamError: query.Get("error"), ResponseIssuer: query.Get("iss"), RedirectURI: b.clientURLs().Callback(id)})
	b.forgetUnconnected(r.Context(), state.Subject)
	http.Redirect(w, r, b.BasePath+"?result="+url.QueryEscape(result), http.StatusSeeOther)
}

// forgetUnconnected は、接続を持たない本人のクレームの値を消す。失敗しても接続の操作の結果は変えない。
func (b *Browser) forgetUnconnected(ctx context.Context, userID string) {
	if b.Owners == nil {
		return
	}
	if connections, err := b.Module.Connections.ListByUser(ctx, b.TenantID, userID); err == nil && len(connections) == 0 {
		_ = b.Owners.DeleteSubject(ctx, userID)
	}
}

func (b *Browser) unlink(w http.ResponseWriter, r *http.Request) {
	state, ok := b.session(w, r)
	if !ok {
		return
	}
	if err := upstreamoauthusecases.Unlink(r.Context(), b.deps, b.TenantID, r.PathValue("connector"), state.Subject); err != nil {
		http.Error(w, "connection unavailable", http.StatusForbidden)
		return
	}
	b.forgetUnconnected(r.Context(), state.Subject)
	http.Redirect(w, r, b.BasePath+"?result=unlinked", http.StatusSeeOther)
}

func (b *Browser) securityEvent(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "application/secevent+jwt" {
		http.Error(w, "invalid event content type", http.StatusBadRequest)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "invalid event", http.StatusBadRequest)
		return
	}
	claims, err := b.VerifyEvent(r.Context(), string(raw), b.PublicURL+b.BasePath+"/security-events")
	if err != nil {
		http.Error(w, "invalid event", http.StatusBadRequest)
		return
	}
	sub, _ := claims["sub_id"].(map[string]any)
	subject, _ := sub["sub"].(string)
	userID, known := b.UserID(subject)
	if sub["format"] != "iss_sub" || sub["iss"] != b.Issuer || !known {
		http.Error(w, "invalid event subject", http.StatusBadRequest)
		return
	}
	received, _ := claims["events"].(map[string]any)
	iat, valid := claims["iat"].(float64)
	if !valid || iat <= 0 || len(received) != 1 || time.Unix(int64(iat), 0).After(time.Now().Add(time.Minute)) {
		http.Error(w, "invalid event", http.StatusBadRequest)
		return
	}
	eventTime := iat
	if value, exists := claims["toe"]; exists {
		seconds, ok := value.(float64)
		if !ok || seconds <= 0 || math.Floor(seconds) > iat {
			http.Error(w, "invalid event", http.StatusBadRequest)
			return
		}
		eventTime = seconds
	}
	for kind := range received {
		status := ""
		switch kind {
		case "https://schemas.openid.net/secevent/risc/event-type/account-disabled":
			status = "disabled"
		case "https://schemas.openid.net/secevent/risc/event-type/account-enabled":
			status = "active"
		case "https://schemas.openid.net/secevent/risc/event-type/account-purged":
			status = "purged"
		}
		if status != "" {
			seconds, fraction := math.Modf(eventTime)
			if err := b.Module.Lifecycle.Apply(r.Context(), b.TenantID, userID, status, time.Unix(int64(seconds), int64(fraction*1e9)).Round(time.Microsecond)); err != nil {
				http.Error(w, "event unavailable", http.StatusServiceUnavailable)
				return
			}
			b.forgetUnconnected(r.Context(), userID)
		}
	}
	w.WriteHeader(http.StatusAccepted)
}
