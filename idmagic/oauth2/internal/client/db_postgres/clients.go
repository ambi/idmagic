package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauth2pg "github.com/ambi/idmagic/idmagic/oauth2/internal/db_postgres"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

// OAuth2ClientRepository は OAuth2Client を PostgreSQL に永続化する。クエリは sqlc 生成;
// Pool は oauth2pg.DBTX を構造的に満たす。
type OAuth2ClientRepository struct{ Pool sharedpg.DB }

func (r *OAuth2ClientRepository) Update(ctx context.Context, tenantID, clientID string, change func(*oauthdomain.OAuth2Client) (*oauthdomain.OAuth2Client, error)) (*oauthdomain.OAuth2Client, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*oauthdomain.OAuth2Client, error) {
		_, err := oauth2pg.New(tx).LockClientForUpdate(ctx, oauth2pg.LockClientForUpdateParams{TenantID: tenantID, ClientID: clientID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		bound := &OAuth2ClientRepository{Pool: sharedpg.BindTransaction(tx)}
		current, err := bound.FindByID(ctx, tenantID, clientID)
		if err != nil {
			return nil, err
		}
		updated, err := change(current)
		if err != nil {
			return nil, err
		}
		if updated == nil {
			return nil, bound.Delete(ctx, tenantID, clientID)
		}
		if current == nil {
			err = bound.Create(ctx, updated)
		} else {
			err = bound.replaceLocked(ctx, updated)
		}
		if err != nil {
			return nil, err
		}
		return bound.FindByID(ctx, tenantID, clientID)
	})
}

func clientFromRow(row *oauth2pg.Oauth2Client) (*oauthdomain.OAuth2Client, error) {
	c := &oauthdomain.OAuth2Client{
		TenantID:                           row.TenantID,
		ClientID:                           row.ClientID,
		ApplicationID:                      sharedpg.UUIDString(row.ApplicationID),
		ClientType:                         spec.ClientType(row.ClientType),
		TokenEndpointAuthMethod:            oauthdomain.TokenEndpointAuthMethod(row.TokenEndpointAuthMethod),
		Scope:                              row.Scope,
		McpEntitlementResourceIDs:          append([]string(nil), row.McpEntitlementResourceIds...),
		IDTokenSignedResponseAlg:           signingdomain.SignatureAlgorithm(row.IDTokenSignedResponseAlg),
		RequirePushedAuthorizationRequests: row.RequirePushedAuthorizationRequests,
		RequirePKCE:                        row.RequirePkce,
		DpopBoundAccessTokens:              row.DpopBoundAccessTokens,
		FapiProfile:                        oauthdomain.FapiProfile(row.FapiProfile),
		BackChannelLogoutSessionRequired:   row.BackchannelLogoutSessionRequired,
		FrontChannelLogoutSessionRequired:  row.FrontchannelLogoutSessionRequired,
		FirstParty:                         row.FirstParty,
		MetadataDocument:                   row.MetadataDocument,
		CreatedAt:                          row.CreatedAt,
		UpdatedAt:                          row.UpdatedAt,
	}
	if row.ClientSecretHash.Valid {
		c.ClientSecretHash = &row.ClientSecretHash.String
	}
	if row.ClientName.Valid {
		c.ClientName = &row.ClientName.String
	}
	if row.JwksUri.Valid {
		c.JwksURI = &row.JwksUri.String
	}
	if row.TlsClientAuthSubjectDn.Valid {
		c.TlsClientAuthSubjectDN = &row.TlsClientAuthSubjectDn.String
	}
	if row.BackchannelLogoutUri.Valid {
		c.BackChannelLogoutURI = &row.BackchannelLogoutUri.String
	}
	if row.FrontchannelLogoutUri.Valid {
		c.FrontChannelLogoutURI = &row.FrontchannelLogoutUri.String
	}
	if err := json.Unmarshal(row.RedirectUris, &c.RedirectURIs); err != nil {
		return nil, err
	}
	// NULL は移行 SQL がまだ複製していない旧バージョンの行である。認可用の値で補わず、空として扱う。
	// 空の一覧はドメインで nil に揃え、書いたクライアントと読み直したクライアントを等しく保つ。
	if len(row.PostLogoutRedirectUris) > 0 {
		if err := json.Unmarshal(row.PostLogoutRedirectUris, &c.PostLogoutRedirectURIs); err != nil {
			return nil, err
		}
		if len(c.PostLogoutRedirectURIs) == 0 {
			c.PostLogoutRedirectURIs = nil
		}
	}
	if err := json.Unmarshal(row.GrantTypes, &c.GrantTypes); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.ResponseTypes, &c.ResponseTypes); err != nil {
		return nil, err
	}
	if len(row.Jwks) > 0 {
		if err := json.Unmarshal(row.Jwks, &c.JWKS); err != nil {
			return nil, err
		}
	}
	if len(row.ClaimPolicy) > 0 {
		var policy claimdomain.ClaimMappingPolicy
		if err := json.Unmarshal(row.ClaimPolicy, &policy); err != nil {
			return nil, err
		}
		c.ClaimPolicy = &policy
	}
	return c, c.Validate()
}

