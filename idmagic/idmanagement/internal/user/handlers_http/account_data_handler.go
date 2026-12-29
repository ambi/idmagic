// /api/account/v1/data-export — エンドユーザー自身の個人データを JSON で取得する
// (self-service, GDPR 第15条 right of access)。本ステージは同期生成で、
// 現状 API から得られる profile と接続済みアプリ (consents) をまとめる。
package handlers_http

import (
	"time"

	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"

	"github.com/labstack/echo/v5"
)

type accountDataExport struct {
	ExportedAt time.Time                `json:"exported_at"`
	Profile    AccountProfileResponse   `json:"profile"`
	Consents   []accountConsentResponse `json:"consents"`
}

type accountConsentResponse struct {
	ClientID  string    `json:"client_id"`
	Scopes    []string  `json:"scopes"`
	State     string    `json:"state"`
	GrantedAt time.Time `json:"granted_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

func toAccountConsentResponses(consents []userports.AccountConsent) []accountConsentResponse {
	if consents == nil {
		return nil
	}
	out := make([]accountConsentResponse, len(consents))
	for i, c := range consents {
		out[i] = accountConsentResponse{
			ClientID: c.ClientID, Scopes: c.Scopes, State: c.State, GrantedAt: c.GrantedAt, ExpiresAt: c.ExpiresAt,
		}
	}
	return out
}

func HandleExportAccountData(d Deps, c *echo.Context) error {
	r := contract.ExportAccountData{}
	me, err := readSelf(d, c, r)
	if me == nil {
		return err
	}
	consents, err := d.Consents(c.Request().Context(), me.sub)
	if err != nil {
		return err
	}
	body := accountDataExport{
		ExportedAt: clock.Now(),
		Profile:    toAccountProfileResponse(me.user, me.defs),
		Consents:   toAccountConsentResponses(consents),
	}
	return r.Status200(c, contract.JSON(body))
}
