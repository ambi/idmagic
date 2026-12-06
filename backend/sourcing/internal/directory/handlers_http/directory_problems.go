package handlers_http

import (
	"errors"

	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	directorydomain "github.com/ambi/idmagic/backend/sourcing/internal/directory/domain"
	directoryinternalports "github.com/ambi/idmagic/backend/sourcing/internal/directory/ports"
	directoryusecases "github.com/ambi/idmagic/backend/sourcing/internal/directory/usecases"
	"github.com/labstack/echo/v5"
)

// ディレクトリの Connector の操作が返す Problem Details。どの状態コードで返すかは、そのエラーを
// 返す use case を呼ぶ操作が、宣言した型のメソッドで選ぶ。判定の関数は本文だけを返し、応答を書かない。

// notFoundResponse は、パスで指定した対象の不在を宣言した操作の型が満たす。
type notFoundResponse interface {
	Status404(c *echo.Context, body contract.Body) error
}

// invalidRequest は、要求の形の誤りを detail で説明する invalid_request の本文を返す。
func invalidRequest(detail string) contract.Body {
	return contract.Problem("invalid_request", detail)
}

// refuseConnector は、Connector の資格情報を受け付けない 401 を書く。
func refuseConnector(c *echo.Context, r contract.Unauthorized) error {
	c.Response().Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
	return r.Status401(c, contract.Problem("invalid_token", "the directory connector credential is not valid"))
}

var (
	problemConnectorNotFound     = contract.Problem("directory_connector_not_found", "directory connector not found")
	problemDelegationUnavailable = contract.Problem("delegation_unavailable", "directory delegation is unavailable")
)

// connectorMissing は、対象の Connector がなければ、その本文を返す。
func connectorMissing(err error) (contract.Body, bool) {
	if errors.Is(err, directoryusecases.ErrNotFound) {
		return problemConnectorNotFound, true
	}
	return contract.Body{}, false
}

// connectorDisabled は、無効にした Connector への変更であれば、その本文を返す。
func connectorDisabled(err error) (contract.Body, bool) {
	if errors.Is(err, directorydomain.ErrConnectorDisabled) {
		return contract.Problem("directory_connector_disabled", err.Error()), true
	}
	return contract.Body{}, false
}

// delegationUnavailable は、委任した認証を今は進められなければ、その本文を返す。
func delegationUnavailable(err error) (contract.Body, bool) {
	if errors.Is(err, directoryinternalports.ErrDelegationUnavailable) ||
		errors.Is(err, directoryinternalports.ErrRunBusy) ||
		errors.Is(err, directoryinternalports.ErrStaleConnector) {
		return problemDelegationUnavailable, true
	}
	return connectorDisabled(err)
}

// runMissing は、対象の取り込みの実行がなければ、その本文を返す。
func runMissing(err error) (contract.Body, bool) {
	if errors.Is(err, directoryusecases.ErrRunNotFound) {
		return contract.Problem("ingestion_run_not_found", "ingestion run not found"), true
	}
	return contract.Body{}, false
}

// runConflict は、取り込みの実行の現在の状態と衝突する要求であれば、その本文を返す。
func runConflict(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, directoryinternalports.ErrRunBusy):
		return contract.Problem("ingestion_run_busy", err.Error()), true
	case errors.Is(err, directoryusecases.ErrRunClosed):
		return contract.Problem("ingestion_run_closed", "the ingestion run no longer accepts this request"), true
	case errors.Is(err, directoryusecases.ErrRunIncomplete):
		return contract.Problem("ingestion_run_incomplete", err.Error()), true
	case errors.Is(err, directoryusecases.ErrBatchConflict):
		return contract.Problem("batch_conflict", err.Error()), true
	}
	return contract.Body{}, false
}

// invalidBatch は、利用者の一括の内容が不正であれば、その本文を返す。
func invalidBatch(err error) (contract.Body, bool) {
	if errors.Is(err, directorydomain.ErrInvalidBatch) {
		return invalidRequest(err.Error()), true
	}
	return contract.Body{}, false
}
