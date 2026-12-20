package selfhost

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ambi/idmagic/backend/shared/spec"
	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	"github.com/ambi/idmagic/backend/upstreamoauth"
	upstreamoauthusecases "github.com/ambi/idmagic/backend/upstreamoauth/internal/usecases"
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

type Browser struct {
	config                       Config
	issuer, tenant, clientSecret string
	module                       upstreamoauth.Module
	deps                         upstreamoauthusecases.Deps
	cipher                       upstreamoauth.SecretCipher
	client                       *http.Client
	verify                       IdentityVerifier
	verifyEvent                  EventVerifier
}

func NewBrowser(config Config, issuer, tenant string, module upstreamoauth.Module, cipher upstreamoauth.SecretCipher, client *http.Client, verify IdentityVerifier, verifyEvent EventVerifier, emit func(spec.DomainEvent)) (*Browser, error) {
	secret, err := readSecret(config.LoginClientSecretFile)
	if err != nil {
		return nil, err
	}
	if verify == nil || verifyEvent == nil {
		return nil, errors.New("upstream OAuth requires verified user and security events")
	}
	return &Browser{
		config: config, issuer: issuer, tenant: tenant, clientSecret: secret, module: module, cipher: cipher, client: client, verify: verify, verifyEvent: verifyEvent,
		deps: upstreamoauthusecases.Deps{Connectors: module.Connectors, Connections: module.Connections, Attempts: module.Attempts, Upstream: module.Upstream, Emit: emit},
	}, nil
}

type browserState struct {
	Subject  string    `json:"sub,omitempty"`
	State    string    `json:"state,omitempty"`
	Nonce    string    `json:"nonce,omitempty"`
	Verifier string    `json:"verifier,omitempty"`
	CSRF     string    `json:"csrf,omitempty"`
	Expires  time.Time `json:"expires"`
}

func randomString() string {
	var data [32]byte
	_, _ = rand.Read(data[:])
	return base64.RawURLEncoding.EncodeToString(data[:])
}

func (b *Browser) writeCookie(w http.ResponseWriter, r *http.Request, name string, state browserState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	_, sealed, err := b.cipher.Encrypt(r.Context(), b.tenant, "upstreamoauth", "browser", b.issuer, name, string(raw))
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: base64.RawURLEncoding.EncodeToString(sealed), Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, Expires: state.Expires})
	return nil
}

func (b *Browser) readCookie(r *http.Request, name string) (browserState, error) {
	var state browserState
	cookie, err := r.Cookie(name)
	if err != nil {
		return state, err
	}
	sealed, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return state, err
	}
	plain, err := b.cipher.Decrypt(r.Context(), b.tenant, "upstreamoauth", "browser", b.issuer, name, 1, sealed)
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal([]byte(plain), &state); err != nil {
		return state, err
	}
	if !time.Now().Before(state.Expires) {
		return state, errors.New("session expired")
	}
	return state, nil
}

func (b *Browser) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+Path, b.list)
	mux.HandleFunc("GET "+Path+"/login", b.login)
	mux.HandleFunc("GET "+Path+"/login/callback", b.loginCallback)
	mux.HandleFunc("POST "+Path+"/{connector}/authorize", b.authorize)
	mux.HandleFunc("GET "+Path+"/{connector}/callback", b.callback)
	mux.HandleFunc("POST "+Path+"/{connector}/unlink", b.unlink)
	mux.HandleFunc("POST "+Path+"/security-events", b.securityEvent)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func (b *Browser) login(w http.ResponseWriter, r *http.Request) {
	state := browserState{State: randomString(), Nonce: randomString(), Verifier: randomString(), Expires: time.Now().Add(10 * time.Minute)}
	if err := b.writeCookie(w, r, loginCookie, state); err != nil {
		http.Error(w, "login unavailable", http.StatusServiceUnavailable)
		return
	}
	challenge := sha256.Sum256([]byte(state.Verifier))
	query := url.Values{"response_type": {"code"}, "scope": {"openid"}, "client_id": {b.config.LoginClientID}, "redirect_uri": {b.config.PublicURL + Path + "/login/callback"}, "state": {state.State}, "nonce": {state.Nonce}, "code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"}}
	http.Redirect(w, r, b.issuer+"/authorize?"+query.Encode(), http.StatusSeeOther)
}

func (b *Browser) loginCallback(w http.ResponseWriter, r *http.Request) {
	state, err := b.readCookie(r, loginCookie)
	http.SetCookie(w, &http.Cookie{Name: loginCookie, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	code := r.URL.Query().Get("code")
	if err != nil || state.State == "" || state.State != r.URL.Query().Get("state") || code == "" {
		http.Error(w, "invalid login", http.StatusForbidden)
		return
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {b.config.PublicURL + Path + "/login/callback"}, "code_verifier": {state.Verifier}}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, b.issuer+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		http.Error(w, "login unavailable", http.StatusServiceUnavailable)
		return
	}
	request.SetBasicAuth(b.config.LoginClientID, b.clientSecret)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := b.client.Do(request)
	if err != nil {
		http.Error(w, "login unavailable", http.StatusServiceUnavailable)
		return
	}
	defer func() { _ = response.Body.Close() }()
	var tokens struct {
		IDToken string `json:"id_token"`
	}
	if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&tokens) != nil {
		http.Error(w, "invalid login", http.StatusForbidden)
		return
	}
	subject, err := b.verify(r.Context(), tokens.IDToken, b.config.LoginClientID, state.Nonce)
	if err != nil || !sharedpg.IsUUIDText(subject) {
		http.Error(w, "invalid login", http.StatusForbidden)
		return
	}
	active, err := b.module.Lifecycle.Active(r.Context(), b.tenant, subject)
	if err != nil || !active {
		http.Error(w, "login unavailable", http.StatusForbidden)
		return
	}
	if err := b.writeCookie(w, r, sessionCookie, browserState{Subject: subject, CSRF: randomString(), Expires: time.Now().Add(time.Hour)}); err != nil {
		http.Error(w, "login unavailable", http.StatusServiceUnavailable)
		return
	}
	http.Redirect(w, r, Path, http.StatusSeeOther)
}

