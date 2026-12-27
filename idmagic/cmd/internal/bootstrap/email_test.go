package bootstrap

import (
	"maps"
	"strings"
	"testing"

	emailConsole "github.com/ambi/idmagic/idmagic/shared/notification/email_console"
	emailSMTP "github.com/ambi/idmagic/idmagic/shared/notification/email_smtp"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
)

func loadSharedConfigOrFatal(t *testing.T, env map[string]string) SharedConfig {
	t.Helper()
	l := NewConfigLoader(stubEnv(withDataMasterKeyset(t, env)))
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

// memoryTestConfig は、PERSISTENCE=memory で組み立てるテストの共有設定を返す。
// マスター鍵の提供元は常に必須なので、新しい鍵セットを読む static を入れる。
func memoryTestConfig(tb testing.TB) SharedConfig {
	tb.Helper()
	return SharedConfig{DataKeyProvider: "static", DataMasterKeysetFile: cleartexttest.KeysetFile(tb)}
}

// assembleMemoryForTest は、パスワードのハッシュを安いコストで計算するメモリ構成を組み立てる。
// 本番のコストで保存することは TestProductionBootstrapCreatesAdminWithoutOverwriting が確かめる。
func assembleMemoryForTest(tb testing.TB) (*Dependencies, error) {
	tb.Helper()
	deps, err := assembleMemory(memoryTestConfig(tb))
	if err != nil {
		return nil, err
	}
	deps.Authentication.PasswordHasher = testing_passwords.NewHasher()
	return deps, nil
}
