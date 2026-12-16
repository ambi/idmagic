package handlers_http

import (
	"errors"

	groupusecases "github.com/ambi/idmagic/backend/idmanagement/internal/group/usecases"
	idmusecases "github.com/ambi/idmagic/backend/idmanagement/internal/usecases"
	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
)

// グループの操作が返す Problem Details。どの状態コードで返すかは、そのエラーを返す use case を
// 呼ぶ操作が、宣言した型のメソッドで選ぶ。判定の関数は本文だけを返し、応答を書かない。
var problemInvalidJSONBody = contract.Problem("invalid_request", "The JSON request body is invalid.")

// problemMemberTypeMismatch は、Group の成員の種類と合わない所属、設定、操作を表す (REQ-IDMANAGEMENT-117)。
var problemMemberTypeMismatch = contract.Problem("group_member_type_mismatch", "The request does not match the kind of members the group holds.")

// groupMissing は、対象のグループかユーザーがなければ、その不在を表す本文を返す。
func groupMissing(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, groupusecases.ErrGroupNotFound):
		return contract.Problem("group_not_found", "The group does not exist."), true
	case errors.Is(err, idmusecases.ErrUserNotFound):
		return contract.Problem("user_not_found", "The user does not exist."), true
	case errors.Is(err, groupusecases.ErrAgentNotFound):
		return contract.Problem("agent_not_found", "The agent does not exist."), true
	}
	return contract.Body{}, false
}

// groupConflict は、グループの現在の状態と衝突する変更であれば、その本文を返す。
func groupConflict(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, groupusecases.ErrGroupNameConflict):
		return contract.Problem("group_name_conflict", "The group name is already in use."), true
	case errors.Is(err, groupusecases.ErrDynamicMembershipManaged):
		return contract.Problem("dynamic_membership_managed_by_rule", "Dynamic group membership is managed by its rule."), true
	}
	return contract.Body{}, false
}

// invalidGroup は、グループの入力が意味の検証に失敗していれば、その本文を返す。
func invalidGroup(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, groupusecases.ErrGroupNameEmpty):
		return contract.Problem("group_name_required", "The group name is required."), true
	case errors.Is(err, idmusecases.ErrReservedRole):
		return contract.Problem("invalid_role", "The role system_admin is reserved for control plane users."), true
	case errors.Is(err, idmusecases.ErrUndefinedRole):
		return contract.Problem("invalid_role", "The role is not defined in the tenant. Define the role before assigning it."), true
	case errors.Is(err, idmusecases.ErrInvalidRole):
		return contract.Problem("invalid_role", "The role is invalid."), true
	case errors.Is(err, groupusecases.ErrInvalidDynamicGroupRule):
		return contract.Problem("invalid_dynamic_group_rule", err.Error()), true
	case errors.Is(err, groupusecases.ErrInvalidEmail):
		return contract.Problem("invalid_email", "The email address is not valid."), true
	case errors.Is(err, groupusecases.ErrInvalidAttribute):
		return contract.Problem("invalid_attribute", "The attribute does not conform to the schema."), true
	case errors.Is(err, groupusecases.ErrGroupMemberTypeMismatch):
		return problemMemberTypeMismatch, true
	}
	return contract.Body{}, false
}
