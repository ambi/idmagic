package usecases

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/ambi/idmagic/backend/shared/protocol/mcp"
	upstreamoauthdomain "github.com/ambi/idmagic/backend/upstreamoauth/internal/domain"
	upstreamoauthports "github.com/ambi/idmagic/backend/upstreamoauth/internal/ports"
)

const discoveryTimeout = 15 * time.Second

// clientName は、認可サーバーが同意画面で示すクライアントの名前である。
const clientName = "IdMagic"

var (
	// ErrInvalidDiscoveryTarget は、中継先が HTTPS の公開 URL でないことを表す。外へは接続していない。
	ErrInvalidDiscoveryTarget = errors.New("discovery target is not a public HTTPS URL")
	// ErrAuthorizationServerChanged は、管理者が確かめた認可サーバーを再び検出できないことを表す。
	ErrAuthorizationServerChanged = errors.New("authorization server changed")
	// ErrClientRegistrationFailed は、クライアントを自動で登録できないことを表す。
	ErrClientRegistrationFailed = errors.New("client registration failed")
)

// CallbackURI はコネクタのリダイレクト URL である。
func CallbackURI(tenantIssuer, connectorID string) string {
	return strings.TrimRight(tenantIssuer, "/") + "/api/upstream-oauth/v1/callback/" + url.PathEscape(connectorID)
}

// ClientDocumentURL は、クライアント ID を兼ねるコネクタの文書の URL である (REQ-UPSTREAMOAUTH-022)。
func ClientDocumentURL(tenantIssuer, connectorID string) string {
	return strings.TrimRight(tenantIssuer, "/") + "/api/upstream-oauth/v1/clients/" + url.PathEscape(connectorID)
}

// ClientDocument は認可サーバーが読むクライアント ID の文書である。
type ClientDocument struct {
	ClientID                string                                      `json:"client_id"`
	ClientName              string                                      `json:"client_name"`
	RedirectURIs            []string                                    `json:"redirect_uris"`
	GrantTypes              []string                                    `json:"grant_types"`
	ResponseTypes           []string                                    `json:"response_types"`
	TokenEndpointAuthMethod upstreamoauthdomain.TokenEndpointAuthMethod `json:"token_endpoint_auth_method"`
}

// GetClientDocument は、文書で登録した有効なコネクタの文書を返す (REQ-UPSTREAMOAUTH-022)。
func GetClientDocument(ctx context.Context, deps Deps, tenantID, tenantIssuer, connectorID string) (*ClientDocument, error) {
	connector, err := activeConnector(ctx, deps, tenantID, connectorID)
	if err != nil {
		return nil, err
	}
	if connector.RegistrationMethod != upstreamoauthdomain.RegistrationMetadataDocument {
		return nil, ErrConnectorNotFound
	}
	return &ClientDocument{
		ClientID: ClientDocumentURL(tenantIssuer, connectorID), ClientName: clientName, RedirectURIs: []string{CallbackURI(tenantIssuer, connectorID)},
		GrantTypes: []string{"authorization_code", "refresh_token"}, ResponseTypes: []string{"code"},
		TokenEndpointAuthMethod: upstreamoauthdomain.AuthMethodNone,
	}, nil
}

