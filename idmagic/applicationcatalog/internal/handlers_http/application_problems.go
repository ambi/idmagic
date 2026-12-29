package handlers_http

import (
	"errors"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appusecases "github.com/ambi/idmagic/idmagic/application/usecases"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	policyusecases "github.com/ambi/idmagic/idmagic/signinpolicy/usecases"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
)

// 管理 API の Application の操作が返す Problem Details。どの状態コードで返すかは、
// そのエラーを返す use case を呼ぶ操作が、宣言した型のメソッドで選ぶ。
// 判定の関数は本文だけを返し、応答を書かない。
var (
	problemApplicationNotFound       = contract.Problem("application_not_found", "The application does not exist.")
	problemEntraRelyingParty         = contract.Problem("entra_relying_party", "Manage this application's trust and removal from Microsoft Entra ID integration.")
	problemFirstPartyClientProtected = contract.Problem("first_party_client_protected", "IdMagic's built-in applications cannot be deleted.")
	problemClientSecretLimitExceeded = contract.Problem("client_secret_limit_exceeded", "The client already has two active secrets.")
)

// applicationMissing は、対象の Application がないことを表すエラーかを判定する。
func applicationMissing(err error) bool {
	return errors.Is(err, appusecases.ErrApplicationNotFound) || errors.Is(err, policyusecases.ErrApplicationNotFound)
}

// entraManaged は、Microsoft Entra ID との連携が管理する Application への変更かを判定する。
// 連携したドメインの有無は、削除の確定の中で WsFederation が判定する（REQ-APPLICATION-019）。
func entraManaged(err error) bool {
	return errors.Is(err, errEntraApplicationProtected) || errors.Is(err, wsfeddomain.ErrEntraFederationDomainsRemain)
}

// invalidApplicationRequest は、Application の入力検証の失敗であれば invalid_request の本文を返す。
// 割り当て量の超過（QuotaExceededError）は入力検証の失敗ではなく、共通のエラーハンドラーが 422 にする。
func invalidApplicationRequest(err error) (contract.Body, bool) {
	for _, invalid := range []error{
		appdomain.ErrNameRequired, appdomain.ErrInvalidKind, appdomain.ErrInvalidStatus,
		appdomain.ErrWeblinkLaunchURL, appdomain.ErrWeblinkHasProtocol, appdomain.ErrProtocolRequired,
		appdomain.ErrServiceRequiresOIDC, appdomain.ErrInvalidProtocolType, appdomain.ErrOIDCClientID,
		appdomain.ErrWsFedWtrealm, appdomain.ErrSAMLEntityID,
		appusecases.ErrInvalidSubjectType, appusecases.ErrSubjectRequired,
		appusecases.ErrSubjectNotFound, appusecases.ErrInvalidVisibility,
	} {
		if errors.Is(err, invalid) {
			return contract.Problem("invalid_request", invalid.Error()), true
		}
	}
	return invalidClientMetadata(err)
}

// invalidClientMetadata は、OAuth2 が入力検証の失敗と分類したクライアントのメタデータであれば
// invalid_request の本文を返す。OAuth2 の所有する型を import せず、分類だけを読む。
func invalidClientMetadata(err error) (contract.Body, bool) {
	if metadata, ok := errors.AsType[interface {
		error
		IsInvalidClientMetadata() bool
	}](err); ok && metadata.IsInvalidClientMetadata() {
		return contract.Problem("invalid_request", metadata.Error()), true
	}
	return contract.Body{}, false
}

// invalidClientSecretRequest は、シークレットの操作が要求の内容で拒否されていれば invalid_request の本文を返す。
func invalidClientSecretRequest(err error) (contract.Body, bool) {
	if refusal, ok := errors.AsType[*clientports.ClientSecretRefusal](err); ok {
		return contract.Problem("invalid_request", refusal.Reason), true
	}
	return contract.Body{}, false
}

// invalidApplicationIcon は、アイコンの画像が受け付けられないエラーであれば invalid_icon の本文を返す。
func invalidApplicationIcon(err error) (contract.Body, bool) {
	if errors.Is(err, appusecases.ErrApplicationIconRequired) ||
		errors.Is(err, appusecases.ErrApplicationIconTooLarge) ||
		errors.Is(err, appusecases.ErrApplicationIconFormat) {
		return contract.Problem("invalid_icon", err.Error()), true
	}
	return contract.Body{}, false
}

// invalidSignInPolicy は、サインインポリシーの規則が不正であれば invalid_sign_in_policy の本文を返す。
func invalidSignInPolicy(err error) (contract.Body, bool) {
	if errors.Is(err, policyusecases.ErrInvalidSignInPolicy) {
		return contract.Problem("invalid_sign_in_policy", err.Error()), true
	}
	return contract.Body{}, false
}

// clientSecretLimitExceeded は、有効なクライアントシークレットが上限に達したエラーかを判定する。
func clientSecretLimitExceeded(err error) bool {
	return errors.Is(err, clientports.ErrClientSecretLimitExceeded)
}
