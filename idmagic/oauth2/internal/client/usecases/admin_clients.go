package usecases

// 管理者向け Client メタデータ操作 (Create / Update / Delete)。
// SCL OAuth2 モジュールの admin インターフェース群:
// CreateAdminOAuth2Client / UpdateAdminOAuth2Client / DeleteAdminOAuth2Client。

import (
	"context"
	"errors"
	"slices"
	"time"

	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"

	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

var (
	ErrClientNotFound             = errors.New("client not found")
	ErrProtocolOwnedByApplication = clientports.ErrProtocolOwnedByApplication
)

type AdminOAuth2ClientDeps struct {
	McpResourceServers oauthports.McpResourceServerRepository
	ClientRepo         oauthports.OAuth2ClientRepository
	Emit               func(spec.DomainEvent)
	// QuotaRepo enforces the tenant's Hard Quota on oauth2_clients
	// , bridged into RegisterClient which owns the actual check.
	QuotaRepo         tenantports.QuotaRepository
	DeleteClientState func(context.Context, string, string) (int, error)
	// ClientDeletion は管理 API の単独のクライアントの削除である。nil なら削除は失敗する。
	ClientDeletion clientports.ClientDeletion
}

type CreateAdminOAuth2ClientInput = clientports.CreateAdminOAuth2ClientInput

func CreateAdminOAuth2Client(
	ctx context.Context,
	deps AdminOAuth2ClientDeps,
	in CreateAdminOAuth2ClientInput,
) (*RegisterClientResult, error) {
	// Emit is intentionally not bridged into RegisterClientDeps here: RegisterClient's
	// internal emit fires the dynamic-registration-specific ClientRegistered event,
	// which CreateAdminOAuth2Client must not duplicate (it emits its own
	// AdminOAuth2ClientCreated below). The quota check itself still runs (QuotaRepo is
	// bridged); on rejection we independently emit QuotaExceeded through our own Emit.
	registrationDeps := RegisterClientDeps{
		ClientRepo: deps.ClientRepo, QuotaRepo: deps.QuotaRepo,
	}
	var result *RegisterClientResult
	var err error
	if in.ClientIDMetadataDocument != nil {
		now := adminNow(in.Now)
		client := &oauthdomain.OAuth2Client{
			TenantID: tenantports.TenantID(ctx), ClientID: *in.ClientIDMetadataDocument, MetadataDocument: true,
			Scope: in.Registration.Scope, ClientType: spec.ClientPublic, TokenEndpointAuthMethod: oauthdomain.AuthMethodNone,
			FapiProfile: oauthdomain.FapiNone, IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, CreatedAt: now, UpdatedAt: now,
		}
		if err := client.Validate(); err != nil {
			return nil, NewOAuthError("invalid_client_metadata", err.Error())
		}
		existing, findErr := deps.ClientRepo.FindByID(ctx, client.TenantID, client.ClientID)
		if findErr != nil {
			return nil, findErr
		}
		if existing != nil {
			return nil, clientports.ErrClientAlreadyRegistered
		}
		err = storeNewClient(ctx, registrationDeps, client, deps.ClientRepo.InsertClientMetadataDocument)
		result = &RegisterClientResult{Client: client}
	} else {
		result, err = RegisterClient(ctx, registrationDeps, in.Registration, in.Now)
	}
	if err != nil {
		if qErr, ok := errors.AsType[*tenancydomain.QuotaExceededError](err); ok {
			emit(deps.Emit, &tenancydomain.QuotaExceeded{At: adminNow(in.Now), TenantID: qErr.TenantID, Resource: qErr.Resource, HardLimit: true})
		}
		return nil, err
	}
	emit(deps.Emit, &oauthdomain.AdminOAuth2ClientCreated{
		At: adminNow(in.Now), TenantID: result.Client.TenantID, ActorUserID: in.ActorUserID, ClientID: result.Client.ClientID,
	})
	return result, nil
}

type UpdateAdminOAuth2ClientInput = clientports.UpdateAdminOAuth2ClientInput

func UpdateAdminOAuth2Client(ctx context.Context, deps AdminOAuth2ClientDeps, in UpdateAdminOAuth2ClientInput) (*oauthdomain.OAuth2Client, error) {
	tenantID := tenantports.TenantID(ctx)
	if in.McpEntitlementResourceIDs != nil && len(*in.McpEntitlementResourceIDs) != 0 {
		if deps.McpResourceServers == nil {
			return nil, errors.New("MCP resource servers are not wired")
		}
		servers, err := deps.McpResourceServers.ListAll(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		ids := *in.McpEntitlementResourceIDs
		for i, id := range ids {
			if id == "" || slices.Contains(ids[:i], id) || !slices.ContainsFunc(servers, func(s *oauthdomain.McpResourceServer) bool { return s.ID == id }) {
				return nil, NewOAuthError("invalid_client_metadata", "MCP entitlement resource IDs must be distinct registered resource servers in this tenant.")
			}
		}
	}
	var changed []string
	updated, err := deps.ClientRepo.Update(ctx, tenantID, in.ClientID, func(client *oauthdomain.OAuth2Client) (*oauthdomain.OAuth2Client, error) {
		if client == nil {
			return nil, ErrClientNotFound
		}
		if in.CheckCurrent != nil {
			if err := in.CheckCurrent(client); err != nil {
				return nil, err
			}
		}
		if client.MetadataDocument && (in.ClientName != nil || in.RedirectURIs != nil || in.GrantTypes != nil ||
			in.ResponseTypes != nil || in.RequirePAR != nil || in.RequirePKCE != nil || in.DpopBoundTokens != nil ||
			in.BackChannelLogoutURI != nil || in.BackChannelLogoutSessionRequired != nil ||
			in.FrontChannelLogoutURI != nil || in.FrontChannelLogoutSessionRequired != nil || in.McpEntitlementResourceIDs != nil) {
			return nil, NewOAuthError("invalid_client_metadata", "Only scope can be updated for a client ID metadata document.")
		}
		updated := *client
		changed = []string{}
		if in.McpEntitlementResourceIDs != nil {
			ids := *in.McpEntitlementResourceIDs
			if len(ids) != 0 && client.ApplicationID == "" {
				return nil, NewOAuthError("invalid_client_metadata", "MCP entitlement claims require an application.")
			}
			if !slices.Equal(client.McpEntitlementResourceIDs, ids) {
				updated.McpEntitlementResourceIDs = slices.Clone(ids)
				changed = append(changed, "mcp_entitlement_resource_ids")
			}
		}
		if in.ClientName != nil && !adminEqualOptionalString(client.ClientName, in.ClientName) {
			updated.ClientName = in.ClientName
			changed = append(changed, "client_name")
		}
		if in.RedirectURIs != nil {
			redirectURIs := *in.RedirectURIs
			if err := validateRedirectURIFragments(redirectURIs); err != nil {
				return nil, err
			}
			if !slices.Equal(client.RedirectURIs, redirectURIs) {
				updated.RedirectURIs = slices.Clone(redirectURIs)
				changed = append(changed, "redirect_uris")
			}
		}
		if in.GrantTypes != nil && !slices.Equal(client.GrantTypes, *in.GrantTypes) {
			updated.GrantTypes = slices.Clone(*in.GrantTypes)
			changed = append(changed, "grant_types")
		}
		if in.ResponseTypes != nil && !slices.Equal(client.ResponseTypes, *in.ResponseTypes) {
			updated.ResponseTypes = slices.Clone(*in.ResponseTypes)
			changed = append(changed, "response_types")
		}
		if in.Scope != nil && client.Scope != *in.Scope {
			updated.Scope = *in.Scope
			changed = append(changed, "scope")
		}
		if in.RequirePAR != nil && client.RequirePushedAuthorizationRequests != *in.RequirePAR {
			updated.RequirePushedAuthorizationRequests = *in.RequirePAR
			changed = append(changed, "require_pushed_authorization_requests")
		}
		if in.DpopBoundTokens != nil && client.DpopBoundAccessTokens != *in.DpopBoundTokens {
			updated.DpopBoundAccessTokens = *in.DpopBoundTokens
			changed = append(changed, "dpop_bound_access_tokens")
		}
		if in.RequirePKCE != nil && client.RequirePKCE != *in.RequirePKCE {
			updated.RequirePKCE = *in.RequirePKCE
			changed = append(changed, "require_pkce")
		}
		if in.BackChannelLogoutURI != nil && !adminEqualOptionalString(client.BackChannelLogoutURI, in.BackChannelLogoutURI) {
			updated.BackChannelLogoutURI = in.BackChannelLogoutURI
			changed = append(changed, "backchannel_logout_uri")
		}
		if in.BackChannelLogoutSessionRequired != nil && client.BackChannelLogoutSessionRequired != *in.BackChannelLogoutSessionRequired {
			updated.BackChannelLogoutSessionRequired = *in.BackChannelLogoutSessionRequired
			changed = append(changed, "backchannel_logout_session_required")
		}
		if in.FrontChannelLogoutURI != nil && !adminEqualOptionalString(client.FrontChannelLogoutURI, in.FrontChannelLogoutURI) {
			updated.FrontChannelLogoutURI = in.FrontChannelLogoutURI
			changed = append(changed, "frontchannel_logout_uri")
		}
		if in.FrontChannelLogoutSessionRequired != nil && client.FrontChannelLogoutSessionRequired != *in.FrontChannelLogoutSessionRequired {
			updated.FrontChannelLogoutSessionRequired = *in.FrontChannelLogoutSessionRequired
			changed = append(changed, "frontchannel_logout_session_required")
		}
		if len(changed) == 0 {
			return &updated, nil
		}
		updated.UpdatedAt = adminNow(in.Now)
		if err := updated.Validate(); err != nil {
			return nil, NewOAuthError("invalid_client_metadata", err.Error())
		}
		return &updated, nil
	})
	if err != nil {
		return nil, err
	}
	if len(changed) == 0 {
		return updated, nil
	}
	emit(deps.Emit, &oauthdomain.AdminOAuth2ClientUpdated{
		At: adminNow(in.Now), TenantID: tenantID, ActorUserID: in.ActorUserID, ClientID: updated.ClientID,
		ChangedFields: changed,
	})
	return updated, nil
}

func DeleteAdminOAuth2Client(
	ctx context.Context,
	deps AdminOAuth2ClientDeps,
	actorUserID, clientID string,
	now time.Time,
	checks ...func(*oauthdomain.OAuth2Client) error,
) error {
	if deps.ClientDeletion == nil {
		return errors.New("client deletion is not wired")
	}
	tenantID := tenantports.TenantID(ctx)
	// 単独の削除の操作が、専用状態、束縛と使用量を同じ確定で消す。行だけを消す経路へ戻らない。
	err := deps.ClientDeletion.DeleteStandalone(ctx, tenantID, clientID, checks...)
	if errors.Is(err, clientports.ErrCatalogClientNotFound) {
		return ErrClientNotFound
	}
	if err != nil {
		return err
	}
	emit(deps.Emit, &oauthdomain.AdminOAuth2ClientDeleted{
		At: adminNow(now), TenantID: tenantID, ActorUserID: actorUserID, ClientID: clientID,
	})
	return nil
}

func adminNow(now time.Time) time.Time {
	if now.IsZero() {
		return clock.Now()
	}
	return now.UTC()
}

func adminEqualOptionalString(left, right *string) bool {
	return left == nil && right == nil ||
		left != nil && right != nil && *left == *right
}
