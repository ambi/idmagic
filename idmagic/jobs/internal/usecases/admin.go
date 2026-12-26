package usecases

// 管理者向けのジョブ参照と取り消し (REQ-JOBS-012 / REQ-JOBS-013 / REQ-JOBS-014)。
//
// Jobs はキューへ仕事を積む HTTP の入口を持たない。ここが提供するのは参照と取り消しだけで、
// 再試行も再実行も強制完了も持たない。いずれも副作用をもう一度起こす操作であり、ハンドラーが
// 保証する冪等性の外側から引き金を引くことになるためである。

import (
	"context"
	"errors"
	"time"

	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
)

// AdminJobDeps は管理系ユースケースの依存。Canceler は取り消しの遷移と、active_jobs の
// 減算と JobCanceled の発行を担う。参照だけの操作は Canceler を使わない。
type AdminJobDeps struct {
	Repo     jobsports.JobRepository
	Canceler jobsports.Canceler
}

// TenantScope は呼び出し元の認可が確定させたテナントの範囲。呼び出し元 (ハンドラー) が
// ロールと経路から決めるものであり、リクエストのパラメーターからは決して作らない。
// AllTenants は system_admin が制御面テナントの経路で明示した場合にだけ立つ。
type TenantScope struct {
	TenantID   string
	AllTenants bool
}

func (s TenantScope) valid() bool { return s.AllTenants || s.TenantID != "" }

// includes は job がこの範囲から見えるかを返す。
func (s TenantScope) includes(job *jobsdomain.Job) bool {
	return s.AllTenants || (job != nil && job.TenantID == s.TenantID)
}

// ListJobsInput は一覧の入力。Scope 以外はすべて任意の絞り込みである。
//
// ページ境界はハンドラーが共有の署名付きカーソルを解き、キーセットの基準点として渡す。
// 先読みが目的なので Limit は表示件数より 1 多い値であり、ページの切り出しと案内リンクは
// ハンドラーが TrimPage / SetPageLinks で組み立てる。
type ListJobsInput struct {
	Scope    TenantScope
	Statuses []jobsdomain.JobStatus
	Kinds    []jobsdomain.JobKind
	Lane     jobsdomain.ExecutionLane
	Limit    int
	// BoundaryCreatedAt と BoundaryID はキーセットの基準点。Backward が立つときは
	// 基準点より新しい側 (前のページ) を読み、ゼロ値のときは先頭から読む。
	BoundaryCreatedAt time.Time
	BoundaryID        string
	Backward          bool
}

// ListJobsForAdmin は 1 ページ分 (＋先読み) の Job を新しい順で返す。
//
// テナントの範囲は Scope が決め、リクエストのパラメーターは絞り込みにしか使わない。範囲を
// 与えられなかった入力は全件へ退避せずに拒否する。省略が全テナントの参照になる設計は、
// 一度の書き漏らしがテナント境界の穴になる。
func ListJobsForAdmin(ctx context.Context, deps AdminJobDeps, in ListJobsInput) ([]*jobsdomain.Job, error) {
	if !in.Scope.valid() {
		return nil, jobsports.ErrAdminJobFilterUnscoped
	}
	if deps.Repo == nil {
		return nil, errors.New("jobs: admin listing requires a repository")
	}
	return deps.Repo.ListForAdmin(ctx, jobsports.AdminJobFilter{
		TenantID:        in.Scope.TenantID,
		AllTenants:      in.Scope.AllTenants,
		Statuses:        in.Statuses,
		Kinds:           in.Kinds,
		Lane:            in.Lane,
		Limit:           in.Limit,
		BeforeCreatedAt: in.BoundaryCreatedAt,
		BeforeID:        in.BoundaryID,
		Backward:        in.Backward,
	})
}

// GetJobForAdmin は 1 件を返す。範囲の外にある Job は ErrJobNotFound とする。存在を
// 区別できる応答を返すと、id を総当たりするだけで他テナントに Job があることが分かる。
func GetJobForAdmin(ctx context.Context, deps AdminJobDeps, jobID string, scope TenantScope) (*jobsdomain.Job, error) {
	if !scope.valid() {
		return nil, jobsports.ErrAdminJobFilterUnscoped
	}
	if deps.Repo == nil {
		return nil, errors.New("jobs: admin read requires a repository")
	}
	job, err := deps.Repo.Get(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if !scope.includes(job) {
		return nil, jobsports.ErrJobNotFound
	}
	return job, nil
}

// CancelJobForAdmin は終端に達していない Job を取り消す。
//
// 実行中のハンドラーはその場で中断されない。取り消しがリースを外すので、次のハートビートか
// 完了報告が失敗し、ハンドラー自身が処理をやめる。すでに確定した副作用は元へ戻らない。
// 終端に達した Job は成功として黙認せず拒否する。止めるよう頼んだ運用者にとって、すでに
// 終わっていたのか止まったのかは別の事実である。
func CancelJobForAdmin(ctx context.Context, deps AdminJobDeps, jobID string, scope TenantScope, now time.Time) (*jobsdomain.Job, error) {
	// 取り消しの前に範囲を確かめる。先に取り消してから範囲外と判定したのでは、他テナントの
	// Job を止めたうえで「存在しない」と答えることになる。
	if _, err := GetJobForAdmin(ctx, deps, jobID, scope); err != nil {
		return nil, err
	}
	if deps.Canceler == nil {
		return nil, errors.New("jobs: admin cancel requires a canceler")
	}
	return deps.Canceler.Cancel(ctx, jobID, now)
}
