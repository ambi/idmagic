package usecases

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/resilience"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
)

// 配送の last_error に残す失敗。発行者と鍵の取得の詳細は内部の宛先を含み得るので、ログにだけ残す。
var (
	errMissingTransmitterConfig = errors.New("sharedsignals: delivery has no transmitter config for its stream")
	errIssuerUnavailable        = errors.New("sharedsignals: the tenant issuer could not be determined")
	errSigningFailed            = errors.New("sharedsignals: the security event token could not be signed")
	// errPermissionUnverified は、組み立てがクライアントの許可の確認を渡していないことを表す。
	errPermissionUnverified = errors.New("sharedsignals: client permission check is not configured")
)

// deliveryBackoffBase/Cap mirror jobs.domain's exponential-backoff shape
// (base * 2^(attempts-1), capped) but are scoped to SecurityEventDelivery's
// own retry semantics rather than importing the Jobs context for a five-line
// formula.
const (
	deliveryBackoffBase = 30 * time.Second
	deliveryBackoffCap  = 30 * time.Minute
	// deliveryLease は取得した配送を別の周期が拾わない時間である。worker が止まると時刻の到来で戻る。
	deliveryLease = 2 * time.Minute
	// deliveriesPerStream と deliveryConcurrency は、遅い宛先がほかのストリームを待たせないための上限である。
	deliveriesPerStream = 10
	deliveryConcurrency = 8
)

// nextAttemptDelay は失敗した試行回数から上限を計算し、待ち時間を抽選する。
func nextAttemptDelay(attemptCount int, randomDelay func(time.Duration) time.Duration) time.Duration {
	if attemptCount < 1 {
		attemptCount = 1
	}
	delay := deliveryBackoffBase
	for i := 1; i < attemptCount; i++ {
		delay *= 2
		if delay >= deliveryBackoffCap {
			delay = deliveryBackoffCap
			break
		}
	}
	return randomDelay(delay)
}

// ClientScopes は登録済みのクライアントに許可しているスコープを返す。クライアントがなければ nil を返す。
type ClientScopes func(ctx context.Context, tenantID, clientID string) ([]string, error)

// DeliverDeps holds what ProcessDueDeliveries needs.
type DeliverDeps struct {
	// RandomDelay は並行呼び出し可能で、0 以上上限以下を返す。nil なら本番用の一様乱数を使う。
	RandomDelay           func(time.Duration) time.Duration
	DeliveryRepo          ssports.SecurityEventDeliveryRepository
	TransmitterConfigRepo ssports.SsfTransmitterConfigRepository
	Pusher                ssports.SecurityEventPusher
	// StreamRepo は停止中のストリームへ送らないことと、連続の失敗の記録に使う。
	StreamRepo ssports.SsfStreamRepository
	Signer     ssports.SecurityEventTokenSigner
	// IssuerFor はテナントの発行者を返す。SET の iss と、主体の iss に使う。
	IssuerFor func(ctx context.Context, tenantID string) (string, error)
	// ClientScopes は、受信側が作ったストリームのクライアントにいま許可しているスコープを返す。
	// クライアントがなければ nil を返す。
	ClientScopes ClientScopes
	// Emit records SecurityEventTransmitted/SecurityEventDeliveryFailed/
	// SecurityEventDeliveryRetried/SecurityEventDeliveryDeadLettered for
	// audit (best-effort; nil skips).
	Emit func(spec.DomainEvent) error
}

// ProcessDueDeliveries implements the SecurityEventDeliveryLifecycle
// retry/backoff/dead-letter worker: it leases deliveries due for an attempt,
// pushes them stream by stream, and persists the outcome — delivered,
// failed-with-backoff, or dead_letter once max_delivery_attempts is
// exhausted. A push failure is expected, ordinary behavior (recorded in the
// delivery's own state); only a repository failure is returned.
func ProcessDueDeliveries(ctx context.Context, deps DeliverDeps, now time.Time, limit int) (int, error) {
	if deps.RandomDelay == nil {
		deps.RandomDelay = resilience.RandomDelay
	}
	due, err := deps.DeliveryRepo.ClaimDue(ctx, now, now.Add(deliveryLease), deliveriesPerStream, limit)
	if err != nil {
		return 0, err
	}
	slices.SortStableFunc(due, func(a, b *ssdomain.SecurityEventDelivery) int { return a.CreatedAt.Compare(b.CreatedAt) })
	order := []string{}
	groups := map[string][]*ssdomain.SecurityEventDelivery{}
	for _, d := range due {
		key := d.TenantID + "/" + d.StreamID
		if _, seen := groups[key]; !seen {
			order = append(order, key)
		}
		groups[key] = append(groups[key], d)
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, deliveryConcurrency)
	errs := make([]error, len(order))
	for i, key := range order {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			errs[i] = deliverStream(ctx, deps, groups[key], now)
		})
	}
	wg.Wait()
	return len(due), errors.Join(errs...)
}

