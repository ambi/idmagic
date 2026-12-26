package domain

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
)

func fullClaimPolicy() claimdomain.ClaimMappingPolicy {
	return claimdomain.ClaimMappingPolicy{
		NameID: claimdomain.NameIdConfiguration{Format: "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent", SourceAttribute: "user_id"},
		Rules: []claimdomain.ClaimMappingRule{
			{ClaimType: "email", Source: claimdomain.ClaimSourceUserAttribute, SourceKey: "email", Required: true},
			{ClaimType: "tier", Source: claimdomain.ClaimSourceFixed, FixedValue: "gold"},
		},
	}
}

// fullClient は書き出す全項目に既定以外の値を入れる。項目を足したら、ここと除く項目の表のどちらかに加える。
func fullClient() *oauthdomain.OAuth2Client {
	policy := fullClaimPolicy()
	return &oauthdomain.OAuth2Client{
		TenantID: "tenant-a", ClientID: "client-1", ApplicationID: "app-oidc", ClientSecretHash: new(oauthdomain.HashClientSecret("source-secret")),
		ClientName: new("Portal"), ClientType: spec.ClientConfidential,
		RedirectURIs: []string{"https://portal.example/b", "https://portal.example/a"}, PostLogoutRedirectURIs: []string{"https://portal.example/out"},
		GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken}, ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic, Scope: "openid profile",
		JWKS: map[string]any{"keys": []any{map[string]any{"kty": "EC", "crv": "P-256", "x": "x", "y": "y"}}}, JwksURI: new("https://portal.example/jwks"),
		TlsClientAuthSubjectDN: new("CN=portal"), IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		RequirePushedAuthorizationRequests: true, RequirePKCE: true, DpopBoundAccessTokens: true, FapiProfile: oauthdomain.FapiSecurityProfileV2,
		BackChannelLogoutURI: new("https://portal.example/bcl"), BackChannelLogoutSessionRequired: true,
		FrontChannelLogoutURI: new("https://portal.example/fcl"), FrontChannelLogoutSessionRequired: true,
		FirstParty: false, CreatedAt: time.Unix(1, 0).UTC(), UpdatedAt: time.Unix(2, 0).UTC(), ClaimPolicy: &policy,
	}
}

func fullServiceProvider() *samldomain.SamlServiceProvider {
	return &samldomain.SamlServiceProvider{
		TenantID: "tenant-a", IDPProfileID: samldomain.DefaultIDPProfileID, EntityID: "urn:sp", ApplicationID: "app-saml",
		DisplayName: "SP", ACSURLs: []string{"https://sp.example/acs"}, SLOURL: "https://sp.example/slo", Audience: "urn:audience",
		ClaimPolicy: fullClaimPolicy(), SignAssertion: true, SignResponse: true, WantAuthnRequestsSigned: true,
		AuthnRequestSigningCertificatePEM: "-----BEGIN CERTIFICATE-----", CreatedAt: time.Unix(1, 0).UTC(), UpdatedAt: time.Unix(2, 0).UTC(),
	}
}

func fullRelyingParty() *wsfeddomain.WsFedRelyingParty {
	return &wsfeddomain.WsFedRelyingParty{
		TenantID: "tenant-a", Wtrealm: "urn:rp", ApplicationID: "app-wsfed", DisplayName: "RP", ReplyURLs: []string{"https://rp.example/wsfed"},
		Audience: "urn:rp:audience", TokenType: wsfeddomain.WsFedTokenType("urn:oasis:names:tc:SAML:2.0:assertion"), ClaimPolicy: fullClaimPolicy(),
		CreatedAt: time.Unix(1, 0).UTC(), UpdatedAt: time.Unix(2, 0).UTC(),
	}
}

// 構成マニフェストが表さない項目。表に載せた理由は書き出しの仕様（REQ-SEEDING-015）とモデルの節が定める。
var (
	clientFieldsNotExported = []string{"TenantID", "ApplicationID", "ClientSecretHash", "FirstParty", "MetadataDocument", "CreatedAt", "UpdatedAt", "McpEntitlementResourceIDs"}
	spFieldsNotExported     = []string{"TenantID", "ApplicationID", "CreatedAt", "UpdatedAt"}
	rpFieldsNotExported     = []string{"TenantID", "ApplicationID", "EntraProfile", "UsernameTokenIdentifier", "CreatedAt", "UpdatedAt"}
	appFieldsNotExported    = []string{"TenantID", "Status", "IconURL", "IconObjectKey", "CategoryIDs", "CreatedAt", "UpdatedAt", "Protocol"}
)

// requireEveryFieldSet は、所有者の型に足した項目を書き出しか除く項目の表のどちらかへ分類させる。
func requireEveryFieldSet(t *testing.T, value any, excluded []string) {
	t.Helper()
	v := reflect.ValueOf(value).Elem()
	for i := range v.NumField() {
		name := v.Type().Field(i).Name
		if !slices.Contains(excluded, name) && v.Field(i).IsZero() {
			t.Errorf("%s.%s is neither exported by the configuration manifest nor listed as not exported", v.Type().Name(), name)
		}
	}
}

