package cli

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"slices"

	mcpgatewaydomain "github.com/ambi/idmagic/backend/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/backend/upstreamoauth/selfhost"
)

const maxTenants = 100

// fileManagement は、上流と規則を自身の DB で管理する構成である (REQ-MCPGATEWAY-027)。
type fileManagement struct {
	PublicURL       string                  `yaml:"public_url"`
	DatabaseURLFile string                  `yaml:"database_url_file"`
	KeysetFile      string                  `yaml:"keyset_file"`
	OpenBao         *selfhost.OpenBaoConfig `yaml:"openbao"`
	Tenants         []fileTenant            `yaml:"tenants"`
}

type fileTenant struct {
	Name                  string                `yaml:"name"`
	IdMagic               *fileIdMagic          `yaml:"idmagic"`
	IdentityProvider      *fileIdentityProvider `yaml:"identity_provider"`
	DownstreamDPoPKeyFile string                `yaml:"downstream_dpop_key_file"`
	PrivateNetworks       []string              `yaml:"private_networks"`
	Login                 fileLogin             `yaml:"login"`
}

type fileLogin struct {
	ClientID         string    `yaml:"client_id"`
	ClientSecretFile string    `yaml:"client_secret_file"`
	Scopes           *[]string `yaml:"scopes"`
	SigningAlgorithm string    `yaml:"signing_algorithm"`
	SubjectClaim     string    `yaml:"subject_claim"`
	AdminClaim       string    `yaml:"admin_claim"`
	AdminValues      []string  `yaml:"admin_values"`
}

// ManagementConfig は検証済みの管理の構成である。
type ManagementConfig struct {
	PublicURL *url.URL
	Store     selfhost.StoreConfig
	Tenants   []TenantConfig
}

// TenantConfig は検証済みの一つのテナントである。
type TenantConfig struct {
	Identity
	Name                  string
	DownstreamDPoPKeyFile string
	PrivateNetworks       []netip.Prefix
	Login                 LoginConfig
}

// LoginConfig は管理画面と接続画面の OIDC のクライアントである。
type LoginConfig struct {
	ClientID, ClientSecret, SigningAlgorithm, SubjectClaim, AdminClaim string
	Scopes, AdminValues                                                []string
}

func (m fileManagement) load() (*ManagementConfig, error) {
	public, err := absoluteURL("management.public_url", m.PublicURL, "https")
	if err != nil {
		return nil, err
	}
	if public.Path != "" {
		return nil, errors.New("management.public_url must be an HTTPS origin without a path")
	}
	if m.DatabaseURLFile == "" || (m.KeysetFile == "") == (m.OpenBao == nil) {
		return nil, errors.New("management requires database_url_file and exactly one of keyset_file or openbao")
	}
	if len(m.Tenants) == 0 || len(m.Tenants) > maxTenants {
		return nil, fmt.Errorf("management.tenants must have 1 to %d entries", maxTenants)
	}
	config := &ManagementConfig{PublicURL: public, Store: selfhost.StoreConfig{DatabaseURLFile: m.DatabaseURLFile, KeysetFile: m.KeysetFile, OpenBao: m.OpenBao}}
	for i, file := range m.Tenants {
		tenant, err := file.load()
		if err != nil {
			return nil, fmt.Errorf("management.tenants[%d]: %w", i, err)
		}
		if slices.ContainsFunc(config.Tenants, func(other TenantConfig) bool { return other.Name == tenant.Name }) {
			return nil, fmt.Errorf("management.tenants[%d]: name %q is already used", i, tenant.Name)
		}
		config.Tenants = append(config.Tenants, tenant)
	}
	return config, nil
}

func (t fileTenant) load() (TenantConfig, error) {
	tenant := TenantConfig{Name: t.Name, DownstreamDPoPKeyFile: t.DownstreamDPoPKeyFile}
	if !mcpgatewaydomain.ValidPublicName(t.Name) {
		return tenant, errors.New("name must be 1 to 63 lowercase letters, digits or hyphens, and start and end with a letter or digit")
	}
	var err error
	if tenant.Identity, err = loadIdentity(t.IdMagic, t.IdentityProvider); err != nil {
		return tenant, err
	}
	if t.DownstreamDPoPKeyFile != "" {
		if tenant.RealmURL == "" || tenant.ClientID == "" {
			return tenant, errors.New("downstream_dpop_key_file requires idmagic.client_id")
		}
		if _, err := readP256Key(t.DownstreamDPoPKeyFile); err != nil {
			return tenant, errors.New("downstream_dpop_key_file must hold a P-256 private key")
		}
	}
	for i, network := range t.PrivateNetworks {
		prefix, err := netip.ParsePrefix(network)
		if err != nil || prefix.Masked() != prefix || prefix.Addr().Is4In6() {
			return tenant, fmt.Errorf("private_networks[%d] must be a CIDR range without host bits", i)
		}
		tenant.PrivateNetworks = append(tenant.PrivateNetworks, prefix)
	}
	tenant.Login, err = t.Login.load()
	return tenant, err
}

func (l fileLogin) load() (LoginConfig, error) {
	login := LoginConfig{
		ClientID: l.ClientID, SigningAlgorithm: l.SigningAlgorithm, SubjectClaim: l.SubjectClaim,
		AdminClaim: l.AdminClaim, AdminValues: l.AdminValues, Scopes: []string{"openid"},
	}
	if login.ClientID == "" {
		return login, errors.New("login.client_id is required")
	}
	if login.AdminClaim == "" || len(login.AdminValues) == 0 || slices.Contains(login.AdminValues, "") {
		return login, errors.New("login.admin_claim and login.admin_values are required")
	}
	if l.Scopes != nil {
		login.Scopes = *l.Scopes
	}
	if !slices.Contains(login.Scopes, "openid") {
		return login, errors.New("login.scopes must include openid")
	}
	switch login.SigningAlgorithm {
	case "":
		login.SigningAlgorithm = "RS256"
	case "RS256", "PS256", "ES256":
	default:
		return login, errors.New("login.signing_algorithm must be RS256, PS256 or ES256")
	}
	if login.SubjectClaim == "" {
		login.SubjectClaim = "sub"
	}
	var err error
	login.ClientSecret, err = readSecret("login.client_secret_file", l.ClientSecretFile)
	return login, err
}