// deliverStream は一つのストリームの配送を順に送る。失敗したら残りを送らない。死んだ宛先へ
// 送信の期限の分だけ待ち続けないためで、残りはリースの失効で試行の回数を使わずに戻る。
func deliverStream(ctx context.Context, deps DeliverDeps, deliveries []*ssdomain.SecurityEventDelivery, now time.Time) error {
	accepted := false
	for _, d := range deliveries {
		// 先の配送を待つ間に停止や許可の変更があり得るので、送る直前に毎回確かめる。
		stream, err := deps.StreamRepo.FindByID(ctx, d.TenantID, d.StreamID)
		if err != nil {
			return err
		}
		if stream == nil {
			return nil
		}
		if !stream.IsEnabled() && !d.SentWhileStopped() {
			continue
		}
		permitted, err := clientPermitted(ctx, deps, stream)
		if err != nil {
			return err
		}
		if !permitted {
			return disableForLostPermission(ctx, deps, stream, now)
		}
		delivered, err := deliverOne(ctx, deps, d, now)
		if err != nil {
			return err
		}
		if !accepted && delivered {
			accepted = true
			if err := deps.StreamRepo.RecordDeliverySuccess(ctx, d.TenantID, d.StreamID); err != nil {
				return err
			}
		}
		if !delivered {
			return recordStreamFailure(ctx, deps, stream, now)
		}
	}
	return nil
}

// clientPermitted は、受信側が作ったストリームのクライアントがいまも管理を許可されているかを返す
// (REQ-SHAREDSIGNALS-026)。確かめられなければ誤りを返し、配送はリースの失効で戻る。
func clientPermitted(ctx context.Context, deps DeliverDeps, stream *ssdomain.SsfStream) (bool, error) {
	if stream.ClientID == "" {
		return true, nil
	}
	if deps.ClientScopes == nil {
		return false, errPermissionUnverified
	}
	scopes, err := deps.ClientScopes(ctx, stream.TenantID, stream.ClientID)
	return slices.Contains(scopes, ssdomain.ScopeManage), err
}

// disableForLostPermission はストリームを止めて未送信の配送を捨てる。許可を失った宛先には
// Stream Updated Event も送らない。
func disableForLostPermission(ctx context.Context, deps DeliverDeps, stream *ssdomain.SsfStream, now time.Time) error {
	result, err := deps.StreamRepo.ChangeStatus(ctx, stream.TenantID, stream.ID, ssdomain.StatusChange{
		Status: ssdomain.SsfStreamStatusDisabled, Actor: ssdomain.SsfStreamStatusActorSystem, Reason: ssdomain.PermissionLostReason, At: now,
	})
	if err != nil {
		return err
	}
	if err := deps.DeliveryRepo.DiscardUndelivered(ctx, stream.TenantID, stream.ID); err != nil {
		return err
	}
	if result == nil || !result.Applied || result.Previous == ssdomain.SsfStreamStatusDisabled {
		return nil
	}
	return emit(deps.Emit, &ssdomain.SsfStreamAutoDisabled{At: now, TenantID: stream.TenantID, StreamID: stream.ID})
}

func recordStreamFailure(ctx context.Context, deps DeliverDeps, stream *ssdomain.SsfStream, now time.Time) error {
	paused, err := deps.StreamRepo.RecordDeliveryFailure(ctx, stream.TenantID, stream.ID, now)
	if err != nil || !paused {
		return err
	}
	if err := notifyStreamUpdated(ctx, deps.DeliveryRepo, stream, ssdomain.SsfStreamStatusPaused, ssdomain.AutoPauseReason, now); err != nil {
		return err
	}
	return emit(deps.Emit, &ssdomain.SsfStreamAutoPaused{At: now, TenantID: stream.TenantID, StreamID: stream.ID})
}

// notifyStreamUpdated は、受信側の要求によらない状態の変更を知らせる配送を作る (REQ-SHAREDSIGNALS-027)。
func notifyStreamUpdated(ctx context.Context, deliveries ssports.SecurityEventDeliveryRepository, stream *ssdomain.SsfStream, status ssdomain.SsfStreamStatus, reason string, now time.Time) error {
	return enqueue(ctx, deliveries, stream, now, func(d *ssdomain.SecurityEventDelivery) {
		d.StreamUpdate = &ssdomain.StreamUpdatedEvent{Status: status, Reason: reason}
	})
}

// signDelivery は配送の SET を試行のたびに署名する。保持した配送の再開ややり直しが鍵のローテーションを
// またいでも、受信側が公開中の鍵で検証できるようにするためである。
func signDelivery(ctx context.Context, deps DeliverDeps, d *ssdomain.SecurityEventDelivery, config *ssdomain.SsfTransmitterConfig) (string, error) {
	if config == nil {
		return "", errMissingTransmitterConfig
	}
	issuer, err := deps.IssuerFor(ctx, d.TenantID)
	if err != nil || issuer == "" {
		logging.Error(ctx, "sharedsignals: tenant issuer is unavailable", "error", err, "tenant_id", d.TenantID)
		return "", errIssuerUnavailable
	}
	compact, err := deps.Signer.Sign(ctx, d.TenantID, securityEventClaims(d, issuer, config.Audience))
	if err != nil {
		logging.Error(ctx, "sharedsignals: signing a security event token failed", "error", err, "tenant_id", d.TenantID)
		return "", errSigningFailed
	}
	return compact, nil
}