// Discover は中継先の認証と認可サーバーを検出する。何も保存しない (REQ-UPSTREAMOAUTH-020)。
func Discover(ctx context.Context, client upstreamoauthports.DiscoveryClient, target, tenantIssuer string) (upstreamoauthdomain.Discovery, error) {
	if _, err := upstreamoauthdomain.ParseOutboundURL(target); err != nil {
		return upstreamoauthdomain.Discovery{}, ErrInvalidDiscoveryTarget
	}
	ctx, cancel := context.WithTimeout(ctx, discoveryTimeout)
	defer cancel()
	status, challenges, err := client.Probe(ctx, target)
	if err != nil {
		return upstreamoauthdomain.DiscoveryFailed(upstreamoauthdomain.FailureUnreachable), nil
	}
	var challenge upstreamoauthdomain.BearerChallenge
	if status == http.StatusUnauthorized {
		challenge = upstreamoauthdomain.ParseBearerChallenge(challenges)
	}
	resource, failure := discoverResource(ctx, client, target, challenge.ResourceMetadata)
	if failure == upstreamoauthdomain.FailureMetadataNotFound && status >= 200 && status < 300 {
		failure = upstreamoauthdomain.FailureAuthenticationNotRequired
	}
	if failure != "" {
		return upstreamoauthdomain.DiscoveryFailed(failure), nil
	}
	if slices.Contains(resource.AuthorizationServers, tenantIssuer) {
		return upstreamoauthdomain.Discovery{Authentication: upstreamoauthdomain.AuthenticationIdmagicToken}, nil
	}
	server, failure := discoverServer(ctx, client, resource.AuthorizationServers[0])
	if failure != "" {
		return upstreamoauthdomain.DiscoveryFailed(failure), nil
	}
	scopes := challenge.Scopes
	if len(scopes) == 0 {
		scopes = resource.Scopes
	}
	server.Protect(resource.Resource, scopes)
	return upstreamoauthdomain.Discovery{Authentication: upstreamoauthdomain.AuthenticationUpstreamOAuth, Server: server}, nil
}

func discoverResource(ctx context.Context, client upstreamoauthports.DiscoveryClient, target, advertised string) (upstreamoauthdomain.ResourceMetadata, upstreamoauthdomain.DiscoveryFailure) {
	urls, err := mcp.ProtectedResourceMetadataURLs(target)
	if err != nil {
		return upstreamoauthdomain.ResourceMetadata{}, upstreamoauthdomain.FailureMetadataInvalid
	}
	if advertised != "" && !slices.Contains(urls, advertised) {
		urls = append([]string{advertised}, urls...)
	}
	body, found, failure := firstDocument(ctx, client, urls, upstreamoauthdomain.FailureMetadataNotFound, upstreamoauthdomain.FailureMetadataInvalid)
	if failure != "" {
		return upstreamoauthdomain.ResourceMetadata{}, failure
	}
	return upstreamoauthdomain.ParseResourceMetadata(body, found, target)
}

func discoverServer(ctx context.Context, client upstreamoauthports.DiscoveryClient, issuer string) (*upstreamoauthdomain.DiscoveredServer, upstreamoauthdomain.DiscoveryFailure) {
	urls, err := upstreamoauthdomain.AuthorizationServerMetadataURLs(issuer)
	if err != nil {
		return nil, upstreamoauthdomain.FailureServerMetadataInvalid
	}
	body, _, failure := firstDocument(ctx, client, urls, upstreamoauthdomain.FailureServerMetadataNotFound, upstreamoauthdomain.FailureServerMetadataInvalid)
	if failure != "" {
		return nil, failure
	}
	return upstreamoauthdomain.ParseAuthorizationServerMetadata(body, issuer)
}

// firstDocument は urls を順に試し、404 でない最初の応答の本文と URL を返す。
func firstDocument(ctx context.Context, client upstreamoauthports.DiscoveryClient, urls []string, missing, invalid upstreamoauthdomain.DiscoveryFailure) ([]byte, string, upstreamoauthdomain.DiscoveryFailure) {
	for _, target := range urls {
		if _, err := upstreamoauthdomain.ParseOutboundURL(target); err != nil {
			return nil, "", invalid
		}
		status, body, err := client.GetDocument(ctx, target)
		switch {
		case errors.Is(err, upstreamoauthports.ErrDocumentTooLarge):
			return nil, "", invalid
		case err != nil:
			return nil, "", upstreamoauthdomain.FailureUnreachable
		case status == http.StatusNotFound:
			continue
		case status != http.StatusOK:
			return nil, "", invalid
		}
		return body, target, ""
	}
	return nil, "", missing
}

