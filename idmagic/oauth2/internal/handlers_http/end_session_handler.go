package handlers_http

import (
	"bytes"
	"context"
	"html/template"
	"net/http"
	"net/url"
	"time"

	logoutdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/logout/domain"
	logoutusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/logout/usecases"
	tokenusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/token/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/labstack/echo/v5"
)

// handleEndSession は RP-Initiated Logout 1.0 endpoint。id_token_hint が
// あれば署名・iss・aud・sub・sid を検証して対象 sid を解決し (client_id パラメータと
// 矛盾する hint は拒否)、無ければ browser cookie による既存の解決方法にフォールバック
// する。ローカル revoke (LoginSession + 同じ sid を持つ RefreshTokenRecord) を
// 確定させてから post_logout_redirect_uri へリダイレクトする。
func (d Deps) handleEndSession(c *echo.Context) error {
	ctx := c.Request().Context()

	idTokenHint := c.QueryParam("id_token_hint")
	if idTokenHint == "" {
		idTokenHint = c.Request().PostFormValue("id_token_hint")
	}
	clientID := c.QueryParam("client_id")
	if clientID == "" {
		clientID = c.Request().PostFormValue("client_id")
	}
	post := c.QueryParam("post_logout_redirect_uri")
	if post == "" {
		post = c.Request().PostFormValue("post_logout_redirect_uri")
	}

	target, err := tokenusecases.ResolveEndSession(ctx, tokenusecases.EndSessionDeps{
		ClientRepo: d.ClientRepo, HintVerifier: d.IDTokenHintVerifier,
		SessionOwner: loginSessionOwner{sessions: d.LoginSessions},
	}, tokenusecases.EndSessionInput{ClientID: clientID, PostLogoutRedirectURI: post, IDTokenHint: idTokenHint})
	if err != nil {
		return writeOAuthRequestError(c, err)
	}

	redirectURI, toClient, err := endSessionRedirect(c, target)
	if err != nil {
		return err
	}
	settled := d.endLocalSession(c, target.Sid, target.Subject)
	targets := d.propagateLogout(c, settled)
	if len(targets) > 0 {
		return renderFrontChannelLogout(c, targets, redirectURI)
	}
	// RP の post_logout_redirect_uri へは 302、RP がなければ IdMagic の状態画面へ 303 で送る。
	if toClient {
		return c.Redirect(http.StatusFound, redirectURI)
	}
	return c.Redirect(http.StatusSeeOther, redirectURI)
}

// LoginSessions は、ログアウトでログインセッションを解決して終わらせる。Authentication が
// 所有し、組み立て地点が結ぶ。セッションの配線が無い構成では nil になる。
type LoginSessions interface {
	SessionIDFromCookie(ctx context.Context, cookieHeader string) string
	// Owner は sid のセッションの主体を返す。有効なセッションがなければ ok=false。
	Owner(ctx context.Context, sid string) (sub string, ok bool, err error)
	// End は sid のセッションを終わらせ、その主体を返す。有効なセッションを読めなければ found=false。
	End(ctx context.Context, sid string, now time.Time) (subject string, found bool, err error)
}

// loginSessionOwner は LoginSessions を、id_token_hint の sub と対象セッションの主体を
// 照合する use case が必要とする形へ合わせる。セッションの配線が無い構成ではローカル失効も
// 起きないので、見つからないものとして扱う。
type loginSessionOwner struct{ sessions LoginSessions }

func (l loginSessionOwner) LoginSessionOwner(ctx context.Context, sid string) (string, bool, error) {
	if l.sessions == nil {
		return "", false, nil
	}
	return l.sessions.Owner(ctx, sid)
}

type settledLogout struct {
	sid, subject string
	settled      bool
}

func (d Deps) endLocalSession(c *echo.Context, sid, subject string) settledLogout {
	ctx := c.Request().Context()
	now := clock.Now()
	if d.LoginSessions == nil {
		return settledLogout{}
	}
	if sid == "" {
		sid = d.LoginSessions.SessionIDFromCookie(ctx, c.Request().Header.Get("Cookie"))
	}
	if sid != "" {
		owner, found, err := d.LoginSessions.End(ctx, sid, now)
		if !found {
			d.clearSessionCookie(c)
			return settledLogout{sid: sid}
		}
		if subject == "" {
			subject = owner
		}
		if err != nil {
			d.clearSessionCookie(c)
			return settledLogout{sid: sid, subject: subject}
		}
		if d.RefreshStore != nil {
			if err := tokenusecases.RevokeTokensBySid(ctx, tokenusecases.RevokeDeps{RefreshStore: d.RefreshStore}, sid, now); err != nil {
				d.clearSessionCookie(c)
				return settledLogout{sid: sid, subject: subject}
			}
		}
		d.clearSessionCookie(c)
		return settledLogout{sid: sid, subject: subject, settled: true}
	}
	d.clearSessionCookie(c)
	return settledLogout{}
}

