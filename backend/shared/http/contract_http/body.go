// Package contract_http は、TypeSpec の各操作が宣言した状態コードの応答だけを書ける型を提供する。
//
// 操作ごとの型（operations_gen.go）は、宣言した状態コードごとに Status<NNN> のメソッドを持つ。
// 本文の書き方は状態コードを持たない Body で渡すので、宣言にない状態コードを書く呼び出しはコンパイルできない。
// 担保するルールは docs/design/application/api-guidelines.md の「ステータスコードの宣言」。
package contract_http

import (
	"errors"
	"io"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

// ErrBodyMissing は、本文の書き方を持たないゼロ値の Body を書こうとしたことを表す。
var ErrBodyMissing = errors.New("contract_http: response body is not set")

// Body は状態コードを決めずに応答の本文とヘッダーを書く。状態コードは操作ごとの型のメソッドが決める。
type Body struct {
	write func(c *echo.Context, status int) error
}

func (b Body) writeWith(c *echo.Context, status int) error {
	if b.write == nil {
		return ErrBodyMissing
	}
	return b.write(c, status)
}

// Problem は support_http.WriteProblem と同じ RFC 9457 の Problem Details を書く。
func Problem(code, detail string) Body {
	return Body{write: func(c *echo.Context, status int) error {
		return support.WriteProblem(c, status, code, detail)
	}}
}

// ProblemWith は、拡張の欄を持つ Problem Details を書く。extend は Problem と同じ基本の欄を受け取り、
// それを埋め込んだ本文を返す。
func ProblemWith(code, detail string, extend func(support.Problem) any) Body {
	return Body{write: func(c *echo.Context, status int) error {
		return support.WriteProblemBody(c, status, extend(support.NewProblem(c, status, code, detail)))
	}}
}

// JSON は Cache-Control: no-store を付けて JSON を書く。
func JSON(body any) Body {
	return Body{write: func(c *echo.Context, status int) error {
		return support.NoStoreJSON(c, status, body)
	}}
}

// ETagJSON は support_http.ETagJSON と同じく、本文から計算したタグを付けて JSON を書く。
// 本文と異なる表現からタグを計算したときは、そのタグを explicitTag に渡す。
func ETagJSON(body any, explicitTag ...string) Body {
	return Body{write: func(c *echo.Context, status int) error {
		return support.ETagJSON(c, status, body, explicitTag...)
	}}
}

// NoContent は Cache-Control: no-store を付けて本文のない応答を書く。
func NoContent() Body {
	return Body{write: func(c *echo.Context, status int) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.NoContent(status)
	}}
}

// Unauthorized は、未認証の拒否（401）を宣言した操作の型が満たす。
type Unauthorized interface {
	Status401(c *echo.Context, body Body) error
}

// Refusals は、認証と認可の前提判定の拒否を宣言した操作の型が満たす。
// 前提判定は要求ごとに未認証と権限不足のどちらも起こり得るので、両方の宣言を求める。
type Refusals interface {
	Unauthorized
	Status403(c *echo.Context, body Body) error
}

// RefuseInvalidToken は、RFC 6750 の無効なアクセストークンの拒否（401 invalid_token）を書く。
// トークンの拒否でなければ false を返し、何も書かない。
func RefuseInvalidToken(c *echo.Context, err error, r Unauthorized) (bool, error) {
	if _, ok := errors.AsType[*support.InvalidTokenError](err); ok {
		support.SetBearerChallenge(c, "invalid_token", "")
		return true, r.Status401(c, Problem("invalid_token", "The access token is invalid."))
	}
	return false, nil
}

// RefuseAccessToken は、RFC 6750 のアクセストークンの拒否を書く。スコープで操作を許す
// 前提判定（管理 API のトークン）の拒否に使う。トークンの拒否でなければ false を返し、何も書かない。
func RefuseAccessToken(c *echo.Context, err error, r Refusals) (bool, error) {
	if handled, result := RefuseInvalidToken(c, err, r); handled {
		return true, result
	}
	if scopeErr, ok := errors.AsType[*support.InsufficientScopeError](err); ok {
		support.SetBearerChallenge(c, "insufficient_scope", scopeErr.Required)
		return true, r.Status403(c, Problem("insufficient_scope", "The required scope is missing."))
	}
	return false, nil
}

// RefuseAccount は、利用者本人の操作の前提判定（セッションかアクセストークンの本人の解決）が
// 返したエラーを、無効なアクセストークンか未認証の 401 にする。ほかのエラーはそのまま返す。
// スコープの足りないトークンの 403 insufficient_scope は、共通のエラーハンドラーが書く。
func RefuseAccount(c *echo.Context, err error, r Unauthorized) error {
	if handled, result := RefuseInvalidToken(c, err, r); handled {
		return result
	}
	if errors.Is(err, support.ErrAdminAuthenticationRequired) {
		return r.Status401(c, Problem("authentication_required", "An authenticated session is required."))
	}
	return err
}

// RefuseStepUp は、ステップアップ認証を満たさない要求を、届いた資格情報に合わせて拒否する
// (REQ-AUTHENTICATION-039)。support_http.WriteStepUpRequired と同じ応答を書く。
func RefuseStepUp(c *echo.Context, r Refusals) error {
	if support.SetStepUpChallenge(c, support.StepUpChallenge{MaxAgeSeconds: support.StepUpMaxAgeSeconds}) {
		return r.Status401(c, Problem("insufficient_user_authentication", "A more recent authentication is required."))
	}
	return r.Status403(c, Problem("step_up_required", "This operation requires reauthentication."))
}

// Blob は、指定した Content-Type でバイト列を書く。キャッシュの扱いなどのヘッダーは呼び出し元が先に決める。
func Blob(contentType string, data []byte) Body {
	return Body{write: func(c *echo.Context, status int) error {
		return c.Blob(status, contentType, data)
	}}
}

// Stream は、指定した Content-Type で読み手の内容を書く。読み手を閉じるのは呼び出し元である。
func Stream(contentType string, reader io.Reader) Body {
	return Body{write: func(c *echo.Context, status int) error {
		return c.Stream(status, contentType, reader)
	}}
}
