package testing_postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// 共有のサーバーは、並行して動くテストのプロセスのどれにも属さない管理プロセスが持つ。
// 最初に DB を必要としたプロセスが、自分のバイナリを管理プロセスとして起動する。
//
// 利用中かどうかはファイルのロックで数える。ロックはプロセスが強制終了されても OS が外すので、
// 後始末を実行できなかった利用者がサーバーを残し続けることはない。
//
//   - users.lock：利用者が共有で、停止を始めた管理プロセスが排他で持つ。
//   - start.lock：サーバーを探して起動する間、利用者が排他で持つ。
//   - server.lock：管理プロセスが終了するまで排他で持つ。
const (
	usersLockFile  = "users.lock"
	startLockFile  = "start.lock"
	serverLockFile = "server.lock"
	// serverFile は接続先を置く。管理プロセスは、複製できる状態になってから書く。
	serverFile = "server.json"
	// supervisorLogFile は、起動できなかった理由を利用者へ伝える。
	supervisorLogFile = "supervisor.log"

	// superviseEnv は、テストバイナリを管理プロセスとして動かし、停止までの猶予を渡す。
	superviseEnv = "IDMAGIC_PGTEST_SUPERVISE_LINGER"

	templateDatabase = "idmagic_template"

	// defaultLinger は、最後の利用者が去ってからサーバーを止めるまでの時間である。
	// DB を使うパッケージの間に使わないパッケージが続いても、起動し直さないようにする。
	defaultLinger = 10 * time.Second
	pollInterval  = 20 * time.Millisecond
	startLimit    = 2 * time.Minute
)

// sharedParameters は共有のサーバーだけに渡す設定である。
var sharedParameters = map[string]string{
	// 並行して動く全パッケージのプールを合わせた接続数を収める。
	"max_connections": "400",
	// データはサーバーとともに捨てるので、OS の障害には備えず、データベースの複製と削除を速くする。
	// クラッシュ回復を確かめるテストは StartCrashable の専用のサーバーを使う。
	"fsync":            "off",
	"full_page_writes": "off",
}

var errLockHeld = errors.New("lock is held by another process")

var databaseSequence atomic.Uint64

// sharedServer は、管理プロセスが利用者へ公開する接続先である。
type sharedServer struct {
	DSN  string `json:"dsn"`
	Port uint16 `json:"port"`
}

// sharedDatabase は、共有のサーバーに複製した、このプロセス専用のデータベースである。
type sharedDatabase struct {
	adminDSN string
	name     string
	dsn      string
	users    *os.File
}

// release はデータベースを消し、利用者としての印を外す。
// テストを何百回も続けて起動すると、サーバーが止まらないまま複製がたまるので、利用者ごとに消す。
// 強制終了で残った複製は、サーバーのディレクトリとともに消える。
func (d *sharedDatabase) release() {
	defer func() { _ = d.users.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// データベース名は引数にできない。名前は openSharedDatabase が数字だけから作る。
	if err := execAdmin(ctx, d.adminDSN, "DROP DATABASE "+d.name+" WITH (FORCE)"); err != nil {
		fmt.Fprintf(os.Stderr, "pgtest: cannot drop %s: %v\n", d.name, err)
	}
}

// sharedDirectory は、同じスキーマ、PostgreSQL、設定を使うプロセスだけが同じ場所を選ぶように、
// それらから名前を作る。別の worktree のスキーマと混ざらない。
// 名前は、回収が対象にする runtimeDirPattern に一致させない。
func sharedDirectory() (string, error) {
	schema, err := os.ReadFile(schemaPath())
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	sum.Write(fmt.Appendf(nil, "%s\n%v\n", embeddedpostgres.V18, sharedParameters))
	sum.Write(schema)
	return filepath.Join(os.TempDir(), "idmagic-shared-pgtest-"+hex.EncodeToString(sum.Sum(nil))[:16]), nil
}

// openSharedDatabase は、共有のサーバーがなければ起動し、スキーマを投入済みのデータベースを複製する。
func openSharedDatabase(ctx context.Context, dir string, linger time.Duration) (*sharedDatabase, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("cannot create shared directory: %w", err)
	}
	// 先に利用者になる。以後、管理プロセスは停止を始められない。
	users, err := waitLock(ctx, filepath.Join(dir, usersLockFile), syscall.LOCK_SH)
	if err != nil {
		return nil, err
	}
	db, err := cloneFromSharedServer(ctx, dir, linger)
	if err != nil {
		_ = users.Close()
		return nil, err
	}
	db.users = users
	return db, nil
}

