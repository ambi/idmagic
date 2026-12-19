package handlers_http

import (
	"net/http"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/labstack/echo/v5"
)

const (
	authorizationTransactionCookie = "idmagic_transaction"
)

type browserFlowResponse struct {
	Next       string `json:"next,omitempty"`
	RedirectTo string `json:"redirect_to,omitempty"`
}

type transactionResponse struct {
	ScopeHints               map[string]*permissionImpactResponse `json:"scope_hints,omitempty"`
	Kind                     string                               `json:"kind"`
	CSRFToken                string                               `json:"csrf_token"`
	ClientName               string                               `json:"client_name,omitempty"`
	Scopes                   []string                             `json:"scopes,omitempty"`
	AuthorizationDetails     []consentDetailView                  `json:"authorization_details,omitempty"`
	AggregationResourceNames []string                             `json:"aggregation_resource_names,omitempty"`
	// SecondFactorMethods は kind=totp (第二要素待ち) のときに利用できる method 一覧
	// (totp / webauthn / recovery_code)。UI が第二要素選択画面の選択肢に使う。
	SecondFactorMethods []string `json:"second_factor_methods,omitempty"`
	// CanRememberDevice はテナントが信頼済みデバイスを有効にしているかどうか。
	// false のとき UI は「このデバイスを記憶する」の導線を出さない。
	CanRememberDevice bool `json:"can_remember_device,omitempty"`
}

// consentDetailView は同意画面に提示する authorization_details の人間可読表現。
type consentDetailView struct {
	Impact      *permissionImpactResponse `json:"impact,omitempty"`
	Type        string                    `json:"type"`
	Description string                    `json:"description,omitempty"`
	Summary     string                    `json:"summary"`
	Lines       []string                  `json:"lines,omitempty"`
}

// authorizationNext は認可の続きの行き先である。どれか一つだけを持つ。
type authorizationNext struct {
	// Path は IdMagic の画面への遷移で、トランザクションを続ける。
	Path string
	// RedirectTo は IdMagic の画面への遷移で、呼び出し元はトランザクションの Cookie を消す。
	RedirectTo string
	// Response はクライアントへの応答で、トランザクションを終える。
	Response *authorizationResponse
}

func respondNext(r authorizationResponse) authorizationNext {
	return authorizationNext{Response: &r}
}

// ends は、この行き先でトランザクションを終えるかを返す。
func (n authorizationNext) ends() bool { return n.RedirectTo != "" || n.Response != nil }

// redirectAuthorizationNext はブラウザーの遷移として行き先を書く。
func redirectAuthorizationNext(c *echo.Context, next authorizationNext) error {
	switch {
	case next.Response != nil:
		return writeAuthorizationResponse(c, *next.Response, http.StatusFound)
	case next.RedirectTo != "":
		return c.Redirect(http.StatusFound, next.RedirectTo)
	}
	return c.Redirect(http.StatusSeeOther, next.Path)
}

// writeAuthorizationNext は JSON の API の続きとして行き先を書き、行き先がトランザクションを
// 終えるならトランザクションの Cookie を扱う。
func (d Deps) writeAuthorizationNext(c *echo.Context, requestID string, next authorizationNext) error {
	switch {
	case next.Response != nil:
		return d.writeBrowserAuthorizationResponse(c, requestID, *next.Response)
	case next.RedirectTo != "":
		d.clearTransactionCookie(c)
		return support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{RedirectTo: next.RedirectTo})
	}
	return support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{Next: next.Path})
}
