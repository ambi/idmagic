package testing_postgres

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// holdEnv は、強制終了の相手になる利用者として、このテストバイナリを起動する。
// 利用者は、作業ディレクトリを共有の置き場所にする。
const holdEnv = "IDMAGIC_PGTEST_HOLD"

const testLinger = 300 * time.Millisecond

func TestMain(m *testing.M) {
	if os.Getenv(holdEnv) != "" && os.Getenv(superviseEnv) == "" {
		if _, err := openSharedDatabase(context.Background(), ".", testLinger); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Println("ready")
		select {}
	}
	os.Exit(Main(m))
}

// sharedFixture は、ほかのパッケージが使うサーバーと混ざらない置き場所を返す。
func sharedFixture(t *testing.T) string {
	t.Helper()
	Require(t)
	t.Setenv("TMPDIR", t.TempDir())
	dir := filepath.Join(os.TempDir(), "shared")
	t.Cleanup(func() { waitStopped(t, dir) })
	return dir
}

func openForTest(t *testing.T, dir string) *sharedDatabase {
	t.Helper()
	db, err := openSharedDatabase(t.Context(), dir, testLinger)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// waitStopped は、管理プロセスが終わり、サーバーの作業ディレクトリが消えるまで待つ。
func waitStopped(t *testing.T, dir string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	lock, err := waitLock(ctx, filepath.Join(dir, serverLockFile), syscall.LOCK_EX)
	if err != nil {
		t.Errorf("supervisor is still running: %v", err)
		return
	}
	_ = lock.Close()
	left, err := filepath.Glob(filepath.Join(filepath.Dir(dir), runtimeDirPattern))
	if err != nil || len(left) != 0 {
		t.Errorf("runtime directories left = %v, %v; want none", left, err)
	}
}

func TestSharedDatabasesAreIsolated(t *testing.T) {
	dir := sharedFixture(t)
	first, second := openForTest(t, dir), openForTest(t, dir)
	defer first.release()
	defer second.release()
	one, err := connect(t.Context(), first.dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer one.Close()
	two, err := connect(t.Context(), second.dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer two.Close()
	if one.Config().ConnConfig.Port != two.Config().ConnConfig.Port {
		t.Fatal("databases are not on the same server")
	}
	if _, err := one.Exec(t.Context(), "CREATE TABLE only_in_first (id INT)"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		table string
		want  bool
	}{{"tenants", true}, {"only_in_first", false}} {
		var exists bool
		if err := two.QueryRow(t.Context(), "SELECT to_regclass($1) IS NOT NULL", tc.table).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists != tc.want {
			t.Errorf("%s exists in the second database = %v, want %v", tc.table, exists, tc.want)
		}
	}
}

func TestSharedServerStopsAfterUserIsKilled(t *testing.T) {
	dir := sharedFixture(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	holder := exec.CommandContext(t.Context(), executable)
	holder.Dir = dir
	holder.Env = append(os.Environ(), holdEnv+"=1")
	output, err := holder.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(output).ReadString('\n')
	if line != "ready\n" {
		t.Fatalf("holder = %q, want ready", line)
	}
	// 利用者が生きている間は、猶予を過ぎても止まらない。
	time.Sleep(3 * testLinger)
	if lock, err := tryLock(filepath.Join(dir, serverLockFile), syscall.LOCK_EX); !errors.Is(err, errLockHeld) {
		if err == nil {
			_ = lock.Close()
		}
		t.Fatalf("supervisor stopped while a user is alive: %v", err)
	}
	if err := holder.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = holder.Wait()
	waitStopped(t, dir)
}

func TestSharedServerRestartsAfterStop(t *testing.T) {
	dir := sharedFixture(t)
	openForTest(t, dir).release()
	waitStopped(t, dir)
	db := openForTest(t, dir)
	defer db.release()
	pool, err := connect(t.Context(), db.dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pool.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseDropsDatabase(t *testing.T) {
	dir := sharedFixture(t)
	released, kept := openForTest(t, dir), openForTest(t, dir)
	defer kept.release()
	released.release()
	pool, err := connect(t.Context(), kept.dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var clones int
	var size string
	if err := pool.QueryRow(t.Context(), `SELECT count(*), pg_size_pretty(sum(pg_database_size(oid)))
		FROM pg_database WHERE datname LIKE 'pgtest%'`).Scan(&clones, &size); err != nil {
		t.Fatal(err)
	}
	t.Logf("clones = %d (%s)", clones, size)
	if clones != 1 {
		t.Errorf("clones after release = %d, want only the one in use", clones)
	}
}
