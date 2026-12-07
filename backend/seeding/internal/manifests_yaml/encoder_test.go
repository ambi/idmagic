package manifests_yaml

import (
	"bytes"
	"path/filepath"
	"reflect"
	"testing"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	claimdomain "github.com/ambi/idmagic/backend/claimmapping/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	samldomain "github.com/ambi/idmagic/backend/saml/domain"
	seedingdomain "github.com/ambi/idmagic/backend/seeding/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
)

func exportedManifest() seedingdomain.Manifest {
	name := "Tom & Jerry * Portal"
	policy := seedingdomain.ClaimPolicySeed{
		NameID: seedingdomain.NameIDSeed{Format: "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent", SourceAttribute: "user_id"},
		Rules:  []seedingdomain.ClaimRuleSeed{{ClaimType: "email", Source: claimdomain.ClaimSourceUserAttribute, SourceKey: "email", Required: true}},
	}
	return seedingdomain.Manifest{
		SchemaVersion: seedingdomain.CurrentManifestSchemaVersion, Profile: seedingdomain.ProfileConfiguration,
		Source: &seedingdomain.ConfigurationSource{TenantID: "tenant-a", Realm: "acme"},
		Resources: []seedingdomain.Resource{
			{
				Kind: seedingdomain.ResourceKindApplication, LogicalKey: seedingdomain.ApplicationLogicalKey("app-oidc"),
				Application: &seedingdomain.ApplicationSeed{ID: "app-oidc", Name: name, Kind: appdomain.ApplicationFederated, OIDC: &seedingdomain.OIDCClientSeed{
					ClientID: "client-1", ClientName: &name, ClientType: spec.ClientConfidential,
					RedirectURIs: []string{"https://portal.example/cb?a=1&b=2"}, PostLogoutRedirectURIs: []string{},
					GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode}, ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode},
					TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic, Scope: "openid",
					JWKS:        map[string]any{"keys": []any{map[string]any{"kty": "RSA", "n": "abc", "e": "AQAB"}}},
					ClaimPolicy: &policy,
				}},
				Secrets: map[string]seedingdomain.SecretReference{seedingdomain.ClientSecretName: {Provider: seedingdomain.SecretProviderFile, Locator: "clients/client-1", Version: "v1"}},
			},
			{
				Kind: seedingdomain.ResourceKindApplication, LogicalKey: seedingdomain.ApplicationLogicalKey("app-saml"),
				Application: &seedingdomain.ApplicationSeed{ID: "app-saml", Name: "SP", Kind: appdomain.ApplicationFederated, SAML: &seedingdomain.SAMLServiceProviderSeed{
					EntityID: "urn:sp", IDPProfileID: samldomain.DefaultIDPProfileID, ACSURLs: []string{"https://sp.example/acs"}, ClaimPolicy: policy, SignAssertion: true,
					AuthnRequestSigningCertificatePEM: "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n",
				}},
			},
		},
	}
}

//spec:covers REQ-SEEDING-014: 書き出したマニフェストを同じバイト列にし、読み込むと同じマニフェストに戻す。
func TestEncodeRoundTripsThroughLoadDeterministically(t *testing.T) {
	manifest := exportedManifest()
	first, err := Encode(manifest)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Encode(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("Encode is not deterministic:\n%s\n---\n%s", first, second)
	}
	path := filepath.Join(t.TempDir(), "configuration.yaml")
	mustWrite(t, path, string(first))
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load(encoded) error = %v\n%s", err, first)
	}
	if !reflect.DeepEqual(loaded, manifest) {
		t.Fatalf("loaded manifest = %#v, want %#v", loaded, manifest)
	}
}
