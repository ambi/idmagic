package domain

// 接続先への操作の評価で使う理由と、承認の明細の照合 (REQ-OAUTH2-062、REQ-OAUTH2-065)。

import (
	"slices"

	"github.com/ambi/idmagic/backend/shared/spec"
)

// 評価の不許可の理由。識別子を含めず、リソースサーバーへそのまま返す。
const (
	ReasonTokenRejected             = "token_rejected"
	ReasonOperationNotRegistered    = "operation_not_registered"
	ReasonPrincipalUnresolved       = "principal_unresolved"
	ReasonSenderProofInvalid        = "sender_proof_invalid"
	ReasonApprovalRequired          = "approval_required"
	ReasonApprovedOperationMismatch = "approved_operation_mismatch"
	ReasonApprovalExpired           = "approval_expired"
	ReasonApprovalAlreadyUsed       = "approval_already_used"
	// 評価が起票した承認の状態 (REQ-OAUTH2-093)。
	ReasonApprovalPending              = "approval_pending"
	ReasonApprovalDenied               = "approval_denied"
	ReasonApprovalRequestLimitExceeded = "approval_request_limit_exceeded"
	ReasonConditionDenied              = "condition_denied"
	ReasonConditionIndeterminate       = "condition_indeterminate"
	ReasonLimitExceeded                = "limit_exceeded"
	ReasonTokenExchangeNotPermitted    = "token_exchange_not_permitted"
)

// ApprovedOperationDetailType は、Gateway の規則が承認を求めた操作の承認の明細の組み込みの種類である (REQ-OAUTH2-065)。
const ApprovedOperationDetailType = spec.ApprovedOperationDetailType

// HoldsApprovedOperationDetail は、操作と一致する承認の明細をトークンが持つかを判定する。
// RFC 9396 は locations と actions の省略の意味を種類に委ねるので、省略を全許可と
// 読まず、明示して一致するものだけを受ける。
func HoldsApprovedOperationDetail(details []spec.AuthorizationDetail, resource, relation, resourceID string) bool {
	return slices.ContainsFunc(details, func(d spec.AuthorizationDetail) bool {
		return d.Type == ApprovedOperationDetailType &&
			slices.Contains(d.Locations, resource) &&
			slices.Contains(d.Actions, relation) &&
			d.Identifier == resourceID
	})
}
