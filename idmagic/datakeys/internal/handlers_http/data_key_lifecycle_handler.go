package handlers_http

import (
	"errors"
	"strconv"

	datakeysdomain "github.com/ambi/idmagic/idmagic/datakeys/internal/domain"
	datakeysusecases "github.com/ambi/idmagic/idmagic/datakeys/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	"github.com/labstack/echo/v5"
)

// RotateTenantDataKeyResponse never carries key material (REQ-DATAKEYS-008).
type RotateTenantDataKeyResponse struct {
	TenantID        string `json:"tenant_id"`
	ActiveVersion   int    `json:"active_version"`
	PreviousVersion int    `json:"previous_version"`
}

func (d Deps) handleRotateTenantDataKey(c *echo.Context) error {
	r := contract.RotateTenantDataKey{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireControlPlaneChange(c)
	if err != nil {
		return d.WriteControlPlaneAccessError(c, err)
	}
	ctx := c.Request().Context()
	tenant, err := d.TenantRepo.FindByID(ctx, c.Param("target_tenant_id"))
	if err != nil {
		return err
	}
	if tenant == nil {
		return r.Status404(c, problemTenantNotFound)
	}
	next, err := datakeysusecases.RotateTenantDataKey(ctx, d.lifecycleDeps(actor.ID), tenant.ID, clock.Now())
	if body, ok := dataKeyRejected(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := dataKeyMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(RotateTenantDataKeyResponse{
		TenantID: tenant.ID, ActiveVersion: next.Version, PreviousVersion: next.Version - 1,
	}))
}

func (d Deps) handleDisableTenantDataKey(c *echo.Context) error {
	r := contract.DisableTenantDataKey{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireControlPlaneChange(c)
	if err != nil {
		return d.WriteControlPlaneAccessError(c, err)
	}
	version, err := strconv.Atoi(c.Param("version"))
	if err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The version must be an integer."))
	}
	ctx := c.Request().Context()
	tenant, err := d.TenantRepo.FindByID(ctx, c.Param("target_tenant_id"))
	if err != nil {
		return err
	}
	if tenant == nil {
		return r.Status404(c, problemTenantNotFound)
	}
	err = datakeysusecases.DisableTenantDataKey(ctx, d.lifecycleDeps(actor.ID), tenant.ID, version, clock.Now())
	if body, ok := dataKeyRejected(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := dataKeyMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func (d Deps) lifecycleDeps(actorUserID string) datakeysusecases.Deps {
	return datakeysusecases.Deps{
		Repository: d.Repository, Crypto: d.Crypto, Cache: d.Cache, Migrators: d.Migrators,
		Emit: d.Emit, Jobs: d.Jobs, ActorUserID: actorUserID,
	}
}

var problemTenantNotFound = contract.Problem("tenant_not_found", "The tenant does not exist.")

// 鍵の状態による拒否だけを分類する。プロバイダーの失敗などの DataKeyUnavailableError は
// 分類せず、共通のエラーハンドラーが汎用の 500 にする。

// dataKeyRejected は、有効な鍵がないか、退役中でないバージョンを無効にしようとしていれば、その本文を返す。
func dataKeyRejected(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, datakeysdomain.ErrNoActiveDataKey):
		return contract.Problem("invalid_request", "The tenant has no data encryption key."), true
	case errors.Is(err, datakeysdomain.ErrDataKeyIsActive), errors.Is(err, datakeysdomain.ErrDataKeyNotDisableable):
		return contract.Problem("invalid_request", "Only a retiring version can be disabled."), true
	}
	return contract.Body{}, false
}

// dataKeyMissing は、指定した鍵のバージョンがなければ、その本文を返す。
func dataKeyMissing(err error) (contract.Body, bool) {
	if errors.Is(err, datakeysdomain.ErrDataKeyNotFound) {
		return contract.Problem("data_key_version_not_found", "The data encryption key version does not exist."), true
	}
	return contract.Body{}, false
}
