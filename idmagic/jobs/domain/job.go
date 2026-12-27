// Package domain implements the Jobs module business types: the Job
// entity, its JobLifecycle state machine, and retry backoff (docs/modules/jobs/).
package domain

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"
)

// JobStatus is a JobLifecycle state (docs/modules/jobs/ states.JobLifecycle).
type JobStatus string

const (
	StatusQueued    JobStatus = "queued"
	StatusRunning   JobStatus = "running"
	StatusSucceeded JobStatus = "succeeded"
	StatusFailed    JobStatus = "failed"
	StatusCanceled  JobStatus = "canceled"
)

func (s JobStatus) Valid() bool {
	switch s {
	case StatusQueued, StatusRunning, StatusSucceeded, StatusFailed, StatusCanceled:
		return true
	}
	return false
}

// JobKind identifies which worker handler processes a Job (docs/modules/jobs/
// models.JobKind). Adding a new kind requires registering it in
// docs/modules/jobs/ first (SCL-first) before a consumer WI implements the
// handler.
type JobKind string

const (
	// KindNoopEcho is the core-runtime smoke-test job kind.
	KindNoopEcho           JobKind = "noop_echo"
	KindUserImportPreview  JobKind = "user_import_preview"
	KindUserImportApply    JobKind = "user_import_apply"
	KindGroupImportPreview JobKind = "group_import_preview"
	KindGroupImportApply   JobKind = "group_import_apply"
	// KindGroupMembershipImport* は per-group membership CSV の preview/apply。
	// Group 本体の import とは対象も語彙も違うため別の kind とする。
	KindGroupMembershipImportPreview JobKind = "group_membership_import_preview"
	KindGroupMembershipImportApply   JobKind = "group_membership_import_apply"
	KindDynamicGroupReconcile        JobKind = "dynamic_group_reconcile"
	// KindDataKeyReencryption is the DataKeys re-encryption job
	// (docs/modules/data-keys/): it drives a registered
	// FieldMigrator through pending rows onto a tenant's active
	// DataEncryptionKey version.
	KindDataKeyReencryption JobKind = "data_key_reencryption"
)

// ExecutionLane is the execution-lane vocabulary
// (docs/modules/jobs/ models.ExecutionLane). A JobKind is assigned
// exactly one lane at registration; enqueue callers cannot choose it.
type ExecutionLane string

const (
	LaneLatencySensitive ExecutionLane = "latency_sensitive"
	LaneDefault          ExecutionLane = "default"
	LaneBulk             ExecutionLane = "bulk"
)

func (l ExecutionLane) Valid() bool {
	switch l {
	case LaneLatencySensitive, LaneDefault, LaneBulk:
		return true
	}
	return false
}

// kindLanes holds every registered JobKind's ExecutionLane, both the
// built-in kinds (registered by this package's init below) and
// extension kinds (registered by the owning module via
// RegisterKind). A JobKind is Valid() only once it has a registered lane
// : "未割当の JobKind は拒否する" is enforced by construction rather
// than as a separate check.
var kindLanes sync.Map // map[JobKind]ExecutionLane

func init() {
	RegisterKind(KindNoopEcho, LaneDefault)
	RegisterKind(KindUserImportPreview, LaneBulk)
	RegisterKind(KindUserImportApply, LaneBulk)
	RegisterKind(KindGroupImportPreview, LaneBulk)
	RegisterKind(KindGroupImportApply, LaneBulk)
	RegisterKind(KindGroupMembershipImportPreview, LaneBulk)
	RegisterKind(KindGroupMembershipImportApply, LaneBulk)
	RegisterKind(KindDynamicGroupReconcile, LaneBulk)
	RegisterKind(KindDataKeyReencryption, LaneBulk)
}

// RegisterKind declares a context-owned job kind and the ExecutionLane it
// runs in. The Jobs context owns the durable queue and lane
// vocabulary, while the caller owns the handler vocabulary; this prevents
// feature-specific kinds from accumulating in Jobs. RegisterKind panics if
// lane is not a valid ExecutionLane, or if kind was already registered with a
// different lane (a programmer error caught at startup); re-registering the
// same kind with the same lane is idempotent.
func RegisterKind(kind JobKind, lane ExecutionLane) {
	if kind == "" {
		return
	}
	if !lane.Valid() {
		panic(fmt.Sprintf("jobs: cannot register JobKind %q with invalid ExecutionLane %q", kind, lane))
	}
	if existing, loaded := kindLanes.LoadOrStore(kind, lane); loaded && existing != lane {
		panic(fmt.Sprintf("jobs: JobKind %q already registered with ExecutionLane %q, cannot re-register with %q", kind, existing, lane))
	}
}