func (b *Browser) session(w http.ResponseWriter, r *http.Request) (browserState, bool) {
	state, err := b.readCookie(r, sessionCookie)
	if err != nil || state.Subject == "" {
		http.Redirect(w, r, Path+"/login", http.StatusSeeOther)
		return state, false
	}
	active, err := b.module.Lifecycle.Active(r.Context(), b.tenant, state.Subject)
	if err != nil || !active {
		http.Error(w, "connection access denied", http.StatusForbidden)
		return state, false
	}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != b.config.PublicURL || r.ParseForm() != nil || state.CSRF == "" || r.PostForm.Get("csrf") != state.CSRF {
			http.Error(w, "connection access denied", http.StatusForbidden)
			return state, false
		}
	}
	return state, true
}

var connectionPage = template.Must(template.New("connections").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Upstream OAuth connections</title></head><body><main><h1>Upstream OAuth connections</h1>{{if .Result}}<p role="status">{{.Result}}</p>{{end}}<ul>{{range .Items}}<li><h2>{{.Connector.Name}}</h2>{{if .Connection}}<p>{{.Connection.Status}}</p>{{else}}<p>Not connected</p>{{end}}<form method="post" action="/connections/{{.Connector.ID}}/authorize"><input type="hidden" name="csrf" value="{{$.CSRF}}"><button>Connect</button></form>{{if .Connection}}<form method="post" action="/connections/{{.Connector.ID}}/unlink"><input type="hidden" name="csrf" value="{{$.CSRF}}"><button>Disconnect</button></form>{{end}}</li>{{end}}</ul></main></body></html>`))

func (b *Browser) list(w http.ResponseWriter, r *http.Request) {
	state, ok := b.session(w, r)
	if !ok {
		return
	}
	items, err := upstreamoauthusecases.ListMyConnections(r.Context(), b.deps, b.tenant, state.Subject)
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
		Items        []upstreamoauthusecases.MyConnection
		CSRF, Result string
	}{items, state.CSRF, result})
}

func (b *Browser) authorize(w http.ResponseWriter, r *http.Request) {
	state, ok := b.session(w, r)
	if !ok {
		return
	}
	id := r.PathValue("connector")
	target, err := upstreamoauthusecases.StartLink(r.Context(), b.deps, upstreamoauthusecases.StartLinkInput{TenantID: b.tenant, ConnectorID: id, UserID: state.Subject, RedirectURI: b.config.PublicURL + Path + "/" + id + "/callback"})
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
	result, _ := upstreamoauthusecases.CompleteLink(r.Context(), b.deps, upstreamoauthusecases.CompleteLinkInput{TenantID: b.tenant, ConnectorID: id, UserID: state.Subject, State: query.Get("state"), Code: query.Get("code"), UpstreamError: query.Get("error"), RedirectURI: b.config.PublicURL + Path + "/" + id + "/callback"})
	http.Redirect(w, r, Path+"?result="+url.QueryEscape(result), http.StatusSeeOther)
}

func (b *Browser) unlink(w http.ResponseWriter, r *http.Request) {
	state, ok := b.session(w, r)
	if !ok {
		return
	}
	if err := upstreamoauthusecases.Unlink(r.Context(), b.deps, b.tenant, r.PathValue("connector"), state.Subject); err != nil {
		http.Error(w, "connection unavailable", http.StatusForbidden)
		return
	}
	http.Redirect(w, r, Path+"?result=unlinked", http.StatusSeeOther)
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
	claims, err := b.verifyEvent(r.Context(), string(raw), b.config.PublicURL+Path+"/security-events")
	if err != nil {
		http.Error(w, "invalid event", http.StatusBadRequest)
		return
	}
	sub, _ := claims["sub_id"].(map[string]any)
	subject, _ := sub["sub"].(string)
	if sub["format"] != "iss_sub" || sub["iss"] != b.issuer || !sharedpg.IsUUIDText(subject) {
		http.Error(w, "invalid event subject", http.StatusBadRequest)
		return
	}
	events, _ := claims["events"].(map[string]any)
	iat, valid := claims["iat"].(float64)
	if !valid || iat <= 0 || len(events) != 1 || time.Unix(int64(iat), 0).After(time.Now().Add(time.Minute)) {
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
	for kind := range events {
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
			if err := b.module.Lifecycle.Apply(r.Context(), b.tenant, subject, status, time.Unix(int64(seconds), int64(fraction*1e9)).Round(time.Microsecond)); err != nil {
				http.Error(w, "event unavailable", http.StatusServiceUnavailable)
				return
			}
		}
	}
	w.WriteHeader(http.StatusAccepted)
}
