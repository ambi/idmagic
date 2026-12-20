package usecases

import (
	"context"
	"slices"
	"strings"

	claimdomain "github.com/ambi/idmagic/backend/claimmapping/domain"
	clientports "github.com/ambi/idmagic/backend/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
)

// BindApplication は、カタログの作成後に保存側の関連付けを同期する。
// 既存の PostgreSQL の linker と確定順を保ち、未取得なら補償を加えない。
func (a ClientAdministration) BindApplication(ctx context.Context, tenantID, clientID, applicationID string) error {
	client, err := a.Deps.ClientRepo.FindByID(ctx, tenantID, clientID)
	if err != nil || client == nil {
		return err
	}
	if client.ApplicationID == applicationID {
		return nil
	}
	client.ApplicationID = applicationID
	return a.Deps.ClientRepo.Save(ctx, client)
}

// UpdateClaims は通常設定の確定後にクレームだけを保存する。イベントはカタログが発行する。
func (a ClientAdministration) UpdateClaims(ctx context.Context, tenantID, clientID string, in clientports.ClientClaimUpdate) error {
	if in.Rules != nil {
		if err := oauthdomain.ValidateEntitlementClaimRules(*in.Rules); err != nil {
			return err
		}
	}
	_, err := a.Deps.ClientRepo.Update(ctx, tenantID, clientID, func(client *oauthdomain.OAuth2Client) (*oauthdomain.OAuth2Client, error) {
		if client == nil {
			return nil, clientports.ErrCatalogClientNotFound
		}
		policy := claimdomain.ClaimMappingPolicy{}
		if client.ClaimPolicy != nil {
			policy = *client.ClaimPolicy
		}
		if policy.NameID.Format == "" {
			policy.NameID.Format = "user_id"
		}
		if in.SubSourceAttribute != nil {
			sub := strings.TrimSpace(*in.SubSourceAttribute)
			if sub == "" {
				sub = "user_id"
			}
			policy.NameID.SourceAttribute = sub
		} else if policy.NameID.SourceAttribute == "" {
			policy.NameID.SourceAttribute = "user_id"
		}
		if in.Rules != nil {
			policy.Rules = slices.Clone(*in.Rules)
		}
		client.ClaimPolicy = &policy
		client.UpdatedAt = in.Now
		return client, nil
	})
	return err
}

func (a ClientAdministration) DeleteForApplication(ctx context.Context, tenantID, clientID string) error {
	_, err := a.DeleteForApplicationWithState(ctx, tenantID, clientID)
	return err
}

func (a ClientAdministration) DeleteForApplicationWithState(ctx context.Context, tenantID, clientID string) (int, error) {
	client, err := a.Deps.ClientRepo.FindByID(ctx, tenantID, clientID)
	if err != nil {
		return 0, err
	}
	if client != nil && client.FirstParty {
		return 0, clientports.ErrFirstPartyClientProtected
	}
	consents := 0
	if client != nil && a.Deps.DeleteClientState != nil {
		consents, err = a.Deps.DeleteClientState(ctx, tenantID, clientID)
		if err != nil {
			return 0, err
		}
	}
	return consents, a.Deps.ClientRepo.Delete(ctx, tenantID, clientID)
}
