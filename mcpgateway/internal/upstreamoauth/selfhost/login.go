package selfhost

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth"
)

const (
	loginTTL   = 10 * time.Minute
	sessionTTL = time.Hour
)

// ErrLoginDenied は、本人を確かめたが画面を使わせないか、本人を確かめられないことを表す。
var ErrLoginDenied = errors.New("login denied")

// Login はゲートウェイの画面へ OIDC の認可コードフローでログインさせ、セッションを暗号化した cookie に持つ。
// cookie はテナント、発行者、cookie の名前に束縛するので、別の画面とテナントでは開けない。
type Login struct {
	TenantID, Issuer    string
	PublicURL, BasePath string
	ClientID            string
	ClientSecret        string
	Scopes              []string
	SessionCookie       string
	LoginCookie         string
	Cipher              upstreamoauth.SecretCipher
	Client              *http.Client
	// Endpoints は認可とトークンのエンドポイントを返す。
	Endpoints func(ctx context.Context) (authorize, token string, err error)
	// Admit は ID トークンを検証し、画面を使わせる本人を返す。使わせなければ ErrLoginDenied を返す。
	Admit func(ctx context.Context, idToken, nonce string) (Identity, error)
}

// Identity はログインした本人である。
type Identity struct {
	// Subject は画面が本人を区別する識別子である。
	Subject string `json:"sub,omitempty"`
	// Claim は本人を表すクレームの値で、管理者が本人を見分けるために使う。
	Claim string `json:"claim,omitempty"`
}

// Session はログインした本人の状態である。
type Session struct {
	Identity
	State    string `json:"state,omitempty"`
	Nonce    string `json:"nonce,omitempty"`
	Verifier string `json:"verifier,omitempty"`
	// ReturnTo はログインの後に開く経路で、BasePath の下だけを受け付ける。
	ReturnTo string    `json:"return_to,omitempty"`
	CSRF     string    `json:"csrf,omitempty"`
	Expires  time.Time `json:"expires"`
}

// AcceptsCSRF は値がセッションの CSRF の値と一致するかを返す。
func (s Session) AcceptsCSRF(value string) bool {
	return s.CSRF != "" && subtle.ConstantTimeCompare([]byte(s.CSRF), []byte(value)) == 1
}

// Register はログインとコールバックの経路を足す。
func (l *Login) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET "+l.BasePath+"/login", l.start)
	mux.HandleFunc("GET "+l.BasePath+"/login/callback", l.callback)
}

// Session は要求の cookie から、期限内のセッションを返す。
func (l *Login) Session(r *http.Request) (Session, error) {
	state, err := l.readCookie(r, l.cookieName(l.SessionCookie))
	if err == nil && state.Subject == "" {
		err = errors.New("no session")
	}
	return state, err
}

// End はセッションの cookie を消す。
func (l *Login) End(w http.ResponseWriter) { l.clearCookie(w, l.SessionCookie) }

// secure は、公開のオリジンが HTTPS かを返す。HTTP はループバックだけで、設定の検証が通す。
func (l *Login) secure() bool { return strings.HasPrefix(l.PublicURL, "https://") }

// cookieName は、HTTP の公開のオリジンでは Secure を要する __Host- の接頭辞を外す。
func (l *Login) cookieName(name string) string {
	if l.secure() {
		return name
	}
	return strings.TrimPrefix(name, "__Host-")
}

func (l *Login) clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: l.cookieName(name), Path: "/", Secure: l.secure(), HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1}) //nolint:gosec // Secure は公開のオリジンが HTTPS なら必ず付き、ループバックの HTTP でだけ外れる。
}

func randomString() string {
	var data [32]byte
	_, _ = rand.Read(data[:])
	return base64.RawURLEncoding.EncodeToString(data[:])
}