func cloneFromSharedServer(ctx context.Context, dir string, linger time.Duration) (*sharedDatabase, error) {
	server, err := findOrStartServer(ctx, dir, linger)
	if err != nil {
		return nil, err
	}
	name := fmt.Sprintf("pgtest_%d_%d_%d", os.Getpid(), time.Now().UnixNano(), databaseSequence.Add(1))
	// データベース名は引数にできない。名前はこの関数が数字だけから作る。
	// デフォルトの WAL_LOG は全ページを WAL にも書く。複製は回復させないので、ファイルのコピーで済ませる。
	if err := execAdmin(ctx, server.DSN, "CREATE DATABASE "+name+" TEMPLATE "+templateDatabase+" STRATEGY FILE_COPY"); err != nil {
		return nil, fmt.Errorf("cannot clone template database: %w", err)
	}
	return &sharedDatabase{adminDSN: server.DSN, name: name, dsn: serverDSN(server.Port, name)}, nil
}

func findOrStartServer(ctx context.Context, dir string, linger time.Duration) (sharedServer, error) {
	start, err := waitLock(ctx, filepath.Join(dir, startLockFile), syscall.LOCK_EX)
	if err != nil {
		return sharedServer{}, err
	}
	defer func() { _ = start.Close() }()

	server, err := tryLock(filepath.Join(dir, serverLockFile), syscall.LOCK_EX)
	if errors.Is(err, errLockHeld) {
		return waitServer(ctx, dir, nil)
	}
	if err != nil {
		return sharedServer{}, err
	}
	// 管理プロセスはいない。強制終了されていれば、前の接続先が残っている。
	removeErr := os.Remove(filepath.Join(dir, serverFile))
	_ = server.Close()
	if removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
		return sharedServer{}, removeErr
	}
	exited, err := spawnSupervisor(ctx, dir, linger)
	if err != nil {
		return sharedServer{}, err
	}
	return waitServer(ctx, dir, exited)
}

// spawnSupervisor は、テストの終了や端末の割り込みに巻き込まれない管理プロセスを起動する。
// 標準出力を引き継ぐと go test が管理プロセスの終了まで待つので、ファイルへ向ける。
func spawnSupervisor(ctx context.Context, dir string, linger time.Duration) (<-chan error, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	log, err := os.Create(filepath.Join(dir, supervisorLogFile))
	if err != nil {
		return nil, err
	}
	defer func() { _ = log.Close() }()
	// 起動した側より長く生きるので、呼び出し側の取り消しでは止めない。
	cmd := exec.CommandContext(context.WithoutCancel(ctx), executable)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), superviseEnv+"="+linger.String())
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("cannot start supervisor: %w", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	return exited, nil
}

func waitServer(ctx context.Context, dir string, exited <-chan error) (sharedServer, error) {
	for {
		content, err := os.ReadFile(filepath.Join(dir, serverFile))
		if err == nil {
			var server sharedServer
			err = json.Unmarshal(content, &server)
			return server, err
		}
		if !errors.Is(err, os.ErrNotExist) {
			return sharedServer{}, err
		}
		select {
		case err := <-exited:
			log, _ := os.ReadFile(filepath.Join(dir, supervisorLogFile))
			return sharedServer{}, fmt.Errorf("supervisor exited before the server was ready: %w: %s", err, log)
		case <-ctx.Done():
			return sharedServer{}, fmt.Errorf("shared server is not ready: %w", ctx.Err())
		case <-time.After(pollInterval):
		}
	}
}

func execAdmin(ctx context.Context, dsn, statement string) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("cannot connect to shared server: %w", err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	//sql:raw データベースの作成と削除は、実行時に決まる名前を引数にできない。
	_, err = conn.Exec(ctx, statement)
	return err
}

