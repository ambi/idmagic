// Package testing_client は、テストが登録する有効な OAuth2 クライアントを作る。
//
// 認証方式ごとの関数が、登録として成り立つ値を埋める。テストの結論を左右する値は、デフォルト値と
// 同じでも引数で書く。省くと、何を検査しているかがテストから読めなくなる。
package testing_client

import (
	"time"

	clientdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/client/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// RedirectURI は、RedirectURIs を渡さないクライアントが登録するリダイレクト URI である。
const RedirectURI = "https://app.example/cb"

// Option は、デフォルト値からの差分である。名前のある Option がない項目は関数で直接書き換える。
type Option func(*clientdomain.OAuth2Client)

// Confidential は、secret を client_secret_basic で提示する機密クライアントを返す。
func Confidential(clientID, secret string, options ...Option) *clientdomain.OAuth2Client {
	client := newClient(clientID, spec.ClientConfidential, clientdomain.AuthMethodClientSecretBasic)
	client.ClientSecretHash = new(clientdomain.HashClientSecret(secret))
	return apply(client, options)
}

// PrivateKeyJWT は、jwks の鍵で署名したアサーションで認証する機密クライアントを返す。
func PrivateKeyJWT(clientID string, jwks map[string]any, options ...Option) *clientdomain.OAuth2Client {
	client := newClient(clientID, spec.ClientConfidential, clientdomain.AuthMethodPrivateKeyJwt)
	client.JWKS = jwks
	return apply(client, options)
}

// Public は、クライアント認証をしない公開クライアントを返す。
func Public(clientID string, options ...Option) *clientdomain.OAuth2Client {
	return apply(newClient(clientID, spec.ClientPublic, clientdomain.AuthMethodNone), options)
}

// Grants は、使えるグラントを grants だけにする。デフォルトは authorization_code である。
func Grants(grants ...spec.GrantType) Option {
	return func(c *clientdomain.OAuth2Client) { c.GrantTypes = grants }
}

// Scope は、登録するスコープを空白区切りで置き換える。デフォルトは openid と profile である。
func Scope(scope string) Option {
	return func(c *clientdomain.OAuth2Client) { c.Scope = scope }
}

// RedirectURIs は、登録するリダイレクト URI を置き換える。
func RedirectURIs(uris ...string) Option {
	return func(c *clientdomain.OAuth2Client) { c.RedirectURIs = uris }
}

// AuthMethod は、トークンエンドポイントでの認証方式を置き換える。
func AuthMethod(method clientdomain.TokenEndpointAuthMethod) Option {
	return func(c *clientdomain.OAuth2Client) { c.TokenEndpointAuthMethod = method }
}

// Tenant は、クライアントを登録するテナントを置き換える。デフォルトは default テナントである。
func Tenant(tenantID string) Option {
	return func(c *clientdomain.OAuth2Client) { c.TenantID = tenantID }
}

// FirstParty は、同意画面を省く IdP 自身のクライアントにする。
func FirstParty(c *clientdomain.OAuth2Client) { c.FirstParty = true }

func newClient(clientID string, clientType spec.ClientType, method clientdomain.TokenEndpointAuthMethod) *clientdomain.OAuth2Client {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &clientdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: clientID, ClientType: clientType,
		RedirectURIs:             []string{RedirectURI},
		GrantTypes:               []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  method,
		Scope:                    "openid profile",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              clientdomain.FapiNone,
		CreatedAt:                now, UpdatedAt: now,
	}
}

func apply(client *clientdomain.OAuth2Client, options []Option) *clientdomain.OAuth2Client {
	for _, option := range options {
		option(client)
	}
	return client
}