func (r *OAuth2ClientRepository) FindByID(ctx context.Context, tenantID, clientID string) (*oauthdomain.OAuth2Client, error) {
	row, err := oauth2pg.New(r.Pool).GetClientByID(ctx, oauth2pg.GetClientByIDParams{TenantID: tenantID, ClientID: clientID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return clientFromRow(row)
}

func (r *OAuth2ClientRepository) LookupBindableClient(ctx context.Context, tenantID, clientID string) (bool, bool, error) {
	client, err := r.FindByID(ctx, tenantID, clientID)
	if err != nil || client == nil {
		return false, false, err
	}
	return true, client.AgentClientAuthMethodAllowed(), nil
}

func (r *OAuth2ClientRepository) FindAll(ctx context.Context, tenantID string) ([]*oauthdomain.OAuth2Client, error) {
	rows, err := oauth2pg.New(r.Pool).ListClientsByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*oauthdomain.OAuth2Client, 0, len(rows))
	for _, row := range rows {
		c, err := clientFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// ListPage implements ports.OAuth2ClientRepository.ListPage
// : keyset pagination ordered by client_id ascending — matching the
// admin handler's pre-existing re-sort of FindAll's rows — strictly after
// afterClientID ("" for the first page).
func (r *OAuth2ClientRepository) ListPage(ctx context.Context, tenantID, afterClientID string, limit int) ([]*oauthdomain.OAuth2Client, error) {
	q := oauth2pg.New(r.Pool)
	var rows []*oauth2pg.Oauth2Client
	var err error
	if afterClientID == "" {
		rows, err = q.ListClientsByTenantPage(ctx, oauth2pg.ListClientsByTenantPageParams{
			TenantID:  tenantID,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	} else {
		rows, err = q.ListClientsByTenantPageAfter(ctx, oauth2pg.ListClientsByTenantPageAfterParams{
			TenantID:      tenantID,
			AfterClientID: afterClientID,
			PageLimit:     int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	}
	if err != nil {
		return nil, err
	}
	out := make([]*oauthdomain.OAuth2Client, 0, len(rows))
	for _, row := range rows {
		c, err := clientFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (r *OAuth2ClientRepository) ListPageBefore(ctx context.Context, tenantID, beforeClientID string, limit int) ([]*oauthdomain.OAuth2Client, error) {
	rows, err := oauth2pg.New(r.Pool).ListClientsByTenantPageBefore(ctx, oauth2pg.ListClientsByTenantPageBeforeParams{
		TenantID: tenantID, BeforeClientID: beforeClientID,
		PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
	})
	if err != nil {
		return nil, err
	}
	slices.Reverse(rows)
	out := make([]*oauthdomain.OAuth2Client, 0, len(rows))
	for _, row := range rows {
		client, err := clientFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, client)
	}
	return out, nil
}

func textOrNil(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func (r *OAuth2ClientRepository) InsertClientMetadataDocument(ctx context.Context, c *oauthdomain.OAuth2Client) error {
	if err := c.Validate(); err != nil {
		return err
	}
	count, err := oauth2pg.New(r.Pool).InsertClientMetadataDocument(ctx, oauth2pg.InsertClientMetadataDocumentParams{
		TenantID: c.TenantID, ClientID: c.ClientID, Scope: c.Scope,
		IDTokenSignedResponseAlg: string(c.IDTokenSignedResponseAlg), CreatedAt: c.CreatedAt,
	})
	if err == nil && count == 0 {
		return clientports.ErrClientAlreadyRegistered
	}
	return err
}

func (r *OAuth2ClientRepository) Create(ctx context.Context, c *oauthdomain.OAuth2Client) error {
	params, err := clientParams(c)
	if err != nil {
		return err
	}
	return oauth2pg.New(r.Pool).CreateClient(ctx, params)
}

// replaceLocked は、Update が固定して読み直した行を c で置き換える。
func (r *OAuth2ClientRepository) replaceLocked(ctx context.Context, c *oauthdomain.OAuth2Client) error {
	p, err := clientParams(c)
	if err != nil {
		return err
	}
	return oauth2pg.New(r.Pool).UpdateClient(ctx, oauth2pg.UpdateClientParams{
		TenantID: p.TenantID, ClientID: p.ClientID, ClientSecretHash: p.ClientSecretHash, ClientName: p.ClientName,
		ClientType: p.ClientType, RedirectUris: p.RedirectUris, GrantTypes: p.GrantTypes, ResponseTypes: p.ResponseTypes,
		TokenEndpointAuthMethod: p.TokenEndpointAuthMethod, Scope: p.Scope, JwksUri: p.JwksUri, Jwks: p.Jwks,
		TlsClientAuthSubjectDn: p.TlsClientAuthSubjectDn, IDTokenSignedResponseAlg: p.IDTokenSignedResponseAlg,
		RequirePushedAuthorizationRequests: p.RequirePushedAuthorizationRequests, RequirePkce: p.RequirePkce,
		DpopBoundAccessTokens: p.DpopBoundAccessTokens, FapiProfile: p.FapiProfile,
		BackchannelLogoutUri: p.BackchannelLogoutUri, BackchannelLogoutSessionRequired: p.BackchannelLogoutSessionRequired,
		FrontchannelLogoutUri: p.FrontchannelLogoutUri, FrontchannelLogoutSessionRequired: p.FrontchannelLogoutSessionRequired,
		FirstParty: p.FirstParty, ClaimPolicy: p.ClaimPolicy, McpEntitlementResourceIds: p.McpEntitlementResourceIds,
		PostLogoutRedirectUris: p.PostLogoutRedirectUris, UpdatedAt: p.UpdatedAt,
	})
}

// clientParams は、保存の境界で c を検証し、列の値にする。
func clientParams(c *oauthdomain.OAuth2Client) (oauth2pg.CreateClientParams, error) {
	var none oauth2pg.CreateClientParams
	if err := c.Validate(); err != nil {
		return none, err
	}
	redirectURIs, err := json.Marshal(c.RedirectURIs)
	if err != nil {
		return none, err
	}
	// 新しいバージョンは常に配列を書き、移行 SQL が NULL の行だけを旧バージョンの行として扱えるようにする。
	postLogoutRedirectURIs, err := json.Marshal(nonNilStrings(c.PostLogoutRedirectURIs))
	if err != nil {
		return none, err
	}
	grantTypes, err := json.Marshal(c.GrantTypes)
	if err != nil {
		return none, err
	}
	responseTypes, err := json.Marshal(c.ResponseTypes)
	if err != nil {
		return none, err
	}
	var jwks []byte
	if c.JWKS != nil {
		jwks, err = json.Marshal(c.JWKS)
		if err != nil {
			return none, err
		}
	}
	var claimPolicy []byte
	if c.ClaimPolicy != nil {
		claimPolicy, err = json.Marshal(c.ClaimPolicy)
		if err != nil {
			return none, err
		}
	}
	return oauth2pg.CreateClientParams{
		TenantID:                           c.TenantID,
		ClientID:                           c.ClientID,
		ClientSecretHash:                   textOrNil(c.ClientSecretHash),
		ClientName:                         textOrNil(c.ClientName),
		ClientType:                         string(c.ClientType),
		RedirectUris:                       redirectURIs,
		GrantTypes:                         grantTypes,
		ResponseTypes:                      responseTypes,
		TokenEndpointAuthMethod:            string(c.TokenEndpointAuthMethod),
		Scope:                              c.Scope,
		JwksUri:                            textOrNil(c.JwksURI),
		Jwks:                               jwks,
		TlsClientAuthSubjectDn:             textOrNil(c.TlsClientAuthSubjectDN),
		IDTokenSignedResponseAlg:           string(c.IDTokenSignedResponseAlg),
		RequirePushedAuthorizationRequests: c.RequirePushedAuthorizationRequests,
		RequirePkce:                        c.RequirePKCE,
		DpopBoundAccessTokens:              c.DpopBoundAccessTokens,
		FapiProfile:                        string(c.FapiProfile),
		BackchannelLogoutUri:               textOrNil(c.BackChannelLogoutURI),
		BackchannelLogoutSessionRequired:   c.BackChannelLogoutSessionRequired,
		FrontchannelLogoutUri:              textOrNil(c.FrontChannelLogoutURI),
		FrontchannelLogoutSessionRequired:  c.FrontChannelLogoutSessionRequired,
		FirstParty:                         c.FirstParty,
		CreatedAt:                          c.CreatedAt,
		UpdatedAt:                          c.UpdatedAt,
		ClaimPolicy:                        claimPolicy,
		McpEntitlementResourceIds:          nonNilStrings(c.McpEntitlementResourceIDs),
		PostLogoutRedirectUris:             postLogoutRedirectURIs,
		MetadataDocument:                   c.MetadataDocument,
	}, nil
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func (r *OAuth2ClientRepository) Delete(ctx context.Context, tenantID, clientID string) error {
	return oauth2pg.New(r.Pool).DeleteClient(ctx, oauth2pg.DeleteClientParams{TenantID: tenantID, ClientID: clientID})
}

func credentialFromRow(row *oauth2pg.Oauth2ClientSecret) oauthdomain.ClientSecretCredential {
	credential := oauthdomain.ClientSecretCredential{
		ID: row.ID, ClientID: row.ClientID, SecretHash: row.SecretHash, CreatedAt: row.CreatedAt,
	}
	if row.ExpiresAt.Valid {
		value := row.ExpiresAt.Time
		credential.ExpiresAt = &value
	}
	if row.RevokedAt.Valid {
		value := row.RevokedAt.Time
		credential.RevokedAt = &value
	}
	return credential
}

func timestamptzOrNil(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}

func (r *OAuth2ClientRepository) ListClientSecretCredentials(ctx context.Context, clientID string) ([]oauthdomain.ClientSecretCredential, error) {
	rows, err := oauth2pg.New(r.Pool).ListClientSecretCredentials(ctx, clientID)
	if err != nil {
		return nil, err
	}
	credentials := make([]oauthdomain.ClientSecretCredential, 0, len(rows))
	for _, row := range rows {
		credentials = append(credentials, credentialFromRow(row))
	}
	return credentials, nil
}

func (r *OAuth2ClientRepository) CreateWithSecret(ctx context.Context, c *oauthdomain.OAuth2Client, credential oauthdomain.ClientSecretCredential) error {
	params, err := clientParams(c)
	if err != nil {
		return err
	}
	_, err = sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (struct{}, error) {
		queries := oauth2pg.New(tx)
		if err := queries.CreateClient(ctx, params); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, insertSecret(ctx, queries, credential)
	})
	return err
}

func insertSecret(ctx context.Context, queries *oauth2pg.Queries, credential oauthdomain.ClientSecretCredential) error {
	return queries.InsertClientSecretCredential(ctx, oauth2pg.InsertClientSecretCredentialParams{
		ID: credential.ID, ClientID: credential.ClientID, SecretHash: credential.SecretHash,
		CreatedAt: credential.CreatedAt, ExpiresAt: timestamptzOrNil(credential.ExpiresAt), RevokedAt: timestamptzOrNil(credential.RevokedAt),
	})
}

func (r *OAuth2ClientRepository) IssueClientSecretCredential(ctx context.Context, legacy *oauthdomain.ClientSecretCredential, credential oauthdomain.ClientSecretCredential, maxActive int, now time.Time) error {
	return r.addSecret(ctx, legacy, credential, maxActive, now, func(*oauth2pg.Queries, string) error { return nil })
}

func (r *OAuth2ClientRepository) RotateClientSecretCredential(ctx context.Context, legacy *oauthdomain.ClientSecretCredential, credential oauthdomain.ClientSecretCredential, maxActive int, now time.Time, graceUntil *time.Time) error {
	return r.addSecret(ctx, legacy, credential, maxActive, now, func(queries *oauth2pg.Queries, id string) error {
		if graceUntil == nil {
			_, err := queries.RevokeClientSecretCredential(ctx, oauth2pg.RevokeClientSecretCredentialParams{ID: id, ClientID: credential.ClientID, RevokedAt: timestamptzOrNil(&now)})
			return err
		}
		_, err := queries.ExpireClientSecretCredential(ctx, oauth2pg.ExpireClientSecretCredentialParams{ID: id, ClientID: credential.ClientID, ExpiresAt: timestamptzOrNil(graceUntil)})
		return err
	})
}

// addSecret は、クライアントの行を固定して有効な件数の上限を確かめ、有効なシークレットごとに retire を呼び、credential を足す。
// シークレットの行がなければ、先に legacy を移す。
func (r *OAuth2ClientRepository) addSecret(
	ctx context.Context, legacy *oauthdomain.ClientSecretCredential, credential oauthdomain.ClientSecretCredential,
	maxActive int, now time.Time, retire func(queries *oauth2pg.Queries, id string) error,
) error {
	_, err := sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (struct{}, error) {
		none, queries := struct{}{}, oauth2pg.New(tx)
		if _, err := queries.LockClientForSecretIssuance(ctx, credential.ClientID); err != nil {
			return none, err
		}
		rows, err := queries.ListClientSecretCredentials(ctx, credential.ClientID)
		if err != nil {
			return none, err
		}
		stored := make([]oauthdomain.ClientSecretCredential, 0, len(rows)+1)
		for _, row := range rows {
			stored = append(stored, credentialFromRow(row))
		}
		if len(stored) == 0 && legacy != nil {
			if err := insertSecret(ctx, queries, *legacy); err != nil {
				return none, err
			}
			stored = append(stored, *legacy)
		}
		var active []string
		for i := range stored {
			if stored[i].IsActiveAt(now) {
				active = append(active, stored[i].ID)
			}
		}
		if len(active) >= maxActive {
			return none, oauthports.ErrClientSecretCredentialLimitExceeded
		}
		for _, id := range active {
			if err := retire(queries, id); err != nil {
				return none, err
			}
		}
		return none, insertSecret(ctx, queries, credential)
	})
	return err
}

func (r *OAuth2ClientRepository) RevokeClientSecretCredential(ctx context.Context, clientID, id string, at time.Time) (bool, error) {
	rows, err := oauth2pg.New(r.Pool).RevokeClientSecretCredential(ctx, oauth2pg.RevokeClientSecretCredentialParams{ID: id, ClientID: clientID, RevokedAt: timestamptzOrNil(&at)})
	return rows == 1, err
}
