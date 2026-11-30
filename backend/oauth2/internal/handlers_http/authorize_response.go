package handlers_http

import (
	"bytes"
	"html/template"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"time"

	signinports "github.com/ambi/idmagic/backend/authentication/signin/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

// authorizationResponse は redirect_uri へ返す認可の応答（成功かエラー）である。Mode が返し方を
// 決め、query は Location のクエリに、form_post は自動送信のフォームに Parameters を載せる
// (REQ-OAUTH2-103)。
type authorizationResponse struct {
	RedirectURI string
	Mode        spec.ResponseMode
	Parameters  url.Values
}

func authorizationCodeResponse(req *oauthdomain.AuthorizationRequest, iss, code string) authorizationResponse {
	parameters := url.Values{"code": {code}}
	if req.StateParam != nil {
		parameters.Set("state", *req.StateParam)
	}
	// RFC 9207 §2: Authorization Server Issuer Identification (mix-up 攻撃対策)。
	parameters.Set("iss", iss)
	return authorizationResponse{RedirectURI: req.RedirectURI, Mode: req.ResponseMode, Parameters: parameters}
}

func authorizationErrorResponse(req *oauthdomain.AuthorizationRequest, iss, code, description string) authorizationResponse {
	parameters := url.Values{"error": {code}}
	if description != "" {
		parameters.Set("error_description", description)
	}
	if req.StateParam != nil {
		parameters.Set("state", *req.StateParam)
	}
	// RFC 9207 §2: error response も含めて iss を必須にする。
	if iss != "" {
		parameters.Set("iss", iss)
	}
	return authorizationResponse{RedirectURI: req.RedirectURI, Mode: req.ResponseMode, Parameters: parameters}
}

func (r authorizationResponse) formPost() bool { return r.Mode == spec.ResponseModeFormPost }

// url は query の応答の Location である。redirect_uri が持つクエリは残す。
func (r authorizationResponse) url() string {
	u, _ := url.Parse(r.RedirectURI)
	query := u.Query()
	maps.Copy(query, r.Parameters)
	u.RawQuery = query.Encode()
	return u.String()
}

// writeAuthorizationResponse はブラウザーへ直接応答を書く。query は status のリダイレクト、
// form_post は自動送信のフォームである。
func writeAuthorizationResponse(c *echo.Context, r authorizationResponse, status int) error {
	if r.formPost() {
		return writeFormPost(c, r.RedirectURI, r.Parameters)
	}
	return c.Redirect(status, r.url())
}

// browserRedirectTarget は、JSON で応答する API の続きが SPA に渡す redirect_to を返す。SPA の
// 画面の CSP は form-action 'self' なので、form_post の応答は認可リクエストに保存し、IdMagic が
// フォームを返す /authorize/response へ SPA を移らせる。
func (d Deps) browserRedirectTarget(c *echo.Context, requestID string, r authorizationResponse) (string, error) {
	if !r.formPost() {
		return r.url(), nil
	}
	parameters := make(map[string]string, len(r.Parameters))
	for key := range r.Parameters {
		parameters[key] = r.Parameters.Get(key)
	}
	if err := d.RequestStore.SetPendingResponse(c.Request().Context(), requestID, parameters); err != nil {
		return "", err
	}
	return support.TenantRoute(c, "/authorize/response"), nil
}

// writeBrowserAuthorizationResponse は JSON の API の続きとして応答を返す。form_post では、
// /authorize/response が保存した応答を取り出すまでトランザクションの Cookie を残す。
func (d Deps) writeBrowserAuthorizationResponse(c *echo.Context, requestID string, r authorizationResponse) error {
	target, err := d.browserRedirectTarget(c, requestID, r)
	if err != nil {
		return err
	}
	if !r.formPost() {
		d.clearTransactionCookie(c)
	}
	return support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{RedirectTo: target})
}

// handleDeliverAuthorizationResponse は、API の続きが保存した form_post の応答を一度だけ返す。
func (d Deps) handleDeliverAuthorizationResponse(c *echo.Context) error {
	unavailable := &signinports.AuthorizationUnavailableError{Reason: "no authorization response is waiting for delivery"}
	cookie, err := c.Cookie(support.TenantCookieName(c, authorizationTransactionCookie))
	if err != nil || cookie.Value == "" {
		return writeTransactionError(c, unavailable)
	}
	ctx := c.Request().Context()
	req, err := d.RequestStore.Find(ctx, cookie.Value)
	if err != nil {
		return err
	}
	if req == nil || req.TenantID != support.RequestTenantID(c) || time.Now().After(req.ExpiresAt) {
		return writeTransactionError(c, unavailable)
	}
	parameters, err := d.RequestStore.TakePendingResponse(ctx, req.ID)
	if err != nil {
		return err
	}
	if len(parameters) == 0 {
		return writeTransactionError(c, unavailable)
	}
	d.clearTransactionCookie(c)
	values := url.Values{}
	for key, value := range parameters {
		values.Set(key, value)
	}
	return writeFormPost(c, req.RedirectURI, values)
}

type formPostField struct{ Name, Value string }

// formPostPage は OAuth 2.0 Form Post Response Mode の 2 節の自動送信のフォームである。html/template
// が属性の値を escape する。送信の script は固定の support.AutoSubmitScript だけであり、
// SetAutoPostFormCSP がそのハッシュを script-src に許す。
var formPostPage = template.Must(template.New("oauth-form-post").Parse(`<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>Submit This Form</title></head>
<body>
<form method="post" action="{{.Action}}">
{{range .Fields}}<input type="hidden" name="{{.Name}}" value="{{.Value}}">
{{end}}<noscript><button type="submit">Continue</button></noscript>
</form>
<script>{{.Script}}</script>
</body>
</html>
`))

func writeFormPost(c *echo.Context, redirectURI string, parameters url.Values) error {
	fields := make([]formPostField, 0, len(parameters))
	for _, key := range slices.Sorted(maps.Keys(parameters)) {
		fields = append(fields, formPostField{Name: key, Value: parameters.Get(key)})
	}
	var body bytes.Buffer
	if err := formPostPage.Execute(&body, struct {
		Action template.URL
		Fields []formPostField
		Script template.JS
	}{
		// redirect_uri は登録値と一致を確かめた値なので、ネイティブアプリの独自スキームも書き換えない。
		Action: template.URL(redirectURI),
		Fields: fields,
		Script: template.JS(support.AutoSubmitScript),
	}); err != nil {
		return err
	}
	support.SetAutoPostFormCSP(c, redirectURI)
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.HTML(http.StatusOK, body.String())
}
