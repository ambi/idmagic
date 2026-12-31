package usecases

import (
	"context"
	"errors"

	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const MaxActiveClientSecrets = 2

var (
	ErrClientSecretNotManageable       = &clientports.ClientSecretRefusal{Reason: "The client does not authenticate with a client secret."}
	ErrClientSecretLimitExceeded       = clientports.ErrClientSecretLimitExceeded
	ErrClientSecretCredentialNotFound  = &clientports.ClientSecretRefusal{Reason: "The client secret credential does not exist."}
	ErrClientSecretCredentialNotActive = &clientports.ClientSecretRefusal{Reason: "The client secret credential is not active."}
)

type (
	IssueClientSecretInput  = clientports.IssueClientSecretInput
	IssueClientSecretResult = clientports.IssueClientSecretResult
)

// unmigratedSecret は、クライアントの行だけが持つ以前のシークレットを、id の資格情報の形で返す。なければ nil を返す。
// 保存先は、資格情報がまだ一件もないクライアントにだけ、これを移す。
func unmigratedSecret(client *oauthdomain.OAuth2Client, id string) *oauthdomain.ClientSecretCredential {
	if client.ClientSecretHash == nil {
		return nil
	}
	return &oauthdomain.ClientSecretCredential{
		ID: id, ClientID: client.ClientID, SecretHash: *client.ClientSecretHash, CreatedAt: client.CreatedAt,
	}
}

func IssueClientSecret(ctx context.Context, deps AdminOAuth2ClientDeps, in IssueClientSecretInput) (*IssueClientSecretResult, error) {
	if in.ExpiresInDays < 1 || in.ExpiresInDays > 730 {
		return nil, &clientports.ClientSecretRefusal{Reason: "expires_in_days must be between 1 and 730."}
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
	if !clientSecretManageable(client) {
		return nil, ErrClientSecretNotManageable
	}
	legacyID, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	secret, err := generateOpaqueToken()
	if err != nil {
		return nil, err
	}
	credentialID, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	expiresAt := now.AddDate(0, 0, in.ExpiresInDays)
	credential := oauthdomain.ClientSecretCredential{
		ID: credentialID, ClientID: client.ClientID,
		SecretHash: oauthdomain.HashClientSecret(secret), CreatedAt: now, ExpiresAt: &expiresAt,
	}
	if err := deps.ClientRepo.IssueClientSecretCredential(ctx, unmigratedSecret(client, legacyID), credential, MaxActiveClientSecrets, now); err != nil {
		if errors.Is(err, oauthports.ErrClientSecretCredentialLimitExceeded) {
			return nil, ErrClientSecretLimitExceeded
		}
		return nil, err
	}
	credentials, err := deps.ClientRepo.ListClientSecretCredentials(ctx, client.ClientID)
	if err != nil {
		return nil, err
	}
	emit(deps.Emit, &oauthdomain.ClientSecretIssued{
		At: now, TenantID: tenantID, ActorUserID: in.ActorUserID,
		ClientID: client.ClientID, CredentialID: credential.ID, ExpiresAt: expiresAt,
	})
	return &IssueClientSecretResult{ClientSecret: secret, Credential: credential, Credentials: credentials}, nil
}

type (
	RevokeClientSecretInput  = clientports.RevokeClientSecretInput
	RevokeClientSecretResult = clientports.RevokeClientSecretResult
)

func RevokeClientSecret(ctx context.Context, deps AdminOAuth2ClientDeps, in RevokeClientSecretInput) (*RevokeClientSecretResult, error) {
	now := adminNow(in.Now)
	tenantID := tenantports.TenantID(ctx)
	client, err := deps.ClientRepo.FindByID(ctx, tenantID, in.ClientID)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, ErrClientNotFound
	}
	if !clientSecretManageable(client) {
		return nil, ErrClientSecretNotManageable
	}
	credentials, err := deps.ClientRepo.ListClientSecretCredentials(ctx, client.ClientID)
	if err != nil {
		return nil, err
	}
	for i := range credentials {
		if credentials[i].ID != in.CredentialID {
			continue
		}
		if credentials[i].RevokedAt != nil {
			return &RevokeClientSecretResult{Credentials: credentials}, nil
		}
		if !credentials[i].IsActiveAt(now) {
			return nil, ErrClientSecretCredentialNotActive
		}
		revoked, err := deps.ClientRepo.RevokeClientSecretCredential(ctx, client.ClientID, in.CredentialID, now)
		if err != nil {
			return nil, err
		}
		if !revoked {
			// 別の操作が先に失効させたので、その時刻を保って返し、イベントは重ねない。
			credentials, err := deps.ClientRepo.ListClientSecretCredentials(ctx, client.ClientID)
			return &RevokeClientSecretResult{Credentials: credentials}, err
		}
		credentials[i].RevokedAt = &now
		emit(deps.Emit, &oauthdomain.ClientSecretRevoked{
			At: now, TenantID: tenantID, ActorUserID: in.ActorUserID,
			ClientID: client.ClientID, CredentialID: credentials[i].ID,
		})
		return &RevokeClientSecretResult{Credentials: credentials}, nil
	}
	return nil, ErrClientSecretCredentialNotFound
}

func clientSecretManageable(client *oauthdomain.OAuth2Client) bool {
	return client.TokenEndpointAuthMethod == oauthdomain.AuthMethodClientSecretBasic ||
		client.TokenEndpointAuthMethod == oauthdomain.AuthMethodClientSecretPost
}
