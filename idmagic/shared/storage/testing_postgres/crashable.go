package testing_postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Crashable は共有の Pool とは別に起動する PostgreSQL であり、確定した書き込みが
// クラッシュ復旧を越えて残るかをテストに観測させる。インスタンスを止めるため、
// パッケージ内のほかのテストとは共有しない。
type Crashable struct {
	inst *instance
	pool *pgxpool.Pool
}

// StartCrashable は専用のインスタンスを起動して infra/schema/postgres.sql を投入し、
// tb.Cleanup で停止する。起動できない場合の扱いは Require と同じである。
func StartCrashable(tb testing.TB) *Crashable {
	tb.Helper()
	if err := sysvUnavailable(); err != nil {
		unavailable(tb, "SysV shared memory is not available here (sandboxed?): "+err.Error())
	}
	inst, err := startInstance(nil)
	if err != nil {
		unavailable(tb, "embedded-postgres unavailable: "+err.Error())
	}
	c := &Crashable{inst: inst}
	tb.Cleanup(func() {
		if c.pool != nil {
			c.pool.Close()
		}
		inst.stopAndRemove()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c.reconnect(ctx, tb)
	if err := loadSchema(ctx, c.pool); err != nil {
		tb.Fatalf("pgtest: schema load failed: %v", err)
	}
	return c
}

// Pool は現在の接続プールを返す。CrashAndRecover の後は新しいプールに変わるので、
// プールを持つ値は呼び出しの後に作り直す。
func (c *Crashable) Pool() *pgxpool.Pool { return c.pool }

// CrashAndRecover は postmaster を即時停止させ、同じデータディレクトリで起動し直す。
// 即時停止は終了時のチェックポイントを書かないため、起動はクラッシュ復旧を行い、
// UNLOGGED テーブルを空に戻す。
func (c *Crashable) CrashAndRecover(tb testing.TB) {
	tb.Helper()
	c.pool.Close()
	if err := stopImmediately(c.inst.dir); err != nil {
		tb.Fatalf("pgtest: immediate shutdown failed: %v", err)
	}
	// embedded-postgres は管理していたプロセスの予期しない終了を停止の失敗として返す。
	// 即時停止は意図した終了なので、その失敗を無視して状態だけを閉じる。
	_ = c.inst.pg.Stop()
	// 既存のデータディレクトリがあれば initdb を行わずに起動する (embedded-postgres v2)。
	if err := c.inst.pg.Start(); err != nil {
		tb.Fatalf("pgtest: restart after crash failed: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c.reconnect(ctx, tb)
}

func (c *Crashable) reconnect(ctx context.Context, tb testing.TB) {
	tb.Helper()
	pool, err := connect(ctx, c.inst.dsn)
	if err != nil {
		tb.Fatalf("pgtest: connect failed: %v", err)
	}
	c.pool = pool
}