// DiscoveredConnectorInput は、管理者が確かめた認可サーバーへの登録である。ClientID と ClientSecret は
// 手入力した資格情報で、両方が空なら自動で登録する。
type DiscoveredConnectorInput struct {
	TenantID, TenantIssuer, Name, UpstreamURL string
	// ConfirmedIssuer は管理者が検出の結果で確かめた発行者である。
	ConfirmedIssuer        string
	ClientID, ClientSecret string
	AllowedScopes          []string
}

// CreateDiscoveredConnector は検出をやり直し、確かめた発行者のままならコネクタを作る (REQ-UPSTREAMOAUTH-021)。
func CreateDiscoveredConnector(ctx context.Context, deps Deps, in DiscoveredConnectorInput) (*upstreamoauthdomain.Connector, error) {
	if strings.TrimSpace(in.Name) == "" || (in.ClientID == "") != (in.ClientSecret == "") {
		return nil, upstreamoauthdomain.ErrInvalidConnector
	}
	// 登録は認可サーバーに残るので、名前の重複を先に見つける。同時の作成は保存の一意制約が拒む。
	existing, err := deps.Connectors.List(ctx, in.TenantID)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(existing, func(c *upstreamoauthdomain.Connector) bool { return c.Name == in.Name }) {
		return nil, upstreamoauthports.ErrConnectorConflict
	}
	discovery, err := Discover(ctx, deps.Discovery, in.UpstreamURL, in.TenantIssuer)
	if errors.Is(err, ErrInvalidDiscoveryTarget) {
		return nil, upstreamoauthdomain.ErrInvalidConnector
	}
	if err != nil {
		return nil, err
	}
	server := discovery.Server
	if server == nil || server.Issuer != in.ConfirmedIssuer {
		return nil, ErrAuthorizationServerChanged
	}
	connector := upstreamoauthdomain.Connector{
		ID: uuid.NewV4().String(), TenantID: in.TenantID, Name: in.Name, AllowedScopes: in.AllowedScopes,
		AuthorizationEndpoint: server.AuthorizationEndpoint, TokenEndpoint: server.TokenEndpoint, RevocationEndpoint: server.RevocationEndpoint,
		Issuer: server.Issuer, Resource: server.Resource, ResponseIssRequired: server.ResponseIssRequired,
	}
	if in.ClientID != "" {
		connector.RegistrationMethod = upstreamoauthdomain.RegistrationManual
		connector.ClientID, connector.ClientSecret, connector.TokenEndpointAuthMethod = in.ClientID, in.ClientSecret, server.SecretAuthMethod()
	} else if err := registerClient(ctx, deps, &connector, *server, in.TenantIssuer); err != nil {
		return nil, err
	}
	return saveNewConnector(ctx, deps, connector)
}

func registerClient(ctx context.Context, deps Deps, connector *upstreamoauthdomain.Connector, server upstreamoauthdomain.DiscoveredServer, tenantIssuer string) error {
	connector.RegistrationMethod = server.Registration(tenantIssuer)
	switch connector.RegistrationMethod {
	case upstreamoauthdomain.RegistrationMetadataDocument:
		connector.ClientID, connector.TokenEndpointAuthMethod = ClientDocumentURL(tenantIssuer, connector.ID), upstreamoauthdomain.AuthMethodNone
		return nil
	case upstreamoauthdomain.RegistrationDynamic:
		connector.TokenEndpointAuthMethod, _ = server.DynamicAuthMethod()
		registered, err := deps.Discovery.RegisterClient(ctx, upstreamoauthports.ClientRegistration{
			Endpoint: server.RegistrationEndpoint, ClientName: clientName, RedirectURI: CallbackURI(tenantIssuer, connector.ID), AuthMethod: connector.TokenEndpointAuthMethod,
		})
		if errors.Is(err, upstreamoauthports.ErrClientRegistrationRefused) {
			return ErrClientRegistrationFailed
		}
		connector.ClientID, connector.ClientSecret = registered.ClientID, registered.ClientSecret
		return err
	default:
		return ErrClientRegistrationFailed
	}
}
