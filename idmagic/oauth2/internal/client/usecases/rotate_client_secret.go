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
	credentials, err := deps.ClientRepo.ListClientSecretCredentials(ctx, client.ClientID)
	if err != nil {
		return nil, err
	}
	activeCredentials := 0
	for i := range credentials {
		if credentials[i].IsActiveAt(now) {
			activeCredentials++
		}
	}
	if activeCredentials >= MaxActiveClientSecrets {
		return nil, ErrClientSecretLimitExceeded
	}
	// rollout 中に credential table が未 backfill の client は旧 hash を一度だけ移す。
	legacyBackfill := false
	if len(credentials) == 0 && client.ClientSecretHash != nil {
		id, err := spec.NewUUIDv4()
		if err != nil {
			return nil, err
		}
		legacy := oauthdomain.ClientSecretCredential{ID: id, ClientID: client.ClientID, SecretHash: *client.ClientSecretHash, CreatedAt: client.CreatedAt}
		credentials = append(credentials, legacy)
		legacyBackfill = true
	}
	var graceUntil *time.Time
	if in.GraceDays > 0 {
		value := now.AddDate(0, 0, in.GraceDays)
		graceUntil = &value
	}
	for i := range credentials {
		if !credentials[i].IsActiveAt(now) {
			continue
		}
		if graceUntil == nil {
			credentials[i].RevokedAt = &now
		} else {
			credentials[i].ExpiresAt = graceUntil
		}
		if legacyBackfill && i == 0 {
			continue
		}
		// 一覧を読んだ後に失効したシークレットは書き換えない。
		if graceUntil == nil {
			_, err = deps.ClientRepo.RevokeClientSecretCredential(ctx, client.ClientID, credentials[i].ID, now)
		} else {
			_, err = deps.ClientRepo.ExpireClientSecretCredential(ctx, client.ClientID, credentials[i].ID, *graceUntil)
		}
		if err != nil {
			return nil, err
		}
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
	var legacy *oauthdomain.ClientSecretCredential
	if legacyBackfill {
		legacy = &credentials[0]
	}
	if err := deps.ClientRepo.IssueClientSecretCredential(ctx, legacy, credential, MaxActiveClientSecrets, now); err != nil {
		if errors.Is(err, oauthports.ErrClientSecretCredentialLimitExceeded) {
			return nil, ErrClientSecretLimitExceeded
		}
		return nil, err
	}
	credentials, err = deps.ClientRepo.ListClientSecretCredentials(ctx, client.ClientID)
	if err != nil {
		return nil, err
	}
	emit(deps.Emit, &oauthdomain.ClientSecretRotated{At: now, TenantID: tenantID, ActorUserID: in.ActorUserID, ClientID: client.ClientID, GraceUntil: graceUntil, RevokedImmediately: graceUntil == nil})
	return &RotateClientSecretResult{ClientSecret: secret, GraceUntil: graceUntil, Credentials: credentials}, nil
}
