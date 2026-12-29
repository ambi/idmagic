// /api/account/v1/profile — エンドユーザ自身のプロフィール参照・編集 (self-service)。
package handlers_http

import (
	"errors"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	httpdeps "github.com/ambi/idmagic/idmagic/idmanagement/internal/deps_http"
	idmusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/usecases"
	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type AccountProfileResponse struct {
	ID                string                                     `json:"id"`
	PreferredUsername string                                     `json:"preferred_username"`
	Name              *string                                    `json:"name,omitempty"`
	GivenName         *string                                    `json:"given_name,omitempty"`
	FamilyName        *string                                    `json:"family_name,omitempty"`
	Email             *string                                    `json:"email,omitempty"`
	EmailVerified     bool                                       `json:"email_verified"`
	MfaEnrolled       bool                                       `json:"mfa_enrolled"`
	Status            idmdomain.UserStatus                       `json:"status"`
	Attributes        map[string]httpdeps.AttributeValueResponse `json:"attributes"`
	// ReadableAttributes は self が参照できる属性定義。
	ReadableAttributes []httpdeps.UserAttributeDefResponse `json:"readable_attributes"`
	// EditableAttributes は self が編集できる属性定義 (editable_by_user=true)。
	// UI がフォームを描画するために型・multi_valued 等のメタを併せて返す。
	EditableAttributes []httpdeps.UserAttributeDefResponse `json:"editable_attributes"`
}

// accountSummaryResponse は portal home 用のアカウント概要 (self-service)。
// admin shell 用の AccountContext とは別契約で roles を含めない。
type accountSummaryResponse struct {
	ID                string                     `json:"id"`
	PreferredUsername string                     `json:"preferred_username"`
	Name              *string                    `json:"name,omitempty"`
	Email             *string                    `json:"email,omitempty"`
	EmailVerified     bool                       `json:"email_verified"`
	MfaEnrolled       bool                       `json:"mfa_enrolled"`
	Status            idmdomain.UserStatus       `json:"status"`
	LastLoginAt       *time.Time                 `json:"last_login_at,omitempty"`
	PasswordChangedAt *time.Time                 `json:"password_changed_at,omitempty"`
	RequiredActions   []idmdomain.RequiredAction `json:"required_actions"`
}

type accountProfileUpdateRequest struct {
	Name       *string                               `json:"name"`
	GivenName  *string                               `json:"given_name"`
	FamilyName *string                               `json:"family_name"`
	Attributes *map[string]userdomain.AttributeValue `json:"attributes"`
}

func toAccountProfileResponse(user *userdomain.User, defs []userdomain.UserAttributeDef) AccountProfileResponse {
	return AccountProfileResponse{
		ID: user.ID, PreferredUsername: user.PreferredUsername,
		Name: user.Name, GivenName: user.GivenName, FamilyName: user.FamilyName,
		Email: user.Email, EmailVerified: user.EmailVerified, MfaEnrolled: user.MfaEnrolled,
		Status:             user.Lifecycle.EffectiveStatus(),
		Attributes:         httpdeps.ToAttributeValuesResponse(userusecases.SelfReadableAttributes(user.Attributes, defs)),
		ReadableAttributes: httpdeps.ToUserAttributeDefsResponse(userusecases.SelfReadableAttributeDefs(defs)),
		EditableAttributes: httpdeps.ToUserAttributeDefsResponse(userusecases.EditableAttributeDefs(defs)),
	}
}

func accountProfileDeps(d Deps) userusecases.AccountProfileDeps {
	return userusecases.AccountProfileDeps{
		UserRepo: d.UserRepo, AttrSchemaRepo: d.AttrSchemaRepo, Emit: d.LegacyEmit(),
	}
}

func toAccountSummaryResponse(user *userdomain.User) accountSummaryResponse {
	actions := user.Lifecycle.RequiredActions
	if actions == nil {
		actions = []idmdomain.RequiredAction{}
	}
	return accountSummaryResponse{
		ID: user.ID, PreferredUsername: user.PreferredUsername, Name: user.Name,
		Email: user.Email, EmailVerified: user.EmailVerified, MfaEnrolled: user.MfaEnrolled,
		Status:            user.Lifecycle.EffectiveStatus(),
		LastLoginAt:       user.Lifecycle.LastLoginAt,
		PasswordChangedAt: user.Lifecycle.PasswordChangedAt,
		RequiredActions:   actions,
	}
}

func HandleGetAccountSummary(d Deps, c *echo.Context) error {
	r := contract.GetAccountSummary{}
	me, err := readSelf(d, c, r)
	if me == nil {
		return err
	}
	return r.Status200(c, contract.JSON(toAccountSummaryResponse(me.user)))
}

func HandleGetAccountProfile(d Deps, c *echo.Context) error {
	r := contract.GetUserProfile{}
	me, err := readSelf(d, c, r)
	if me == nil {
		return err
	}
	return r.Status200(c, contract.JSON(toAccountProfileResponse(me.user, me.defs)))
}

func HandleUpdateAccountProfile(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.UpdateUserProfile{}
	sub, err := requireAuthenticatedSub(d, c)
	if err != nil {
		return contract.RefuseAccount(c, err, r)
	}
	var input accountProfileUpdateRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	user, defs, err := userusecases.UpdateUserProfile(c.Request().Context(), accountProfileDeps(d),
		userusecases.UpdateUserProfileInput{
			Sub: sub, Name: input.Name, GivenName: input.GivenName, FamilyName: input.FamilyName,
			Attributes: input.Attributes, Now: clock.Now(),
		})
	if body, ok := attributeNotEditable(err); ok {
		return r.Status403(c, body)
	}
	if body, ok := selfMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := attributeValueConflict(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidAttribute(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toAccountProfileResponse(user, defs)))
}

// requireAuthenticatedSub は認証済み (pending でない) セッションの sub を返す。
// self-service では actor == target なので sub をそのまま操作対象に使う。
func requireAuthenticatedSub(d Deps, c *echo.Context) (string, error) {
	authn, err := d.Authenticate(c)
	if err != nil {
		return "", err
	}
	if authn == nil || authn.Pending() {
		return "", support.ErrAdminAuthenticationRequired
	}
	return authn.Subject(), nil
}

// 本人の API の use case が返すエラーを、状態コードの種類ごとに分類する。
// どの状態コードで書くかは、操作が宣言した型のメソッドで選ぶ。

// selfMissing は、要求の本人の利用者がこのテナントになければ、その本文を返す。
func selfMissing(err error) (contract.Body, bool) {
	if errors.Is(err, idmusecases.ErrUserNotFound) {
		return contract.Problem("user_not_found", "The user does not exist."), true
	}
	return contract.Body{}, false
}

// attributeNotEditable は、本人が編集できない属性を変えようとしていれば、その本文を返す。
func attributeNotEditable(err error) (contract.Body, bool) {
	if errors.Is(err, userusecases.ErrAttributeNotEditable) {
		return contract.Problem("attribute_not_editable", "This attribute cannot be edited."), true
	}
	return contract.Body{}, false
}

// attributeValueConflict は、一意な属性の値がほかの利用者と重なれば、その本文を返す。
func attributeValueConflict(err error) (contract.Body, bool) {
	if _, ok := errors.AsType[*userports.UniqueAttributeConflictError](err); ok {
		return contract.Problem("attribute_value_conflict", "Another user already has this value for a unique attribute."), true
	}
	return contract.Body{}, false
}

// invalidAttribute は、属性の値がテナントの属性スキーマに適合しなければ、その本文を返す。
// docs/design/application/api-guidelines.md は 400 を「リクエストを解析できない」、422 を「解析できた内容が
// 業務規則に違反する」と分ける。スキーマへの適合は後者なので、同じ違反を UpdateAdminUser も 422 で返す。
func invalidAttribute(err error) (contract.Body, bool) {
	if errors.Is(err, userusecases.ErrInvalidAttribute) {
		return contract.Problem("invalid_attribute", "The attribute does not conform to the schema."), true
	}
	return contract.Body{}, false
}

// accountReadResponses は、本人の記録を読む操作の型が満たす。
type accountReadResponses interface {
	contract.Unauthorized
	Status200(c *echo.Context, body contract.Body) error
	Status404(c *echo.Context, body contract.Body) error
}

// self は、認証済みの本人の sub、利用者、属性の定義である。
type self struct {
	sub  string
	user *userdomain.User
	defs []userdomain.UserAttributeDef
}

// readSelf は、認証済みの本人を読む。拒否を書いたときと失敗したときは nil を返す。
func readSelf(d Deps, c *echo.Context, r accountReadResponses) (*self, error) {
	sub, err := requireAuthenticatedSub(d, c)
	if err != nil {
		return nil, contract.RefuseAccount(c, err, r)
	}
	user, defs, err := userusecases.GetUserProfile(c.Request().Context(), accountProfileDeps(d), sub)
	if body, ok := selfMissing(err); ok {
		return nil, r.Status404(c, body)
	}
	if err != nil {
		return nil, err
	}
	return &self{sub: sub, user: user, defs: defs}, nil
}

// requireStepUpSub は認証済みセッションを解決し、step-up gate を通過した sub を返す
// (primary email 変更など高 sensitivity な identity 操作用)。
func requireStepUpSub(d Deps, c *echo.Context) (string, error) {
	return d.AccountIdentity.RequireStepUpSub(c)
}
