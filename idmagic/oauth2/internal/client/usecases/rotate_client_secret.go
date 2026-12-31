package usecases

import (
	"context"
	"errors"
	"time"

	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

var ErrClientSecretNotRotatable = &clientports.ClientSecretRefusal{Reason: "The client does not authenticate with a client secret."}

type (
	RotateClientSecretInput  = clientports.RotateClientSecretInput
	RotateClientSecretResult = clientports.RotateClientSecretResult
)

func RotateClientSecret(ctx context.Context, deps AdminOAuth2ClientDeps, in RotateClientSecretInput) (*RotateClientSecretResult, error) {
	if in.GraceDays < 0 || in.GraceDays > 30 {
		return nil, &clientports.ClientSecretRefusal{Reason: "grace_days must be between 0 and 30."}
	}
	now := adminNow(in.Now)
	tenantID := tenantports.TenantID(ctx)
	client, err := deps.ClientRepo.FindByID(ctx, tenantID, in.ClientID)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, ErrClientNotFound
	}
	if client.TokenEndpointAuthMethod != oauthdomain.AuthMethodClientSecretBasic && client.TokenEndpointAuthMethod != oauthdomain.AuthMethodClientSecretPost {
		return nil, ErrClientSecretNotRotatable
	}
	legacyID, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	var graceUntil *time.Time
	if in.GraceDays > 0 {
		value := now.AddDate(0, 0, in.GraceDays)
		graceUntil = &value
	}
	secret, err := generateOpaqueToken()
	if err != nil {
		return nil, err
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	credential := oauthdomain.ClientSecretCredential{ID: id, ClientID: client.ClientID, SecretHash: oauthdomain.HashClientSecret(secret), CreatedAt: now}
	if err := deps.ClientRepo.RotateClientSecretCredential(ctx, unmigratedSecret(client, legacyID), credential, MaxActiveClientSecrets, now, graceUntil); err != nil {
		if errors.Is(err, oauthports.ErrClientSecretCredentialLimitExceeded) {
			return nil, ErrClientSecretLimitExceeded
		}
		return nil, err
	}
	credentials, err := deps.ClientRepo.ListClientSecretCredentials(ctx, client.ClientID)
	if err != nil {
		return nil, err
	}
	emit(deps.Emit, &oauthdomain.ClientSecretRotated{At: now, TenantID: tenantID, ActorUserID: in.ActorUserID, ClientID: client.ClientID, GraceUntil: graceUntil, RevokedImmediately: graceUntil == nil})
	return &RotateClientSecretResult{ClientSecret: secret, GraceUntil: graceUntil, Credentials: credentials}, nil
}
