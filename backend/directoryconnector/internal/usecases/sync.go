// Package usecases は、Directory Connector の一回の同期と登録を編成する。
package usecases

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	directoryconnectordomain "github.com/ambi/idmagic/backend/directoryconnector/internal/domain"
	directoryconnectorports "github.com/ambi/idmagic/backend/directoryconnector/internal/ports"
)

// Syncer は一回の同期を行う。Now と Sleep は時刻と待ちの作用である。
type Syncer struct {
	Directory    directoryconnectorports.Directory
	API          directoryconnectorports.IngestionAPI
	Cursors      directoryconnectorports.CursorStore
	Dialect      directoryconnectordomain.Dialect
	Scope        directoryconnectordomain.Scope
	Mapping      directoryconnectordomain.AttributeMapping
	GroupMapping directoryconnectordomain.AttributeMapping
	FullInterval time.Duration
	Now          func() time.Time
	Sleep        func(context.Context, time.Duration) error
	Log          *slog.Logger
}

type Result struct {
	Mode    directoryconnectordomain.Mode
	RunID   string
	Items   int
	Skipped int
}

// SyncOnce は接続を報告し、LDAP を読んで一つの実行を送り、完了が受理されたら位置を保存する
// (REQ-DIRECTORYCONNECTOR-003〜005)。失敗したら位置を変えずに返し、次の回が同じ位置から読み直す。
func (s Syncer) SyncOnce(ctx context.Context) (Result, error) {
	if err := s.retry(ctx, func() error { return s.API.Heartbeat(ctx) }); err != nil {
		return Result{}, fmt.Errorf("report heartbeat: %w", err)
	}
	session, err := s.Directory.Connect(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("connect to ldap: %w", err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			s.Log.Warn("closing the ldap connection failed", "error", err.Error())
		}
	}()

	prev, err := s.Cursors.Load(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("load cursor: %w", err)
	}
	root, err := session.RootInfo(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("read root dse: %w", err)
	}
	plan := directoryconnectordomain.PlanRun(s.Dialect, s.Scope, prev, root, s.Now(), s.FullInterval)

	result := Result{Mode: plan.Mode}
	if err := s.retry(ctx, func() (err error) {
		result.RunID, err = s.API.StartRun(ctx, plan.Mode)
		return err
	}); err != nil {
		return result, fmt.Errorf("start %s run: %w", plan.Mode, err)
	}

	sender := batchSender{syncer: s, ctx: ctx, runID: result.RunID}
	skip := func(incomplete *directoryconnectordomain.IncompleteEntryError) {
		result.Skipped++
		s.Log.Warn("skipped an ldap entry", "dn", incomplete.DN, "missing_attribute", incomplete.Attribute)
	}
	err = readItems(ctx, session, s.Dialect, s.Scope.BaseDNs, plan.Filter, s.Mapping, sender.add, skip)
	if err == nil {
		err = sender.flush()
	}
	if err == nil && plan.GroupFilter != "" {
		err = readGroups(ctx, session, s.Dialect, s.Scope, plan.GroupFilter, s.GroupMapping, sender.addGroup, skip)
	}
	if err == nil {
		err = sender.flushGroups()
	}
	result.Items = sender.sent
	if err != nil {
		return result, fmt.Errorf("send run %s: %w", result.RunID, err)
	}

	if err := s.retry(ctx, func() error { return s.API.CompleteRun(ctx, result.RunID, sender.sent) }); err != nil {
		return result, fmt.Errorf("complete run %s: %w", result.RunID, err)
	}
	if err := s.Cursors.Save(ctx, plan.Next); err != nil {
		return result, fmt.Errorf("save cursor: %w", err)
	}
	s.Log.Info("completed a sync", "mode", plan.Mode, "run_id", result.RunID, "items", result.Items, "skipped", result.Skipped)
	return result, nil
}