func (d Deps) propagateLogout(c *echo.Context, logout settledLogout) []logoutdomain.FrontChannelLogoutTarget {
	if !logout.settled || d.ClientSessionStore == nil {
		return nil
	}
	ctx := c.Request().Context()
	issuer := support.RequestIssuer(c, d.Issuer)
	now := clock.Now()
	if d.LogoutNotificationStore != nil && d.JobEnqueuer != nil {
		_, err := logoutusecases.StartBackChannelLogout(ctx, logoutusecases.StartBackChannelLogoutDeps{
			ClientSessions: d.ClientSessionStore, Clients: d.ClientRepo, Notifications: d.LogoutNotificationStore, NewID: spec.NewUUIDv4,
			Enqueue: d.JobEnqueuer.Enqueue,
		}, logout.sid, logout.subject, issuer, now)
		if err != nil {
			logging.Error(ctx, "oauth2: back-channel logout enqueue failed", "error", err, "sid", logout.sid)
		}
	}
	targets, err := logoutusecases.FrontChannelLogoutTargets(ctx, logoutusecases.FrontChannelLogoutDeps{ClientSessions: d.ClientSessionStore, Clients: d.ClientRepo}, logout.sid, issuer)
	if err != nil {
		logging.Error(ctx, "oauth2: front-channel logout target resolution failed", "error", err, "sid", logout.sid)
		return nil
	}
	return targets
}

// endSessionRedirect は、ログアウト後の戻り先と、それが RP の post_logout_redirect_uri であるかを返す。
func endSessionRedirect(c *echo.Context, target *tokenusecases.EndSessionTarget) (string, bool, error) {
	if target.Client == nil {
		return "/status?state=signed-out", false, nil
	}
	u, err := url.Parse(target.RedirectURI)
	if err != nil {
		return "", false, writeOAuthRequestError(c, tokenusecases.NewOAuthError("invalid_request", "invalid post_logout_redirect_uri"))
	}
	query := u.Query()
	state := c.QueryParam("state")
	if state == "" {
		state = c.Request().PostFormValue("state")
	}
	if state != "" {
		query.Set("state", state)
	}
	u.RawQuery = query.Encode()
	return u.String(), true, nil
}

// frontChannelLogoutTemplate は RP の iframe を読み込み、すべて読み終えた後に「続ける」
// リンクの先へ遷移する (REQ-OAUTH2-023)。戻り先はリンクの href にだけ置き、スクリプトは
// 固定の support.FrontChannelLogoutScript にする。応答ごとに変わる値をスクリプトへ埋め込むと、
// CSP の静的なハッシュで許可できなくなる。
var frontChannelLogoutTemplate = template.Must(template.New("front-channel-logout").Parse(`<!doctype html>
<html><head><meta charset="utf-8"><title>Signing out</title></head>
<body>
{{range .Targets}}<iframe title="Sign out {{.ClientID}}" src="{{.IframeURI}}" hidden></iframe>{{end}}
<p><a id="continue" href="{{.RedirectURI}}">Continue</a></p>
<script>{{.Script}}</script>
</body></html>`))

func renderFrontChannelLogout(c *echo.Context, targets []logoutdomain.FrontChannelLogoutTarget, redirectURI string) error {
	var body bytes.Buffer
	if err := frontChannelLogoutTemplate.Execute(&body, struct {
		Targets     []logoutdomain.FrontChannelLogoutTarget
		RedirectURI string
		Script      template.JS
	}{Targets: targets, RedirectURI: redirectURI, Script: template.JS(support.FrontChannelLogoutScript)}); err != nil {
		return err
	}
	iframeURIs := make([]string, 0, len(targets))
	for _, target := range targets {
		iframeURIs = append(iframeURIs, target.IframeURI)
	}
	support.SetFrontChannelLogoutCSP(c, iframeURIs)
	return c.HTML(http.StatusOK, body.String())
}
