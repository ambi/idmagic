package domain

import (
	"cmp"
	"slices"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	samldomain "github.com/ambi/idmagic/backend/saml/domain"
	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"
)

// 書き出さない構成の理由 (REQ-SEEDING-015)。
const (
	OmissionDisabledApplication     = "disabled applications are created as active by the configuration seed"
	OmissionMicrosoft365            = "Microsoft 365 applications use a dedicated registration"
	OmissionCustomIDPProfile        = "SAML IdP profiles other than the default are not exported"
	OmissionUsernameTokenIdentifier = "WS-Federation alternative sign-in names depend on directory connectors and attribute schemas that are not exported"
	OmissionSpiffeClient            = "spiffe_jwt clients depend on WorkloadIdentity trust and bindings that are not exported"
	OmissionFederatedClient         = "federated_jwt clients depend on WorkloadIdentity trust and bindings that are not exported"
	OmissionMissingBinding          = "the protocol binding of the application was not found"
	OmissionFirstPartyClient        = "first-party clients are created by the bootstrap profile"
	OmissionMetadataDocument        = "client ID metadata document allowances are not part of the configuration manifest"
	OmissionMcpEntitlements         = "MCP entitlement claims depend on resource server registrations that are not exported"
	OmissionIconAndCategories       = "application icons and categories are not exported"
	OmissionUnboundBinding          = "protocol bindings that do not belong to an application are not exported"
	clientSecretLocatorDirectory    = "clients/"
	clientSecretInitialVersion      = "v1"
)

// ConfigurationSnapshot は書き出し元のテナントから読んだ構成である。
type ConfigurationSnapshot struct {
	Source       ConfigurationSource
	Applications []ApplicationSnapshot
	// UnboundBindings は Application に属さない連携先の論理キーである。
	UnboundBindings []string
}

// ApplicationSnapshot は一つの Application と、その連携先の保存済みの値である。
// 連携先が見つからなければ、どの連携先のフィールドも nil のままにする。
type ApplicationSnapshot struct {
	Application     *appdomain.Application
	Client          *oauthdomain.OAuth2Client
	ServiceProvider *samldomain.SamlServiceProvider
	RelyingParty    *wsfeddomain.WsFedRelyingParty
	Microsoft365    bool
}

type ExportOmission struct {
	LogicalKey string `json:"logical_key"`
	Reason     string `json:"reason"`
}

// ExportReport は書き出しの報告である。シークレットを含まない。
type ExportReport struct {
	Applications int              `json:"applications"`
	Omissions    []ExportOmission `json:"omissions"`
}

// ExportConfiguration は構成を構成マニフェストにする。同じ構成から同じマニフェストを作る (REQ-SEEDING-014)。
func ExportConfiguration(snapshot ConfigurationSnapshot) (Manifest, ExportReport) {
	source := snapshot.Source
	manifest := Manifest{SchemaVersion: CurrentManifestSchemaVersion, Profile: ProfileConfiguration, Source: &source}
	report := ExportReport{Omissions: []ExportOmission{}}
	applications := slices.Clone(snapshot.Applications)
	slices.SortFunc(applications, func(a, b ApplicationSnapshot) int { return cmp.Compare(a.Application.ID, b.Application.ID) })
	for _, current := range applications {
		key := ApplicationLogicalKey(current.Application.ID)
		resource, reason := exportApplication(current)
		if reason != "" {
			report.Omissions = append(report.Omissions, ExportOmission{LogicalKey: key, Reason: reason})
			continue
		}
		if current.Application.IconURL != "" || current.Application.IconObjectKey != "" || len(current.Application.CategoryIDs) != 0 {
			report.Omissions = append(report.Omissions, ExportOmission{LogicalKey: key, Reason: OmissionIconAndCategories})
		}
		manifest.Resources = append(manifest.Resources, resource)
		report.Applications++
	}
	unbound := slices.Clone(snapshot.UnboundBindings)
	slices.Sort(unbound)
	for _, key := range unbound {
		report.Omissions = append(report.Omissions, ExportOmission{LogicalKey: key, Reason: OmissionUnboundBinding})
	}
	return manifest, report
}

// exportApplication は一つの要素を作るか、書き出さない理由を返す。
func exportApplication(current ApplicationSnapshot) (Resource, string) {
	app := current.Application
	if current.Microsoft365 {
		return Resource{}, OmissionMicrosoft365
	}
	if app.Status != appdomain.ApplicationActive {
		return Resource{}, OmissionDisabledApplication
	}
	seed := ApplicationSeed{ID: app.ID, Name: app.Name, Kind: app.Kind, LaunchURL: app.LaunchURL}
	resource := Resource{Kind: ResourceKindApplication, LogicalKey: ApplicationLogicalKey(app.ID), Application: &seed}
	switch {
	case app.Protocol == nil:
	case app.Protocol.Type == appdomain.ApplicationProtocolOIDC && current.Client != nil:
		switch {
		case current.Client.FirstParty:
			return Resource{}, OmissionFirstPartyClient
		case current.Client.MetadataDocument:
			return Resource{}, OmissionMetadataDocument
		case len(current.Client.McpEntitlementResourceIDs) != 0:
			return Resource{}, OmissionMcpEntitlements
		case current.Client.TokenEndpointAuthMethod == oauthdomain.AuthMethodSpiffeJwt:
			return Resource{}, OmissionSpiffeClient
		case current.Client.TokenEndpointAuthMethod == oauthdomain.AuthMethodFederatedJwt:
			return Resource{}, OmissionFederatedClient
		}
		client := OIDCClientSeedFrom(current.Client)
		seed.OIDC = &client
		if UsesClientSecret(client.TokenEndpointAuthMethod) {
			resource.Secrets = map[string]SecretReference{ClientSecretName: {
				Provider: SecretProviderFile, Locator: clientSecretLocatorDirectory + client.ClientID, Version: clientSecretInitialVersion,
			}}
		}
	case app.Protocol.Type == appdomain.ApplicationProtocolSAML && current.ServiceProvider != nil:
		if current.ServiceProvider.IDPProfileID != samldomain.DefaultIDPProfileID {
			return Resource{}, OmissionCustomIDPProfile
		}
		sp := SAMLServiceProviderSeedFrom(current.ServiceProvider)
		seed.SAML = &sp
	case app.Protocol.Type == appdomain.ApplicationProtocolWsFed && current.RelyingParty != nil:
		if current.RelyingParty.UsernameTokenIdentifier != nil {
			return Resource{}, OmissionUsernameTokenIdentifier
		}
		rp := WsFedRelyingPartySeedFrom(current.RelyingParty)
		seed.WsFed = &rp
	default:
		return Resource{}, OmissionMissingBinding
	}
	return resource, ""
}