func (l *Login) writeCookie(w http.ResponseWriter, r *http.Request, name string, state Session) error {
	name = l.cookieName(name)
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	_, sealed, err := l.Cipher.Encrypt(r.Context(), l.TenantID, "upstreamoauth", "browser", l.Issuer, name, string(raw))
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: base64.RawURLEncoding.EncodeToString(sealed), Path: "/", Secure: l.secure(), HttpOnly: true, SameSite: http.SameSiteLaxMode, Expires: state.Expires}) //nolint:gosec // Secure は公開のオリジンが HTTPS なら必ず付き、ループバックの HTTP でだけ外れる。
	return nil
}

func (l *Login) readCookie(r *http.Request, name string) (Session, error) {
	var state Session
	cookie, err := r.Cookie(name)
	if err != nil {
		return state, err
	}
	sealed, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return state, err
	}
	plain, err := l.Cipher.Decrypt(r.Context(), l.TenantID, "upstreamoauth", "browser", l.Issuer, name, 1, sealed)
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

// returnTo は、画面の下の経路だけをそのまま返し、ほかは画面の最初の経路にする。
func (l *Login) returnTo(target string) string {
	if !strings.HasPrefix(target, l.BasePath+"/") || path.Clean(target) != target || strings.ContainsAny(target, "\\?#%") {
		return l.BasePath
	}
	return target
}

func (l *Login) redirectURI() string { return l.PublicURL + l.BasePath + "/login/callback" }

func (l *Login) start(w http.ResponseWriter, r *http.Request) {
	authorize, _, err := l.Endpoints(r.Context())
	if err != nil {
		http.Error(w, "login unavailable", http.StatusServiceUnavailable)
		return
	}
	target, err := url.Parse(authorize)
	if err != nil {
		http.Error(w, "login unavailable", http.StatusServiceUnavailable)
		return
	}
	state := Session{State: randomString(), Nonce: randomString(), Verifier: randomString(), ReturnTo: l.returnTo(r.URL.Query().Get("return_to")), Expires: time.Now().Add(loginTTL)}
	if err := l.writeCookie(w, r, l.LoginCookie, state); err != nil {
		http.Error(w, "login unavailable", http.StatusServiceUnavailable)
		return
	}
	challenge := sha256.Sum256([]byte(state.Verifier))
	query := target.Query()
	for name, value := range map[string]string{
		"response_type": "code", "scope": strings.Join(l.Scopes, " "), "client_id": l.ClientID, "redirect_uri": l.redirectURI(),
		"state": state.State, "nonce": state.Nonce, "code_challenge": base64.RawURLEncoding.EncodeToString(challenge[:]), "code_challenge_method": "S256",
	} {
		query.Set(name, value)
	}
	target.RawQuery = query.Encode()
	http.Redirect(w, r, target.String(), http.StatusSeeOther)
}

func (l *Login) callback(w http.ResponseWriter, r *http.Request) {
	state, err := l.readCookie(r, l.cookieName(l.LoginCookie))
	l.clearCookie(w, l.LoginCookie)
	code := r.URL.Query().Get("code")
	if err != nil || state.State == "" || state.State != r.URL.Query().Get("state") || code == "" {
		http.Error(w, "invalid login", http.StatusForbidden)
		return
	}
	_, endpoint, err := l.Endpoints(r.Context())
	if err != nil {
		http.Error(w, "login unavailable", http.StatusServiceUnavailable)
		return
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {l.redirectURI()}, "code_verifier": {state.Verifier}}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		http.Error(w, "login unavailable", http.StatusServiceUnavailable)
		return
	}
	request.SetBasicAuth(url.QueryEscape(l.ClientID), url.QueryEscape(l.ClientSecret))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := l.Client.Do(request)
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
	identity, err := l.Admit(r.Context(), tokens.IDToken, state.Nonce)
	switch {
	case errors.Is(err, ErrLoginDenied):
		http.Error(w, "invalid login", http.StatusForbidden)
		return
	case err != nil:
		http.Error(w, "login unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := l.writeCookie(w, r, l.SessionCookie, Session{Identity: identity, CSRF: randomString(), Expires: time.Now().Add(sessionTTL)}); err != nil {
		http.Error(w, "login unavailable", http.StatusServiceUnavailable)
		return
	}
	http.Redirect(w, r, l.returnTo(state.ReturnTo), http.StatusSeeOther)
}
