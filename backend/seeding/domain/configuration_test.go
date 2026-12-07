package domain

import (
	"strings"
	"testing"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	samldomain "github.com/ambi/idmagic/backend/saml/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
)

func configurationRequest(environment Environment) Request {
	return Request{Environment: environment, Profile: ProfileConfiguration, Mode: ModeDryRun, TenantRealm: "acme", ManifestPath: "configuration.yaml"}
}

//spec:covers REQ-SEEDING-007: 本番は bootstrap に加えて configuration を受け付ける。
//spec:covers REQ-SEEDING-011: configuration は realm を指定したときだけ受け付ける。
func TestRequestValidateAcceptsConfigurationWithRealmInEveryEnvironment(t *testing.T) {
	for _, environment := range []Environment{EnvironmentDevelopment, EnvironmentTest, EnvironmentStaging, EnvironmentProduction} {
		if err := configurationRequest(environment).Validate(); err != nil {
			t.Errorf("Validate(configuration in %s) error = %v", environment, err)
		}
	}
}

//spec:covers REQ-SEEDING-002: configuration はマニフェストのパスを省略すると拒否する。
//spec:covers REQ-SEEDING-011: realm の欠落と、configuration 以外での realm の指定を拒否する。
func TestRequestValidateRejectsAmbiguousConfigurationTarget(t *testing.T) {
	withoutRealm := configurationRequest(EnvironmentDevelopment)
	withoutRealm.TenantRealm = " "
	withoutManifest := configurationRequest(EnvironmentDevelopment)
	withoutManifest.ManifestPath = ""
	for name, request := range map[string]Request{
		"configuration without realm":    withoutRealm,
		"configuration without manifest": withoutManifest,
		"bootstrap with realm":           {Environment: EnvironmentDevelopment, Profile: ProfileBootstrap, Mode: ModeDryRun, TenantRealm: "acme"},
		"development with realm":         {Environment: EnvironmentDevelopment, Profile: ProfileDevelopment, Mode: ModeDryRun, TenantRealm: "acme"},
	} {
		if err := request.Validate(); err == nil {
			t.Errorf("%s: Validate succeeded, want error", name)
		}
	}
}

func oidcApplicationResource() Resource {
	return Resource{
		Kind: ResourceKindApplication, LogicalKey: ApplicationLogicalKey("app-1"),
		Application: &ApplicationSeed{ID: "app-1", Name: "Portal", Kind: appdomain.ApplicationFederated, OIDC: &OIDCClientSeed{
			ClientID: "client-1", ClientType: spec.ClientConfidential, TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
		}},
		Secrets: map[string]SecretReference{ClientSecretName: {Provider: SecretProviderFile, Locator: "clients/client-1", Version: "v1"}},
	}
}

func configurationManifest(resources ...Resource) Manifest {
	return Manifest{
		SchemaVersion: CurrentManifestSchemaVersion, Profile: ProfileConfiguration,
		Source: &ConfigurationSource{TenantID: "tenant-a", Realm: "acme"}, Resources: resources,
	}
}

//spec:covers REQ-SEEDING-004: プロファイルが受け付けない要素と、application の要素の形の誤りを拒否する。
//spec:covers REQ-SEEDING-012: シークレットで認証するクライアントだけがクライアントシークレットの参照を持つ。
func TestManifestValidateRejectsElementsTheProfileDoesNotAccept(t *testing.T) {
	if err := configurationManifest(oidcApplicationResource()).Validate(); err != nil {
		t.Fatalf("valid configuration manifest error = %v", err)
	}
	withoutSecret := oidcApplicationResource()
	withoutSecret.Secrets = nil
	publicClient := oidcApplicationResource()
	publicClient.Application.OIDC.TokenEndpointAuthMethod = oauthdomain.AuthMethodNone
	extraSecret := oidcApplicationResource()
	extraSecret.Secrets["other"] = SecretReference{Provider: SecretProviderFile, Locator: "other", Version: "v1"}
	twoBindings := oidcApplicationResource()
	twoBindings.Application.SAML = &SAMLServiceProviderSeed{EntityID: "urn:sp", IDPProfileID: samldomain.DefaultIDPProfileID}
	weblinkWithBinding := oidcApplicationResource()
	weblinkWithBinding.Application.Kind = appdomain.ApplicationWeblink
	customProfile := Resource{Kind: ResourceKindApplication, LogicalKey: "application:sp", Application: &ApplicationSeed{
		ID: "sp", Name: "SP", Kind: appdomain.ApplicationFederated, SAML: &SAMLServiceProviderSeed{EntityID: "urn:sp", IDPProfileID: "custom"},
	}}
	bootstrapWithSource := Manifest{SchemaVersion: CurrentManifestSchemaVersion, Profile: ProfileBootstrap, Source: &ConfigurationSource{TenantID: "tenant-a", Realm: "acme"}}
	developmentWithApplication := Manifest{SchemaVersion: CurrentManifestSchemaVersion, Profile: ProfileDevelopment, Resources: []Resource{oidcApplicationResource()}}
	configurationWithDemo := configurationManifest(Resource{Kind: ResourceKindDevelopmentDemo, LogicalKey: "demo", Demo: &DevelopmentDemoSeed{ClientID: "demo", Users: []DemoUserSeed{{ID: "user"}}}})
	for name, manifest := range map[string]Manifest{
		"secret client without secret":      configurationManifest(withoutSecret),
		"public client with secret":         configurationManifest(publicClient),
		"extra secret":                      configurationManifest(extraSecret),
		"two bindings":                      configurationManifest(twoBindings),
		"weblink with binding":              configurationManifest(weblinkWithBinding),
		"custom saml idp profile":           configurationManifest(customProfile),
		"source outside configuration":      bootstrapWithSource,
		"application outside configuration": developmentWithApplication,
		"demo inside configuration":         configurationWithDemo,
		"source without tenant":             {SchemaVersion: CurrentManifestSchemaVersion, Profile: ProfileConfiguration, Source: &ConfigurationSource{Realm: "acme"}},
	} {
		if err := manifest.Validate(); err == nil {
			t.Errorf("%s: Validate succeeded, want error", name)
		}
	}
}

//spec:covers REQ-SEEDING-005: ステージングと本番の configuration は env のシークレットの提供元を拒否する。
func TestConfigurationManifestRejectsEnvSecretsInProduction(t *testing.T) {
	resource := oidcApplicationResource()
	resource.Secrets[ClientSecretName] = SecretReference{Provider: SecretProviderEnv, Locator: "CLIENT_SECRET", Version: "v1"}
	err := configurationManifest(resource).ValidateForRequest(configurationRequest(EnvironmentProduction))
	if err == nil || !strings.Contains(err.Error(), "not permitted in production") {
		t.Fatalf("ValidateForRequest error = %v, want production provider refusal", err)
	}
}
