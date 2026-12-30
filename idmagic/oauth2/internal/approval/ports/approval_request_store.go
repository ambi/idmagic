package ports

import (
	"context"
	"time"

	approvaldomain "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// StartOutcome is what StartForResourceServer did.
type StartOutcome int

const (
	// StartCreated saved the new request.
	StartCreated StartOutcome = iota
	// StartExisting returned a pending request for the same operation and saved nothing.
	StartExisting
	// StartLimited saved nothing because the user holds the maximum of pending requests.
	StartLimited
)

// ApprovalRequestStore persists approval decisions and indexes auth_req_id by digest only.
type ApprovalRequestStore interface {
	// Create は新しい承認要求を保存する。同じ識別子の行があれば失敗し、その行を変えない。
	Create(ctx context.Context, rec *approvaldomain.ApprovalRequest) error
	FindByID(ctx context.Context, id string) (*approvaldomain.ApprovalRequest, error)
	FindByAuthReqIDHash(ctx context.Context, hash string) (*approvaldomain.ApprovalRequest, error)
	// ListPendingForUser returns undecided, unexpired requests for the subject.
	// ListPendingForUser は userID の保留中で、now で期限内の要求を返す。
	ListPendingForUser(ctx context.Context, userID string, now time.Time) ([]*approvaldomain.ApprovalRequest, error)
	// RecordPoll atomically updates transport polling bookkeeping without changing the decision state.
	RecordPoll(ctx context.Context, authReqIDHash string, now time.Time) (*approvaldomain.ApprovalRequest, bool, error)
	// Expire atomically moves a pending or approved request to Expired.
	Expire(ctx context.Context, authReqIDHash string, now time.Time) (*approvaldomain.ApprovalRequest, error)
	// Decide atomically changes a still-pending, unexpired request owned by userID.
	// A nil result means the compare-and-set condition no longer holds.
	Decide(ctx context.Context, id, userID string, event spec.ApprovalRequestEvent, now time.Time) (*approvaldomain.ApprovalRequest, error)
	// Consume advances only an approved request. Exactly one concurrent caller receives a result.
	Consume(ctx context.Context, authReqIDHash string, now time.Time) (*approvaldomain.ApprovalRequest, error)
	// ClaimUse records use on an unexpired request that has no use yet: a consumed CIBA request,
	// or an approved request a resource server started, which it moves to Consumed in the same
	// step. The bool reports whether this call recorded it; the returned record shows the
	// current holder. A nil record means the request is absent or no longer usable.
	ClaimUse(ctx context.Context, id string, use approvaldomain.ApprovalUse, now time.Time) (*approvaldomain.ApprovalRequest, bool, error)
	// StartForResourceServer saves a request a resource server started, unless the same user
	// already holds an unexpired pending request with the same client, agent, resource server and
	// operation digest, which it returns instead, or already holds maxPending unexpired pending
	// requests started by resource servers. The check and the save are one serialized step per user.
	StartForResourceServer(ctx context.Context, rec *approvaldomain.ApprovalRequest, maxPending int, now time.Time) (*approvaldomain.ApprovalRequest, StartOutcome, error)
	// DeleteAllForSub participates in the user-anonymization cascade.
	DeleteAllForSub(ctx context.Context, sub string) error
}
