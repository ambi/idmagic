// Package testing_oauth2 は、テストの準備として OAuth2 の記録を置く。すでにあれば全体を置き換える。
// 製品の保存は、既存の行を拒む Create と、最新の行を変える更新に分かれている。
package testing_oauth2

import (
	"context"
	"errors"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"

	consentports "github.com/ambi/idmagic/idmagic/oauth2/consent/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
)

// errChanged は、置き換える記録が読んだ後に変わったことを表す。
var errChanged = errors.New("the replaced record changed")

// PutClient は、テストの準備としてクライアントを置く。すでにあれば全体を置き換える。
func PutClient(ctx context.Context, clients oauthports.OAuth2ClientRepository, client *oauthdomain.OAuth2Client) error {
	_, err := clients.Update(ctx, client.TenantID, client.ClientID, func(*oauthdomain.OAuth2Client) (*oauthdomain.OAuth2Client, error) {
		return client, nil
	})
	return err
}

// PutMcpResourceServer は、テストの準備として MCP サーバーの登録を置く。すでにあれば全体を置き換える。
func PutMcpResourceServer(ctx context.Context, servers oauthports.McpResourceServerRepository, server *oauthdomain.McpResourceServer) error {
	stored, err := servers.FindByID(ctx, server.TenantID, server.ID)
	if err != nil {
		return err
	}
	if stored == nil {
		return servers.Create(ctx, server)
	}
	saved, err := servers.SaveIfUnchanged(ctx, server, stored.UpdatedAt)
	if err == nil && !saved {
		return errChanged
	}
	return err
}

// PutConsent は、テストの準備としてクライアントへの同意を置く。撤回していない同意があれば置き換える。
func PutConsent(ctx context.Context, consents consentports.ConsentRepository, tenantID string, consent *oauthdomain.Consent) error {
	err := consents.Grant(ctx, tenantID, consent)
	if errors.Is(err, consentports.ErrConsentHeld) {
		return consents.Renew(ctx, tenantID, consent)
	}
	return err
}

// PutAgentDelegation は、テストの準備として Agent への代行の付与を置く。撤回していない付与があれば置き換える。
func PutAgentDelegation(ctx context.Context, consents consentports.ConsentRepository, tenantID string, grant *oauthdomain.Consent) error {
	err := consents.GrantAgentDelegation(ctx, tenantID, grant)
	if errors.Is(err, consentports.ErrConsentHeld) {
		return consents.RenewAgentDelegation(ctx, tenantID, grant)
	}
	return err
}

// ReplaceCode は、発行済みの認可コードを code に置き換える。製品には、発行済みのコードを書き換える操作がない。
func ReplaceCode(ctx context.Context, db sharedpg.DB, codes interface {
	Create(ctx context.Context, code *oauthdomain.AuthorizationCodeRecord) error
}, code *oauthdomain.AuthorizationCodeRecord,
) error {
	//sql:raw 製品にない置き換えを、テストの準備のためだけに行う。
	if _, err := db.Exec(ctx, "DELETE FROM oauth2_authorization_codes WHERE code = $1", code.Code); err != nil {
		return err
	}
	return codes.Create(ctx, code)
}

// ReplaceRequest は、進行中の認可の要求を request に置き換える。製品には、要求の全体を書き換える操作がない。
func ReplaceRequest(ctx context.Context, db sharedpg.DB, requests interface {
	Create(ctx context.Context, request *oauthdomain.AuthorizationRequest) error
}, request *oauthdomain.AuthorizationRequest,
) error {
	//sql:raw 製品にない置き換えを、テストの準備のためだけに行う。
	if _, err := db.Exec(ctx, "DELETE FROM oauth2_authorization_requests WHERE id = $1", request.ID); err != nil {
		return err
	}
	return requests.Create(ctx, request)
}
