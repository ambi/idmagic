// Package pgtest は per-context postgres アダプタのテストが共通で使う
// embedded-postgres ハーネスを提供する (wi-172)。各モジュールの postgres
// テストパッケージは自身の TestMain から Main を呼び、DB 依存テストは
// Require で利用可否を確認する。embedded-postgres を起動できない環境
// (ネットワーク遮断された CI、SysV 共有メモリを扱えない macOS のサンドボックス等) では
// DB 依存テストを失敗にする。PGTEST_ALLOW_SKIP=1 のときだけスキップを許す。
//
// 強制終了されたテストバイナリが残した postgres と共有メモリは、次の起動が
// reclaimAbandonedInstances で回収する。
package testing_postgres

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool は Main が起動した embedded-postgres への共有接続プール。
// 起動できなかった場合は nil のままとなり、Require が DB 依存テストを失敗にする。
var Pool *pgxpool.Pool

// Main は embedded-postgres を起動し infra/schema/postgres.sql を投入した上で
// m.Run() を実行する。呼び出し側の TestMain から os.Exit(pgtest.Main(m)) の形で使う。
func Main(m *testing.M) int {
	if err := sysvUnavailable(); err != nil {
		warn("SysV shared memory is not available here (sandboxed?)", err)
		return m.Run()
	}
	reclaimAbandonedInstances(os.TempDir())
	pool, cleanup := start()
	Pool = pool
	defer cleanup()
	return m.Run()
}

func start() (*pgxpool.Pool, func()) {
	noop := func() {}
	inst, err := startInstance()
	if err != nil {
		warn("embedded-postgres unavailable", err)
		return nil, noop
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := inst.connect(ctx)
	if err != nil {
		warn("connect failed", err)
		return nil, inst.stopAndRemove
	}
	if err := loadSchema(ctx, pool); err != nil {
		warn("schema load failed", err)
		pool.Close()
		return nil, inst.stopAndRemove
	}
	return pool, func() {
		pool.Close()
		inst.stopAndRemove()
	}
}

// instance は、このプロセスが持ち主として記録した実行時ディレクトリで動く embedded-postgres である。
type instance struct {
	dir string
	pg  *embeddedpostgres.EmbeddedPostgres
	dsn string
}

// startInstance は新しい実行時ディレクトリを作って embedded-postgres を起動する。
// 失敗した場合は作ったディレクトリを消す。
func startInstance() (*instance, error) {
	instanceDir, err := os.MkdirTemp("", runtimeDirPattern)
	if err != nil {
		return nil, fmt.Errorf("cannot create isolated runtime directory: %w", err)
	}
	inst := &instance{dir: instanceDir}
	if err := inst.launch(); err != nil {
		inst.remove()
		return nil, err
	}
	return inst, nil
}

func (i *instance) launch() error {
	// 強制終了で後始末が飛んだとき、次の起動がこのディレクトリを回収できるように
	// 持ち主を残す (reclaimAbandonedInstances)。データの配置は v1 の残骸と共通にする。
	if err := os.WriteFile(filepath.Join(i.dir, ownerFile), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return fmt.Errorf("cannot record runtime directory owner: %w", err)
	}
	port, err := freePort(context.Background())
	if err != nil {
		return fmt.Errorf("cannot allocate port: %w", err)
	}
	runtimePath := filepath.Join(i.dir, runtimeSubdir)
	i.pg = embeddedpostgres.NewDatabase(
		embeddedpostgres.DefaultConfig().
			Port(port).
			Storage(embeddedpostgres.Storage{
				CacheDir: postgresBinariesPath(),
				WorkDir:  runtimePath,
				DataDir:  dataDir(i.dir),
			}).
			Logger(nil).
			StartTimeout(90 * time.Second),
	)
	if err := i.pg.Start(); err != nil {
		return err
	}
	i.dsn = fmt.Sprintf("postgres://postgres:postgres@localhost:%d/postgres?sslmode=disable", port)
	return nil
}

func (i *instance) connect(ctx context.Context) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(i.dsn)
	if err != nil {
		return nil, err
	}
	// 本番の Open と同じく uuid 列を string で扱えるよう codec を登録する。
	// sharedpg.RegisterUUIDAsText と同一ロジックをここに持つ (import cycle 回避のため
	// pgtest は sharedpg に依存しない、wi-172)。
	poolConfig.AfterConnect = func(_ context.Context, conn *pgx.Conn) error {
		conn.TypeMap().RegisterType(&pgtype.Type{
			Name:  "uuid",
			OID:   pgtype.UUIDOID,
			Codec: pgtype.TextCodec{},
		})
		return nil
	}
	return pgxpool.NewWithConfig(ctx, poolConfig)
}