func deliverOne(ctx context.Context, deps DeliverDeps, d *ssdomain.SecurityEventDelivery, now time.Time) (bool, error) {
	// 監査の配送の成功と再試行は発行しない。監査の量が倍になり、配送の行が履歴を持つためである。
	isAudit := d.AuditEvent != nil
	if d.Status == ssdomain.SecurityEventDeliveryStatusFailed && !isAudit {
		if err := emit(deps.Emit, &ssdomain.SecurityEventDeliveryRetried{At: now, TenantID: d.TenantID, StreamID: d.StreamID, SetJTI: d.SetJTI, AttemptCount: d.AttemptCount}); err != nil {
			return false, err
		}
	}

	config, err := deps.TransmitterConfigRepo.FindByStream(ctx, d.TenantID, d.StreamID)
	if err != nil {
		return false, err
	}

	updated := *d
	updated.AttemptCount++

	compact, pushErr := signDelivery(ctx, deps, d, config)
	if pushErr == nil {
		pushErr = pushToConfig(ctx, deps.Pusher, config, compact)
	}
	if pushErr == nil {
		updated.Status = ssdomain.SecurityEventDeliveryStatusDelivered
		updated.DeliveredAt = &now
		updated.NextAttemptAt = nil
		updated.LastError = nil
		if err := deps.DeliveryRepo.SaveAttempt(ctx, &updated); err != nil {
			return false, err
		}
		if isAudit {
			return true, nil
		}
		return true, emit(deps.Emit, &ssdomain.SecurityEventTransmitted{At: now, TenantID: d.TenantID, StreamID: d.StreamID, SetJTI: d.SetJTI})
	}

	errMsg := pushErr.Error()
	updated.LastError = &errMsg
	maxAttempts := ssdomain.DefaultMaxDeliveryAttempts
	if config != nil {
		maxAttempts = config.MaxDeliveryAttempts
	}
	// 失敗した試行はすべて failed を経る (states.md の pending → failed)。上限に
	// 達した試行はそこから dead_letter へ進むので、Failed の後に DeadLettered が続く。
	exhausted := updated.AttemptCount >= maxAttempts
	if exhausted {
		updated.Status = ssdomain.SecurityEventDeliveryStatusDeadLetter
		updated.NextAttemptAt = nil
	} else {
		updated.Status = ssdomain.SecurityEventDeliveryStatusFailed
		next := now.Add(nextAttemptDelay(updated.AttemptCount, deps.RandomDelay))
		updated.NextAttemptAt = &next
	}
	if err := deps.DeliveryRepo.SaveAttempt(ctx, &updated); err != nil {
		return false, err
	}
	if err := emit(deps.Emit, &ssdomain.SecurityEventDeliveryFailed{At: now, TenantID: d.TenantID, StreamID: d.StreamID, SetJTI: d.SetJTI, AttemptCount: updated.AttemptCount}); err != nil {
		return false, err
	}
	if !exhausted {
		return false, nil
	}
	return false, emit(deps.Emit, &ssdomain.SecurityEventDeliveryDeadLettered{At: now, TenantID: d.TenantID, StreamID: d.StreamID, SetJTI: d.SetJTI})
}

func pushToConfig(ctx context.Context, pusher ssports.SecurityEventPusher, config *ssdomain.SsfTransmitterConfig, compactSET string) error {
	authorization := ""
	if config.DeliveryAuthorization != nil {
		authorization = *config.DeliveryAuthorization
	}
	return pusher.Push(ctx, config.DeliveryEndpoint, authorization, compactSET)
}

// CaptureAuditEvent は監査の記録の追記と同時に、購読するストリームごとの配送を作る。
// メモリの保存先の経路であり、PostgreSQL は同じ規則を一文で監査の Tx の中で行う。
func CaptureAuditEvent(ctx context.Context, streams ssports.SsfStreamRepository, deliveries ssports.SecurityEventDeliveryRepository, event ssdomain.AuditSetEvent, now time.Time) error {
	all, err := streams.ListAll(ctx, event.TenantID)
	if err != nil {
		return err
	}
	for _, stream := range all {
		if !stream.KeepsDeliveries() || !stream.SubscribesAudit(event.EventType) {
			continue
		}
		captured := event
		if err := enqueue(ctx, deliveries, stream, now, func(d *ssdomain.SecurityEventDelivery) { d.AuditEvent = &captured }); err != nil {
			return err
		}
	}
	return nil
}
