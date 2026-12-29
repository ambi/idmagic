package handlers_http

import (
	"errors"

	idmusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/usecases"
	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
)

// 管理 API のユーザーの操作が返す Problem Details。どの状態コードで返すかは、そのエラーを返す
// use case を呼ぶ操作が、宣言した型のメソッドで選ぶ。判定の関数は本文だけを返し、応答を書かない。
var problemInvalidJSONBody = contract.Problem("invalid_request", "The JSON request body is invalid.")

// userMissing は、対象のユーザーがなければ user_not_found の本文を返す。
func userMissing(err error) (contract.Body, bool) {
	if errors.Is(err, idmusecases.ErrUserNotFound) {
		return contract.Problem("user_not_found", "The user does not exist."), true
	}
	return contract.Body{}, false
}

// userConflict は、ほかのユーザーの識別子やユーザーの削除の状態と衝突する要求であれば、その本文を返す。
func userConflict(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, userusecases.ErrUsernameConflict):
		return contract.Problem("username_conflict", "The username is already in use."), true
	case errors.Is(err, userusecases.ErrEmailTaken):
		return contract.Problem("email_taken", "This email address is already in use."), true
	case errors.Is(err, userusecases.ErrUserPendingDeletion):
		return contract.Problem("user_pending_deletion", "The user is scheduled for deletion; restore the user instead."), true
	case errors.Is(err, userusecases.ErrUserNotPendingDeletion):
		return contract.Problem("not_pending_deletion", "The user is not scheduled for deletion."), true
	case errors.Is(err, userusecases.ErrRestoreGracePeriodExpired):
		return contract.Problem("restore_grace_expired", "The restoration grace period has expired."), true
	}
	if _, ok := errors.AsType[*userports.UniqueAttributeConflictError](err); ok {
		return problemAttributeValueConflict, true
	}
	return contract.Body{}, false
}

// problemAttributeValueConflict は、unique の属性の値がほかの User と重なった書き込みの本文である。
// どの User が値を持つかは返さない。
var problemAttributeValueConflict = contract.Problem("attribute_value_conflict", "Another user already has this value for a unique attribute.")

// invalidUser は、ユーザーへの変更が意味の検証に失敗していれば、その本文を返す。
func invalidUser(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, idmusecases.ErrReservedRole):
		return contract.Problem("invalid_role", "The role system_admin is reserved for control plane users."), true
	case errors.Is(err, idmusecases.ErrUndefinedRole):
		return contract.Problem("invalid_role", "The role is not defined in the tenant. Define the role before assigning it."), true
	case errors.Is(err, idmusecases.ErrInvalidRole):
		return contract.Problem("invalid_role", "The role is invalid."), true
	case errors.Is(err, userusecases.ErrSelfDeleteForbidden):
		return contract.Problem("self_delete_forbidden", "Administrators cannot delete themselves."), true
	case errors.Is(err, userusecases.ErrSelfDisableForbidden):
		return contract.Problem("self_disable_forbidden", "Administrators cannot disable themselves."), true
	case errors.Is(err, userusecases.ErrInvalidUsername):
		return contract.Problem("invalid_username", "The username is required."), true
	case errors.Is(err, userusecases.ErrInvalidEmail):
		return contract.Problem("invalid_email", "The email address is invalid."), true
	case errors.Is(err, userusecases.ErrInvalidAttribute):
		return contract.Problem("invalid_attribute", "The attribute does not conform to the schema."), true
	case errors.Is(err, userusecases.ErrInvalidRequiredAction):
		return contract.Problem("invalid_required_action", "The required action is invalid."), true
	}
	if policyErr, ok := errors.AsType[userports.PasswordPolicyRejection](err); ok {
		return contract.ProblemWith("password_policy", "The password does not meet the security requirements.", func(base support.Problem) any {
			return passwordPolicyProblem{Problem: base, Violations: policyErr.PasswordPolicyViolations()}
		}), true
	}
	return contract.Body{}, false
}