func (i *instance) stopAndRemove() {
	if err := i.pg.Stop(); err != nil {
		fmt.Fprintf(os.Stderr, "pgtest: cannot stop embedded-postgres: %v; preserving runtime directory %s\n", err, i.dir)
		return
	}
	i.remove()
}

func (i *instance) remove() {
	if err := os.RemoveAll(i.dir); err != nil {
		fmt.Fprintf(os.Stderr, "pgtest: cannot remove runtime directory %s: %v\n", i.dir, err)
	}
}

func warn(msg string, err error) {
	fmt.Fprintf(os.Stderr, "pgtest: %s: %v; DB unavailable\n", msg, err)
}

func loadSchema(ctx context.Context, pool *pgxpool.Pool) error {
	sql, err := os.ReadFile(schemaPath())
	if err != nil {
		return err
	}
	// pgx は引数なしの Exec を simple query protocol で送るため、
	// セミコロン区切りの複数ステートメントをまとめて実行できる。
	//sql:raw infra/schema/postgres.sql の DDL を適用する。
	_, err = pool.Exec(ctx, string(sql))
	return err
}

// schemaPath は呼び出し元パッケージの深さに依存しないよう、本ファイル自身の
// 位置からリポジトリルートの infra/schema/postgres.sql を解決する。
func schemaPath() string {
	_, file, _, _ := runtime.Caller(0)
	// backend/shared/storage/testing_postgres/pgtest.go からリポジトリルートまでは 4 階層。
	// (testing_postgres → storage → shared → backend → <root>)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "infra", "schema", "postgres.sql")
}

func postgresBinariesPath() string {
	cachePath, err := os.UserCacheDir()
	if err != nil {
		cachePath = os.TempDir()
	}
	return filepath.Join(
		cachePath,
		"idmagic",
		"embedded-postgres",
		"v2",
		string(embeddedpostgres.V18),
		runtime.GOOS+"-"+runtime.GOARCH,
	)
}

func freePort(ctx context.Context) (uint32, error) {
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "localhost:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	addr, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("unexpected listener address type %T", l.Addr())
	}
	// addr.Port は net.Listen("tcp", ...) が割り当てる OS 選択のエフェメラルポートで、
	// 常に [0, 65535] に収まる (net パッケージの不変条件)。
	return uint32(addr.Port), nil //nolint:gosec // G115: bounded by TCP port range, see above
}

// Require は共有プールを返し、DB を利用できなければテストを失敗にする。
// PGTEST_ALLOW_SKIP=1 のときだけスキップし、DB の検証を省略する。
func Require(tb testing.TB) *pgxpool.Pool {
	tb.Helper()
	if Pool == nil {
		unavailable(tb, "embedded-postgres unavailable")
	}
	return Pool
}

// unavailable は DB を使えないテストを失敗にし、PGTEST_ALLOW_SKIP=1 のときだけスキップする。
func unavailable(tb testing.TB, reason string) {
	tb.Helper()
	// Go の結果キャッシュが許可の変更を追跡できるよう、テスト内で環境を読む。
	if os.Getenv("PGTEST_ALLOW_SKIP") == "1" {
		tb.Skip(reason + "; skipping DB-backed test (PGTEST_ALLOW_SKIP=1)")
	}
	tb.Fatal(reason + "; run DB-backed tests outside the sandbox (PGTEST_ALLOW_SKIP=1 allows skipping)")
}

// Now は TIMESTAMPTZ の分解能 (マイクロ秒) に切り捨てた現在時刻を返す。
// PostgreSQL は保存時にナノ秒を落とすため、time.Now() をそのまま期待値に
// 使うと read-back との比較が Linux (ナノ秒分解能) でのみ失敗する。
// DB に書き込む時刻をテストで組み立てる際は必ずこれを使う。
func Now() time.Time {
	return time.Now().UTC().Truncate(time.Microsecond)
}
