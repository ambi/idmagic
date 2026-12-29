package main

// docs/modules/system/features/startup-configuration.md の REQ-SYSTEM-016 が宣言する、起動時設定の
// 検証に失敗した具体例を Run() の入口から観測する。
//
// 拒否が防いだ効果を読む必要がある。設定を読む関数だけを呼ぶ試験は「集約された
// エラーが返る」までしか言えず、そのエラーが返る前に listener を開き、PostgreSQL へ
// つなぎ、seed を当てた実装を落とせない。ここで観測するのは、到達しなかった先である。
//
// DATABASE_URL が閉じたポートを指しているのが観測の仕掛けである。検証より先に Assemble
// へ進む実装は接続を試み、返るのは接続の失敗になる。返ったエラーが設定の読み込みであり、
// 不正なキーを名指していることが、接続を始めていないことの証拠になる。

import (
	"net"
	"path/filepath"
	"strings"
	"testing"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"

	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
)

//spec:covers REQ-AUTHENTICATION-042: 起動入口が指定された Kerberos の信頼ファイルを読み、無効な信頼を無視して API を公開しない。
func TestRunRefusesInvalidKerberosTrustBeforeListening(t *testing.T) {
	setUpRefusedStartup(t)
	t.Setenv("NEGOTIATE_CONFIG_FILE", filepath.Join(t.TempDir(), "missing-negotiate.json"))
	err := Run()
	if err == nil || !strings.Contains(err.Error(), "configure Kerberos authentication") {
		t.Fatalf("startup error=%v, want Kerberos trust refusal before listen", err)
	}
}

//spec:covers REQ-AUTHENTICATION-055: 起動入口が指定された IP の情報のファイルを読み、開けないファイルをすべて示して API を公開しない。
func TestRunRefusesUnreadableIPIntelligenceBeforeListening(t *testing.T) {
	setUpRefusedStartup(t)
	database, torExits := filepath.Join(t.TempDir(), "missing.mmdb"), filepath.Join(t.TempDir(), "missing-exits.txt")
	t.Setenv("IP_INTELLIGENCE_DATABASES", database)
	t.Setenv("TOR_EXIT_LIST_FILE", torExits)
	err := Run()
	if err == nil || !strings.Contains(err.Error(), "configure IP intelligence") ||
		!strings.Contains(err.Error(), database) || !strings.Contains(err.Error(), torExits) {
		t.Fatalf("startup error=%v, want a refusal naming both files before listen", err)
	}
}

// setUpRefusedStartup は、テスト用のデータベースで起動する設定を環境変数に置く。待ち受けのポートは
// 占有しておくので、拒否すべき設定を無視して先へ進む実装では、bind の失敗を観測する。
func setUpRefusedStartup(t *testing.T) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	t.Setenv("ADDR", listener.Addr().String())
	t.Setenv("DATABASE_URL", pgtest.NewDatabase(t).Config().ConnString())
	t.Setenv("KEY_PROVIDER", "local")
	for key, value := range cleartexttest.StaticEnv(t) {
		t.Setenv(key, value)
	}
	t.Setenv("OBSERVABILITY", "noop")
	t.Setenv("AUTHZEN", "local")
	t.Setenv("EMAIL_SENDER", "console")
	t.Setenv("ISSUER", "https://sso.example.com")
}

// freeLoopbackAddr は誰も待ち受けていない loopback のアドレスを返す。確保した listener は
// すぐ閉じるので、このアドレスは「開いていない」状態から始まる。
func freeLoopbackAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve a loopback port: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("release the reserved port: %v", err)
	}
	return addr
}

//spec:covers EX-SYSTEM-016-02, EX-SYSTEM-016-03, EX-SYSTEM-016-04: 必須値の欠落・範囲外の値・矛盾する組み合わせを該当キーつきの集約エラーで返し、リスナーの待ち受けも永続化依存への接続も seed の適用も始めずに終了すること。
func TestRunRefusesInvalidStartupConfigurationBeforeAnySideEffect(t *testing.T) {
	addr := freeLoopbackAddr(t)
	t.Setenv("ADDR", addr)
	// 矛盾する組み合わせ (016-04): Vault を選んで接続先を与えない。
	t.Setenv("KEY_PROVIDER", "vault")
	t.Setenv("VAULT_ADDR", "")
	t.Setenv("VAULT_TOKEN", "")
	// 必須値の欠落 (016-02): DSN を空にする。
	t.Setenv("DATABASE_URL", "")
	// 必須値の欠落 (016-02): SMTP を選んで host と from を与えない。
	t.Setenv("EMAIL_SENDER", "smtp")
	t.Setenv("SMTP_HOST", "")
	t.Setenv("SMTP_FROM", "")
	// 不正な値 (016-03): IPv4 のプレフィックス長の上限を超える CIDR。
	t.Setenv("TRUSTED_PROXY_CIDRS", "192.0.2.0/33")

	err := Run()
	if err == nil {
		t.Fatal("Run() accepted an invalid startup configuration")
	}
	// Assemble へ進んでいれば、返るのは接続の失敗であって設定の読み込みではない。
	if !strings.Contains(err.Error(), "load startup configuration") {
		t.Fatalf("Run() error = %v, want the startup configuration to be refused before assembly", err)
	}
	for _, key := range []string{"DATABASE_URL", "VAULT_ADDR", "SMTP_HOST", "SMTP_FROM", "TRUSTED_PROXY_CIDRS"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("Run() error = %v, want it to name %s", err, key)
		}
	}

	// listener を開いていない。開いてから検証する実装は、返り値で誤りを報告しながら
	// ポートを掴んだままになる。
	conn, dialErr := net.Dial("tcp", addr)
	if dialErr == nil {
		_ = conn.Close()
		t.Fatalf("something is listening on %s although startup was refused", addr)
	}
}