// RegisteredKinds は、登録済みのすべての JobKind を名前の順に返す。
// worker が実行できない種類を残していないかを、ハンドラーの登録と突き合わせるために使う。
func RegisteredKinds() []JobKind {
	var kinds []JobKind
	kindLanes.Range(func(key, _ any) bool {
		if kind, ok := key.(JobKind); ok {
			kinds = append(kinds, kind)
		}
		return true
	})
	slices.Sort(kinds)
	return kinds
}

// LaneFor returns the ExecutionLane registered for kind, or
// (\"\", false) if kind has no registration.
func LaneFor(kind JobKind) (ExecutionLane, bool) {
	v, ok := kindLanes.Load(kind)
	if !ok {
		return "", false
	}
	lane, ok := v.(ExecutionLane)
	return lane, ok
}

// Valid reports whether kind has been registered with an ExecutionLane
// (every valid JobKind has exactly one lane).
func (k JobKind) Valid() bool {
	_, ok := LaneFor(k)
	return ok
}

// JobLifecycleEvent is a JobLifecycle state machine event.
type JobLifecycleEvent string

const (
	EventClaim    JobLifecycleEvent = "Claim"
	EventComplete JobLifecycleEvent = "Complete"
	EventFail     JobLifecycleEvent = "Fail"
	EventRetry    JobLifecycleEvent = "Retry"
	EventCancel   JobLifecycleEvent = "Cancel"
)

type jobTransition struct {
	From  JobStatus
	Event JobLifecycleEvent
	To    JobStatus
}

// jobTransitions は SCL の states.JobLifecycle.transitions と一致させる。
var jobTransitions = []jobTransition{
	{StatusQueued, EventClaim, StatusRunning},
	{StatusRunning, EventComplete, StatusSucceeded},
	{StatusRunning, EventFail, StatusFailed},
	{StatusRunning, EventRetry, StatusQueued},
	{StatusQueued, EventCancel, StatusCanceled},
	{StatusRunning, EventCancel, StatusCanceled},
}

// TransitionJobLifecycle applies event to from and returns the resulting status,
// or an error if the transition is not declared in docs/modules/jobs/
// states.JobLifecycle.
func TransitionJobLifecycle(from JobStatus, event JobLifecycleEvent) (JobStatus, error) {
	for _, t := range jobTransitions {
		if t.From == from && t.Event == event {
			return t.To, nil
		}
	}
	return "", fmt.Errorf("jobs: no transition from %q on event %q", from, event)
}

// IsJobLifecycleTerminal reports whether s is one of JobLifecycle's terminal
// states (JobTerminalStateIsImmutable).
func IsJobLifecycleTerminal(s JobStatus) bool {
	switch s {
	case StatusSucceeded, StatusFailed, StatusCanceled:
		return true
	}
	return false
}

// DefaultBackoffBase and DefaultBackoffCap are the default retry backoff
// parameters: exponential starting at 30s, capped at 30 minutes.
const (
	DefaultBackoffBase = 30 * time.Second
	DefaultBackoffCap  = 30 * time.Minute
)

// DefaultMaxAttempts is the default attempt budget applied when
// EnqueueJob does not specify one; a JobKind's handler registration may
// override it per kind.
const DefaultMaxAttempts = 5

// NextRetryRunAt は失敗後の試行回数から上限を計算する。randomDelay は
// 0 以上上限以下の待ち時間を返す。base と maxBackoff は正の値を渡す。
func NextRetryRunAt(now time.Time, attempts int, base, maxBackoff time.Duration, randomDelay func(time.Duration) time.Duration) time.Time {
	if attempts < 1 {
		attempts = 1
	}
	delay := base
	for i := 1; i < attempts; i++ {
		if delay >= maxBackoff-delay {
			delay = maxBackoff
			break
		}
		delay *= 2
	}
	if delay > maxBackoff {
		delay = maxBackoff
	}
	return now.Add(randomDelay(delay))
}

// JobProgress is an optional progress snapshot a handler may report while Running
// (docs/modules/jobs/ models.JobProgress). No interface writes it yet in this
// WI's core runtime; a future consumer WI adds one via SCL when needed.
type JobProgress struct {
	Percent   *int
	Message   *string
	UpdatedAt time.Time
}

// Job is the Jobs module entity (docs/modules/jobs/ models.Job).
type Job struct {
	ID          string
	TenantID    string
	Kind        JobKind
	Lane        ExecutionLane
	Status      JobStatus
	Params      json.RawMessage
	Result      json.RawMessage
	Error       *string
	Attempts    int
	MaxAttempts int
	// DedupKey, when set, is unique per TenantID among non-terminal Jobs
	// (JobHandlerIdempotency).
	DedupKey       *string
	Progress       *JobProgress
	LeaseOwner     *string
	LeaseExpiresAt *time.Time
	RunAt          time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	// TraceParent は、投入のスパンを指す W3C の traceparent である。業務の入力ではないので、
	// ハンドラーは使わず、管理 API は返さない。空なら投入のトレースがない。
	TraceParent string
}