func withoutFields[T any](value *T, fields []string) T {
	copied := *value
	v := reflect.ValueOf(&copied).Elem()
	for _, name := range fields {
		field := v.FieldByName(name)
		field.Set(reflect.Zero(field.Type()))
	}
	return copied
}

//spec:covers REQ-SEEDING-014: 連携先の全項目を、書き出しと適用の変換で落とさない。
func TestConfigurationSeedsPreserveEveryExportedField(t *testing.T) {
	client, sp, rp := fullClient(), fullServiceProvider(), fullRelyingParty()
	requireEveryFieldSet(t, client, clientFieldsNotExported)
	requireEveryFieldSet(t, sp, spFieldsNotExported)
	requireEveryFieldSet(t, rp, rpFieldsNotExported)

	restoredClient := OIDCClientSeedFrom(client).Client("tenant-b", nil, time.Unix(9, 0))
	if got, want := withoutFields(restoredClient, clientFieldsNotExported), withoutFields(client, clientFieldsNotExported); !reflect.DeepEqual(got, want) {
		t.Errorf("client round trip = %+v, want %+v", got, want)
	}
	restoredSP := SAMLServiceProviderSeedFrom(sp).ServiceProvider("tenant-b", time.Unix(9, 0))
	if got, want := withoutFields(restoredSP, spFieldsNotExported), withoutFields(sp, spFieldsNotExported); !reflect.DeepEqual(got, want) {
		t.Errorf("service provider round trip = %+v, want %+v", got, want)
	}
	restoredRP := WsFedRelyingPartySeedFrom(rp).RelyingParty("tenant-b", time.Unix(9, 0))
	if got, want := withoutFields(restoredRP, rpFieldsNotExported), withoutFields(rp, rpFieldsNotExported); !reflect.DeepEqual(got, want) {
		t.Errorf("relying party round trip = %+v, want %+v", got, want)
	}

	app := &appdomain.Application{
		TenantID: "tenant-a", ID: "app-oidc", Name: "Portal", Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		IconURL: "https://icons.example/p.png", IconObjectKey: "icons/p", LaunchURL: "https://portal.example/",
		Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "client-1"}, CategoryIDs: []string{"cat"},
		CreatedAt: time.Unix(1, 0).UTC(), UpdatedAt: time.Unix(2, 0).UTC(),
	}
	requireEveryFieldSet(t, app, appFieldsNotExported)
	manifest, _ := ExportConfiguration(ConfigurationSnapshot{Applications: []ApplicationSnapshot{{Application: app, Client: client}}})
	seed := manifest.Resources[0].Application
	if !seed.MatchesApplication(app) {
		t.Errorf("exported application seed %+v does not match the source application", seed)
	}
	if got := seed.Application("tenant-b", time.Time{}); got.Name != app.Name || got.LaunchURL != app.LaunchURL || !reflect.DeepEqual(got.Protocol, app.Protocol) {
		t.Errorf("application round trip = %+v, want the name, launch URL and protocol of %+v", got, app)
	}
}

//spec:covers REQ-SEEDING-015: シークレットで認証するクライアントの値とハッシュを書かず、file の参照を書く。
func TestExportConfigurationReplacesClientSecretsWithReferences(t *testing.T) {
	client := fullClient()
	app := &appdomain.Application{
		ID: "app-oidc", Name: "Portal", Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: client.ClientID},
	}
	manifest, _ := ExportConfiguration(ConfigurationSnapshot{Applications: []ApplicationSnapshot{{Application: app, Client: client}}})

	resource := manifest.Resources[0]
	want := map[string]SecretReference{ClientSecretName: {Provider: SecretProviderFile, Locator: "clients/client-1", Version: "v1"}}
	if !reflect.DeepEqual(resource.Secrets, want) {
		t.Fatalf("secrets = %+v, want %+v", resource.Secrets, want)
	}
	encoded, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	rendered := strings.ToLower(string(encoded))
	for _, leaked := range []string{"source-secret", *client.ClientSecretHash, "secret_hash"} {
		if strings.Contains(rendered, strings.ToLower(leaked)) {
			t.Errorf("exported manifest contains %q", leaked)
		}
	}

	public := fullClient()
	public.TokenEndpointAuthMethod = oauthdomain.AuthMethodPrivateKeyJwt
	manifest, _ = ExportConfiguration(ConfigurationSnapshot{Applications: []ApplicationSnapshot{{Application: app, Client: public}}})
	if manifest.Resources[0].Secrets != nil {
		t.Fatalf("private_key_jwt client secrets = %+v, want none", manifest.Resources[0].Secrets)
	}
}

