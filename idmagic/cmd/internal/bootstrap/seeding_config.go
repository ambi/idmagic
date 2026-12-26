package bootstrap

import seedingdomain "github.com/ambi/idmagic/idmagic/seeding/domain"

// SeedConfig is the explicit seed request read from the environment: the API
// process applies it once at startup, and idmagic-seed uses it as the
// default for its own flags. Parsed once via LoadSeedConfig using the same
// ConfigLoader as LoadSharedConfig, so a seed-only problem is reported
// together with the rest of the startup attempt (REQ-SYSTEM-016).
type SeedConfig struct {
	Environment            string
	Profile                string
	ManifestPath           string
	GeneratorSeed          string
	SecretRoot             string
	FirstPartyRedirectURIs []string
}

// LoadSeedConfig は宣言から生成した読み込みと必須検証を使う。
// プロファイルと環境の組み合わせの許可は domain.Request.Validate が担う。
// 環境名の指定と本番 bootstrap のリダイレクト URI は、依存先を組み立てる前に
// 起動時設定の必須条件として検証する。
func LoadSeedConfig(l *ConfigLoader) SeedConfig {
	values := loadDeclaredSeed(l)
	return SeedConfig{
		Profile:                values.SEED_PROFILE,
		Environment:            values.SEED_ENVIRONMENT,
		ManifestPath:           values.SEED_MANIFEST,
		GeneratorSeed:          values.SEED_GENERATOR_SEED,
		SecretRoot:             values.SEED_SECRET_ROOT,
		FirstPartyRedirectURIs: values.SEED_FIRST_PARTY_REDIRECT_URIS,
	}
}

// Configured reports whether an explicit seed was requested at all.
func (c SeedConfig) Configured() bool { return c.Profile != "" }

// Request converts the configuration into the apply-mode seed request the
// API process runs at startup.
func (c SeedConfig) Request() seedingdomain.Request {
	return seedingdomain.Request{
		Environment:            seedingdomain.Environment(c.Environment),
		Profile:                seedingdomain.Profile(c.Profile),
		Mode:                   seedingdomain.ModeApply,
		ManifestPath:           c.ManifestPath,
		GeneratorSeed:          c.GeneratorSeed,
		FirstPartyRedirectURIs: c.FirstPartyRedirectURIs,
	}
}

func ParseSeedRedirectURIs(value string) []string { return splitAndTrim(value) }
