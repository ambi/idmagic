package bootstrap

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestDeclaredFieldDescriptionUsesGoParser(t *testing.T) {
	t.Parallel()
	field := mustDescribeConfigField(func(l *ConfigLoader) {
		l.PositiveDuration("TTL", mustConfigDuration("1500ms"))
	}, "")
	if field.Type != fieldTypeDuration || field.Default != "1.5s" || field.Constraint != "> 0" {
		t.Fatalf("duration description = %+v", field)
	}
	field = mustDescribeConfigField(func(l *ConfigLoader) {
		l.RequiredEnumFold("MODE", "static", "remote")
	}, "static")
	if !field.Required || field.Default != "" || !slices.Equal(field.Allowed, []string{"static", "remote"}) {
		t.Fatalf("required enum description = %+v", field)
	}
	field = mustDescribeConfigField(func(l *ConfigLoader) { l.Secret("TOKEN") }, "")
	if !field.Secret || field.Default != "" {
		t.Fatalf("secret description = %+v", field)
	}
}

func TestDeclaredFieldDescriptionRejectsInvalidDefaults(t *testing.T) {
	t.Parallel()
	for _, read := range []func(*ConfigLoader){
		func(l *ConfigLoader) { l.PositiveInt("COUNT", 0) },
		func(l *ConfigLoader) { l.Enum("MODE", "unknown", "local", "remote") },
		func(l *ConfigLoader) { l.PositiveDuration("TTL", mustConfigDuration("invalid")) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("invalid declaration did not fail")
				}
			}()
			mustDescribeConfigField(read, "")
		}()
	}
}

func TestDeclaredConfigurationMatchesLoadedMetadata(t *testing.T) {
	t.Parallel()
	for _, section := range configReferenceSections {
		t.Run(section.Title, func(t *testing.T) {
			t.Parallel()
			loader := NewConfigLoader(stubEnv(nil))
			loadReferenceSection(t, section.Title, loader)
			loaded := map[string]ConfigField{}
			for _, field := range loader.Fields() {
				loaded[field.Key] = field
			}
			if section.Fields == nil || len(loaded) != len(section.Fields) {
				t.Fatalf("loaded %d fields, declared %d", len(loaded), len(section.Fields))
			}
			for _, field := range section.Fields {
				actual, ok := loaded[field.Key]
				if !ok {
					t.Errorf("declared field %s was not loaded", field.Key)
					continue
				}
				fallback := field.Default
				if key, found := strings.CutPrefix(fallback, "参照: "); found {
					fallback = loaded[key].Default
				}
				if field.Type != actual.Type || fallback != actual.Default || field.Secret != actual.Secret ||
					field.Required != actual.Required || field.RequiredWhen != actual.RequiredWhen ||
					field.Constraint != actual.Constraint || !slices.Equal(field.Allowed, actual.Allowed) {
					t.Errorf("%s metadata: declared %+v, loaded %+v", field.Key, field, actual)
				}
			}
		})
	}
}

func TestProductionSeedRedirectURIsValidatedBeforeInitialization(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		profile     string
		environment string
		uris        string
		wantError   bool
	}{
		{name: "missing", profile: "bootstrap", environment: "production", wantError: true},
		{name: "whitespace", profile: "bootstrap", environment: "production", uris: " , \t, ", wantError: true},
		{name: "configured", profile: "bootstrap", environment: "production", uris: "https://console.example.com/callback"},
		{name: "development bootstrap", profile: "bootstrap", environment: "development"},
		{name: "production without seed", environment: "production"},
		{name: "development profile", profile: "development", environment: "development"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			loader := NewConfigLoader(stubEnv(map[string]string{
				"SEED_PROFILE":                   tc.profile,
				"SEED_ENVIRONMENT":               tc.environment,
				"SEED_FIRST_PARTY_REDIRECT_URIS": tc.uris,
			}))
			LoadSeedConfig(loader)
			err := loader.Err()
			if !tc.wantError {
				if err != nil {
					t.Fatalf("configuration loading: %v", err)
				}
				return
			}
			var fields ConfigErrors
			if !errors.As(err, &fields) || !slices.ContainsFunc(fields, func(field ConfigError) bool {
				return field.Key == "SEED_FIRST_PARTY_REDIRECT_URIS"
			}) {
				t.Fatalf("configuration loading = %v, want a SEED_FIRST_PARTY_REDIRECT_URIS error", err)
			}
		})
	}
}