// supervise は管理プロセスの本体である。サーバーを用意し、利用者がいない時間が linger に
// 達したら止める。
func supervise(dir string, linger time.Duration) error {
	server, err := tryLock(filepath.Join(dir, serverLockFile), syscall.LOCK_EX)
	if err != nil {
		return err
	}
	defer func() { _ = server.Close() }()
	reclaimAbandonedInstances(os.TempDir())

	inst, err := startInstance(sharedParameters)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), startLimit)
	defer cancel()
	users, err := serveUntilUnused(ctx, dir, inst, linger)
	if err != nil {
		inst.stopAndRemove()
		return err
	}
	// 停止が終わるまで users.lock を持ち、次の利用者を待たせる。
	defer func() { _ = users.Close() }()
	inst.stopAndRemove()
	return os.Remove(filepath.Join(dir, serverFile))
}

func serveUntilUnused(ctx context.Context, dir string, inst *instance, linger time.Duration) (*os.File, error) {
	if err := createTemplate(ctx, inst); err != nil {
		return nil, err
	}
	if err := publishServer(dir, sharedServer{DSN: inst.dsn, Port: inst.port}); err != nil {
		return nil, err
	}
	return waitUnused(filepath.Join(dir, usersLockFile), linger)
}

func createTemplate(ctx context.Context, inst *instance) error {
	admin, err := pgx.Connect(ctx, inst.dsn)
	if err != nil {
		return err
	}
	defer func() { _ = admin.Close(ctx) }()
	//sql:raw 複製元のデータベースを作る。
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+templateDatabase); err != nil {
		return err
	}
	pool, err := connect(ctx, serverDSN(inst.port, templateDatabase))
	if err != nil {
		return err
	}
	defer pool.Close()
	return loadSchema(ctx, pool)
}

func publishServer(dir string, server sharedServer) error {
	content, err := json.Marshal(server)
	if err != nil {
		return err
	}
	temporary := filepath.Join(dir, serverFile+".tmp")
	if err := os.WriteFile(temporary, content, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, filepath.Join(dir, serverFile))
}

// waitUnused は、利用者がいない状態が linger の間続くまで待ち、排他のロックを持ったまま返す。
func waitUnused(path string, linger time.Duration) (*os.File, error) {
	var unusedSince time.Time
	for {
		lock, err := tryLock(path, syscall.LOCK_EX)
		switch {
		case errors.Is(err, errLockHeld):
			unusedSince = time.Time{}
		case err != nil:
			return nil, err
		case unusedSince.IsZero():
			unusedSince = time.Now()
			_ = lock.Close()
		case time.Since(unusedSince) >= linger:
			return lock, nil
		default:
			_ = lock.Close()
		}
		time.Sleep(5 * pollInterval)
	}
}

// runSupervisor は、管理プロセスとして起動されていれば supervise を実行し、終了コードを返す。
func runSupervisor() (code int, supervised bool) {
	value := os.Getenv(superviseEnv)
	if value == "" {
		return 0, false
	}
	linger, err := time.ParseDuration(value)
	if err == nil {
		// spawnSupervisor が、共有の置き場所を作業ディレクトリにして起動している。
		err = supervise(".", linger)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "pgtest supervisor: %v\n", err)
		return 1, true
	}
	return 0, true
}

// tryLock はファイルのロックを待たずに取る。返したファイルを閉じるとロックも外れる。
func tryLock(path string, mode int) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), mode|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errLockHeld
		}
		return nil, fmt.Errorf("cannot lock %s: %w", path, err)
	}
	return file, nil
}

func waitLock(ctx context.Context, path string, mode int) (*os.File, error) {
	for {
		file, err := tryLock(path, mode)
		if !errors.Is(err, errLockHeld) {
			return file, err
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("cannot lock %s: %w", path, ctx.Err())
		case <-time.After(pollInterval):
		}
	}
}

func startShared() (*pgxpool.Pool, func()) {
	noop := func() {}
	dir, err := sharedDirectory()
	if err != nil {
		warn("cannot locate shared server", err)
		return nil, noop
	}
	ctx, cancel := context.WithTimeout(context.Background(), startLimit)
	defer cancel()
	db, err := openSharedDatabase(ctx, dir, defaultLinger)
	if err != nil {
		warn("shared embedded-postgres unavailable", err)
		return nil, noop
	}
	pool, err := connect(ctx, db.dsn)
	if err != nil {
		warn("connect failed", err)
		db.release()
		return nil, noop
	}
	return pool, func() {
		pool.Close()
		db.release()
	}
}
