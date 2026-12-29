package bootstrap

import (
	"maps"
	"strings"
	"testing"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"

	emailConsole "github.com/ambi/idmagic/idmagic/shared/notification/email_console"
	emailSMTP "github.com/ambi/idmagic/idmagic/shared/notification/email_smtp"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
)

func loadSharedConfigOrFatal(t *testing.T, env map[string]string) SharedConfig {
	t.Helper()
	l := NewConfigLoader(stubEnv(withDataMasterKeyset(t, withRequiredSettings(env))))
	cfg := LoadSharedConfig(l)
	if err := l.Err(); err != nil {
		t.Fatalf("LoadSharedConfig: %v", err)
	}
	return cfg
}

func TestResolveEmailSenderDefaultsToConsole(t *testing.T) {
	t.Parallel()
	cfg := loadSharedConfigOrFatal(t, map[string]string{})
	sender := ResolveEmailSender(cfg)
	if _, ok := sender.(emailConsole.ConsoleEmailSender); !ok {
		t.Fatalf("default sender = %T, want ConsoleEmailSender", sender)
	}
}

func TestLoadSharedConfigSMTPRequiresHostAndFrom(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"missing host", map[string]string{"EMAIL_SENDER": "smtp", "SMTP_FROM": "a@b"}, "SMTP_HOST"},
		{"missing from", map[string]string{"EMAIL_SENDER": "smtp", "SMTP_HOST": "h"}, "SMTP_FROM"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := NewConfigLoader(stubEnv(tc.env))
			LoadSharedConfig(l)
			err := l.Err()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err=%v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestResolveEmailSenderSMTPBuildsAdapter(t *testing.T) {
	t.Parallel()
	cfg := loadSharedConfigOrFatal(t, map[string]string{
		"EMAIL_SENDER":  "smtp",
		"SMTP_HOST":     "smtp.example.com",
		"SMTP_FROM":     "noreply@example.com",
		"SMTP_USERNAME": "apikey",
		"SMTP_PASSWORD": "s3cret",
	})
	sender := ResolveEmailSender(cfg)
	if _, ok := sender.(*emailSMTP.SMTPEmailSender); !ok {
		t.Fatalf("smtp sender = %T, want *SMTPEmailSender", sender)
	}
}

func TestLoadSharedConfigRejectsUnknownEmailSender(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{"EMAIL_SENDER": "carrier-pigeon"}))
	LoadSharedConfig(l)
	err := l.Err()
	if err == nil || !strings.Contains(err.Error(), "EMAIL_SENDER") {
		t.Fatalf("err=%v, want unsupported EMAIL_SENDER error", err)
	}
}

func TestLoadSharedConfigSMTPPortDefaultsPerMode(t *testing.T) {
	t.Parallel()
	cases := []struct {
		mode emailSMTP.SMTPTLSMode
		want int
	}{
		{emailSMTP.SMTPTLSSTARTTLS, 587},
		{emailSMTP.SMTPTLSImplicit, 465},
		{emailSMTP.SMTPTLSNone, 25},
	}
	for _, tc := range cases {
		cfg := loadSharedConfigOrFatal(t, map[string]string{
			"EMAIL_SENDER": "smtp", "SMTP_HOST": "h", "SMTP_FROM": "a@b", "SMTP_TLS": string(tc.mode),
		})
		if cfg.SMTPPort != tc.want {
			t.Errorf("mode=%s port=%d, want %d", tc.mode, cfg.SMTPPort, tc.want)
		}
	}

	cfg := loadSharedConfigOrFatal(t, map[string]string{
		"EMAIL_SENDER": "smtp", "SMTP_HOST": "h", "SMTP_FROM": "a@b", "SMTP_PORT": "2525",
	})
	if cfg.SMTPPort != 2525 {
		t.Errorf("explicit port override = %d, want 2525", cfg.SMTPPort)
	}
}

func TestLoadSharedConfigRejectsMalformedSMTPPort(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{
		"EMAIL_SENDER": "smtp", "SMTP_HOST": "h", "SMTP_FROM": "a@b", "SMTP_PORT": "not-a-port",
	}))
	LoadSharedConfig(l)
	err := l.Err()
	if err == nil || !strings.Contains(err.Error(), "SMTP_PORT") {
		t.Fatalf("err=%v, want malformed SMTP_PORT error", err)
	}
}

// withDataMasterKeyset は、DATA_KEY_PROVIDER を書いていない env に、新しい鍵セットを読む
// DATA_KEY_PROVIDER=static を足した写しを返す。DATA_KEY_PROVIDER は常に必須なので
// (REQ-DATAKEYS-011)、マスター鍵を主題にしないテストはこれで起動できる設定にする。
func withDataMasterKeyset(tb testing.TB, env map[string]string) map[string]string {
	tb.Helper()
	if _, ok := env["DATA_KEY_PROVIDER"]; ok {
		return env
	}
	out := maps.Clone(env)
	if out == nil {
		out = map[string]string{}
	}
	maps.Copy(out, cleartexttest.StaticEnv(tb))
	return out
}

func stubEnv(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

// assembleForTest は、テストごとに新しい PostgreSQL のデータベースで本番と同じ構成を組み立て、
// パスワードのハッシュだけを安いコストにする。本番のコストで保存することは
// TestProductionBootstrapCreatesAdminWithoutOverwriting が確かめる。
func assembleForTest(tb testing.TB) (*Dependencies, error) {
	tb.Helper()
	db := pgtest.NewDatabase(tb)
	settings := map[string]string{"DATABASE_URL": db.Config().ConnString(), "KEY_PROVIDER": "local", "ISSUER": "http://idp.test", "DATA_KEY_PROVIDER": "static", "DATA_MASTER_KEYSET_FILE": cleartexttest.KeysetFile(tb)}
	loader := NewConfigLoader(func(key string) string { return settings[key] })
	config := LoadSharedConfig(loader)
	if err := loader.Err(); err != nil {
		return nil, err
	}
	deps, err := Assemble(tb.Context(), config)
	if err != nil {
		return nil, err
	}
	tb.Cleanup(deps.Close)
	deps.Authentication.PasswordHasher = testing_passwords.NewHasher()
	return deps, nil
}

// withRequiredSettings は、接続しないテストのために、常に必須の設定を仮の値で補う。
func withRequiredSettings(env map[string]string) map[string]string {
	out := map[string]string{"DATABASE_URL": "postgres://idmagic@db.internal:5432/idmagic", "KEY_PROVIDER": "local"}
	maps.Copy(out, env)
	return out
}