//spec:covers REQ-SEEDING-014: 要素を Application の ID の昇順に並べ、書き出し元を記録する。
//spec:covers REQ-SEEDING-015: 表せない構成をマニフェストに含めず、論理キーと理由を報告する。
func TestExportConfigurationOrdersApplicationsAndReportsOmissions(t *testing.T) {
	active := func(id string, protocol *appdomain.ApplicationProtocol) *appdomain.Application {
		return &appdomain.Application{ID: id, Name: id, Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive, Protocol: protocol}
	}
	oidc := &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "client-1"}
	saml := &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolSAML, EntityID: "urn:sp"}
	wsfed := &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolWsFed, Wtrealm: "urn:rp"}
	weblink := &appdomain.Application{ID: "c-weblink", Name: "Link", Kind: appdomain.ApplicationWeblink, Status: appdomain.ApplicationActive, LaunchURL: "https://link.example/", CategoryIDs: []string{"cat"}}
	disabled := active("d-disabled", nil)
	disabled.Kind, disabled.Status = appdomain.ApplicationWeblink, appdomain.ApplicationDisabled
	firstParty, spiffe, customProfile := fullClient(), fullClient(), fullServiceProvider()
	firstParty.FirstParty = true
	spiffe.TokenEndpointAuthMethod = oauthdomain.AuthMethodSpiffeJwt
	federated := fullClient()
	federated.TokenEndpointAuthMethod = oauthdomain.AuthMethodFederatedJwt
	metadataDocument := fullClient()
	metadataDocument.MetadataDocument = true
	entitlementClient := fullClient()
	entitlementClient.McpEntitlementResourceIDs = []string{"mcp-resource"}
	customProfile.IDPProfileID = "custom"
	identifierRP := fullRelyingParty()
	identifierRP.UsernameTokenIdentifier = &wsfeddomain.UsernameTokenIdentifier{AttributeKey: "ad_upn", ConnectorID: "directory"}

	manifest, report := ExportConfiguration(ConfigurationSnapshot{
		Source: ConfigurationSource{TenantID: "tenant-a", Realm: "acme"},
		Applications: []ApplicationSnapshot{
			{Application: active("b-wsfed", wsfed), RelyingParty: fullRelyingParty()},
			{Application: weblink},
			{Application: active("a-saml", saml), ServiceProvider: fullServiceProvider()},
			{Application: disabled},
			{Application: active("e-m365", wsfed), Microsoft365: true},
			{Application: active("f-custom-idp", saml), ServiceProvider: customProfile},
			{Application: active("f-identifier", wsfed), RelyingParty: identifierRP},
			{Application: active("g-spiffe", oidc), Client: spiffe},
			{Application: active("g2-federated", oidc), Client: federated},
			{Application: active("h-missing", oidc)},
			{Application: active("i-first-party", oidc), Client: firstParty},
			{Application: active("j-cimd", oidc), Client: metadataDocument},
			{Application: active("k-entitlements", oidc), Client: entitlementClient},
		},
		UnboundBindings: []string{"wsfed-rp:urn:z", "oauth2-client:dcr"},
	})

	if manifest.Profile != ProfileConfiguration || !reflect.DeepEqual(manifest.Source, &ConfigurationSource{TenantID: "tenant-a", Realm: "acme"}) {
		t.Fatalf("manifest profile/source = %s/%+v", manifest.Profile, manifest.Source)
	}
	var keys []string
	for _, resource := range manifest.Resources {
		keys = append(keys, resource.LogicalKey)
	}
	if want := []string{"application:a-saml", "application:b-wsfed", "application:c-weblink"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("exported keys = %v, want %v", keys, want)
	}
	wantOmissions := []ExportOmission{
		{LogicalKey: "application:c-weblink", Reason: OmissionIconAndCategories},
		{LogicalKey: "application:d-disabled", Reason: OmissionDisabledApplication},
		{LogicalKey: "application:e-m365", Reason: OmissionMicrosoft365},
		{LogicalKey: "application:f-custom-idp", Reason: OmissionCustomIDPProfile},
		{LogicalKey: "application:f-identifier", Reason: OmissionUsernameTokenIdentifier},
		{LogicalKey: "application:g-spiffe", Reason: OmissionSpiffeClient},
		{LogicalKey: "application:g2-federated", Reason: OmissionFederatedClient},
		{LogicalKey: "application:h-missing", Reason: OmissionMissingBinding},
		{LogicalKey: "application:i-first-party", Reason: OmissionFirstPartyClient},
		{LogicalKey: "application:j-cimd", Reason: OmissionMetadataDocument},
		{LogicalKey: "application:k-entitlements", Reason: OmissionMcpEntitlements},
		{LogicalKey: "oauth2-client:dcr", Reason: OmissionUnboundBinding},
		{LogicalKey: "wsfed-rp:urn:z", Reason: OmissionUnboundBinding},
	}
	if report.Applications != 3 || !reflect.DeepEqual(report.Omissions, wantOmissions) {
		t.Fatalf("report = %+v, want 3 applications and %+v", report, wantOmissions)
	}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("exported manifest does not validate: %v", err)
	}
}