// readItems は起点を並べた順に検索し、写せたエントリを emit へ、写せないエントリを skip へ渡す
// (REQ-DIRECTORYCONNECTOR-004)。
func readItems(ctx context.Context, session directoryconnectorports.DirectorySession, dialect directoryconnectordomain.Dialect, baseDNs []string, filter string,
	mapping directoryconnectordomain.AttributeMapping, emit func(directoryconnectordomain.Item) error, skip func(*directoryconnectordomain.IncompleteEntryError),
) error {
	attributes := directoryconnectordomain.RequestedAttributes(dialect, mapping.Attributes)
	for _, baseDN := range baseDNs {
		err := session.Search(ctx, baseDN, filter, attributes, func(entries []directoryconnectordomain.Entry) error {
			for _, entry := range entries {
				item, err := directoryconnectordomain.MapEntry(dialect, mapping, entry)
				if incomplete, ok := errors.AsType[*directoryconnectordomain.IncompleteEntryError](err); ok {
					skip(incomplete)
					continue
				}
				if err != nil {
					return err
				}
				if err := emit(item); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// readGroups は、検索の範囲の User の識別名から外部の不変 ID への表を作ってから、起点を並べた順に
// groupFilter でグループを検索し、写せたグループを emit へ、写せないグループを skip へ渡す
// (REQ-DIRECTORYCONNECTOR-009)。表は差分の実行でも範囲の全件から作る。
func readGroups(ctx context.Context, session directoryconnectorports.DirectorySession, dialect directoryconnectordomain.Dialect, scope directoryconnectordomain.Scope, groupFilter string, mapping directoryconnectordomain.AttributeMapping,
	emit func(directoryconnectordomain.GroupItem) error, skip func(*directoryconnectordomain.IncompleteEntryError),
) error {
	members := map[string]string{}
	for _, baseDN := range scope.BaseDNs {
		err := session.Search(ctx, baseDN, scope.Filter, directoryconnectordomain.IDAttributes(dialect), func(entries []directoryconnectordomain.Entry) error {
			for _, entry := range entries {
				if id, ok := directoryconnectordomain.ExternalID(dialect, entry); ok {
					members[directoryconnectordomain.NormalizeDN(entry.DN)] = id
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	for _, baseDN := range scope.BaseDNs {
		err := session.Search(ctx, baseDN, groupFilter, directoryconnectordomain.GroupAttributes(dialect, mapping), func(entries []directoryconnectordomain.Entry) error {
			for _, entry := range entries {
				item, err := directoryconnectordomain.MapGroupEntry(dialect, mapping, entry, members)
				if incomplete, ok := errors.AsType[*directoryconnectordomain.IncompleteEntryError](err); ok {
					skip(incomplete)
					continue
				}
				if err != nil {
					return err
				}
				if err := emit(item); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// Run は、前の回が終わってから interval を待って同期を繰り返す。失敗した回はログへ出して次の回へ
// 進み、ctx が終わると待ちも送信中の要求も打ち切って返す (REQ-DIRECTORYCONNECTOR-005)。
func (s Syncer) Run(ctx context.Context, interval time.Duration) {
	for {
		if _, err := s.SyncOnce(ctx); err != nil && ctx.Err() == nil {
			s.Log.Error("sync failed", "error", err.Error())
		}
		if s.Sleep(ctx, interval) != nil {
			return
		}
	}
}

// batchSender は項目を読んだ順に、実行の ID と連番のバッチの ID で送る。User は 100 件ずつ送り、Group は
// GroupBatcher の詰めた単位で、User のバッチに続く番号で送る。
type batchSender struct {
	syncer  Syncer
	ctx     context.Context
	runID   string
	pending []directoryconnectordomain.Item
	groups  directoryconnectordomain.GroupBatcher
	batches int
	sent    int
}

func (b *batchSender) addGroup(item directoryconnectordomain.GroupItem) error {
	for _, batch := range b.groups.Add(item) {
		if err := b.sendGroups(batch); err != nil {
			return err
		}
	}
	return nil
}

func (b *batchSender) flushGroups() error {
	if batch := b.groups.Flush(); batch != nil {
		return b.sendGroups(batch)
	}
	return nil
}

func (b *batchSender) sendGroups(items []directoryconnectordomain.GroupItem) error {
	b.batches++
	batchID := fmt.Sprintf("%s-%d", b.runID, b.batches)
	if err := b.syncer.retry(b.ctx, func() error { return b.syncer.API.SendGroupBatch(b.ctx, b.runID, batchID, items) }); err != nil {
		return fmt.Errorf("group batch %s: %w", batchID, err)
	}
	b.sent += len(items)
	return nil
}

func (b *batchSender) add(item directoryconnectordomain.Item) error {
	b.pending = append(b.pending, item)
	if len(b.pending) < directoryconnectordomain.MaxBatchItems {
		return nil
	}
	return b.flush()
}

func (b *batchSender) flush() error {
	if len(b.pending) == 0 {
		return nil
	}
	b.batches++
	batchID := fmt.Sprintf("%s-%d", b.runID, b.batches)
	items := b.pending
	if err := b.syncer.retry(b.ctx, func() error { return b.syncer.API.SendBatch(b.ctx, b.runID, batchID, items) }); err != nil {
		return fmt.Errorf("batch %s: %w", batchID, err)
	}
	b.sent += len(items)
	b.pending = nil
	return nil
}

// 一つの要求を送る回数と、最初の待ちの長さ。待ちは失敗ごとに倍にする (REQ-DIRECTORYCONNECTOR-005)。
const (
	maxAttempts  = 5
	initialDelay = time.Second
)

func (s Syncer) retry(ctx context.Context, call func() error) error {
	delay := initialDelay
	for attempt := 1; ; attempt++ {
		err := call()
		if err == nil || attempt == maxAttempts || !retryable(err) {
			return err
		}
		s.Log.Warn("retrying a connector api call", "attempt", attempt, "error", err.Error())
		if err := s.Sleep(ctx, delay); err != nil {
			return err
		}
		delay *= 2
	}
}

// retryable は一時的な失敗かどうかである。応答のない接続の失敗と、408、429、5xx を送り直す。
func retryable(err error) bool {
	var api *directoryconnectorports.APIError
	if !errors.As(err, &api) {
		return !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
	}
	return api.Status == http.StatusRequestTimeout || api.Status == http.StatusTooManyRequests || api.Status >= 500
}
