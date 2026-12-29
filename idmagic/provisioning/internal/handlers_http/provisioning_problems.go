package handlers_http

import (
	"errors"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
)

// プロビジョニングの操作が返す Problem Details。どの状態コードで返すかは、そのエラーを返す
// use case を呼ぶ操作が、宣言した型のメソッドで選ぶ。判定の関数は本文だけを返し、応答を書かない。
var problemInvalidJSONBody = contract.Problem("invalid_request", "The JSON request body is invalid.")

// applicationMissing は、接続を登録する Application がなければ application_not_found の本文を返す。
func applicationMissing(err error) (contract.Body, bool) {
	if errors.Is(err, provisioningports.ErrApplicationNotFound) {
		return contract.Problem("application_not_found", "The application does not exist."), true
	}
	return contract.Body{}, false
}

// provisioningMissing は、対象の接続かタスクがなければ provisioning_not_found の本文を返す。
func provisioningMissing(err error) (contract.Body, bool) {
	if errors.Is(err, provisioningusecases.ErrConnectionNotFound) || errors.Is(err, provisioningusecases.ErrTaskNotFound) {
		return contract.Problem("provisioning_not_found", err.Error()), true
	}
	return contract.Body{}, false
}

// provisioningConflict は、接続かタスクの現在の状態と衝突する要求であれば provisioning_conflict の本文を返す。
func provisioningConflict(err error) (contract.Body, bool) {
	if errors.Is(err, provisioningports.ErrConnectionAlreadyExists) ||
		errors.Is(err, provisioningusecases.ErrTaskNotRetryable) ||
		errors.Is(err, provisioningusecases.ErrSubjectNotInScope) ||
		errors.Is(err, provisioningusecases.ErrConnectionQuarantined) {
		return contract.Problem("provisioning_conflict", err.Error()), true
	}
	return contract.Body{}, false
}

// invalidProvisioningRequest は、入力の検証に失敗した要求であれば invalid_request の本文を返す。
func invalidProvisioningRequest(err error) (contract.Body, bool) {
	if invalid, ok := errors.AsType[*provisioningusecases.InvalidInputError](err); ok {
		return contract.Problem("invalid_request", invalid.Error()), true
	}
	if errors.Is(err, provisioningdomain.ErrConnectionNotQuarantined) {
		return contract.Problem("invalid_request", provisioningdomain.ErrConnectionNotQuarantined.Error()), true
	}
	return contract.Body{}, false
}
