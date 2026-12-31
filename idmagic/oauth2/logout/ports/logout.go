package ports

import (
	"context"
	"time"

	logoutdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/logout/domain"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
)

type ClientSessionStore interface {
	// Upsert は参加を記録する。すでにあれば、最後にトークンを発行した時刻だけを進める。
	Upsert(ctx context.Context, session *logoutdomain.ClientSession) error
	ListBySid(ctx context.Context, tenantID, sid string) ([]*logoutdomain.ClientSession, error)
}

type LogoutNotificationStore interface {
	// Create は新しい通知を記録する。同じ ID の通知があれば失敗し、その通知を変えない。
	Create(ctx context.Context, notification *logoutdomain.LogoutNotification) error
	// ListUndispatched は、配送のジョブをまだ持たない Pending の通知を、全テナントから作成の順に limit 件まで返す。
	// after より後の通知だけを返す。先頭から読むときは nil を渡す。
	ListUndispatched(ctx context.Context, after *logoutdomain.LogoutNotification, limit int) ([]*logoutdomain.LogoutNotification, error)
	// LinkJob は、ジョブをまだ持たない Pending の通知にだけ、配送のジョブの識別子を書く。
	// 主体はジョブの引数に渡っているので、同時に通知から消す。
	// 別の worker が先に関連付けていれば false を返し、通知を変えない。
	LinkJob(ctx context.Context, tenantID, id, jobID string) (bool, error)
	// RecordAttempt は配送の一回の試行の結果（状態、試行の回数、最後のエラー、配送の時刻）を、通知が Pending の
	// ときだけ書く。別の試行が先に Delivered か Failed に確定していれば false を返し、その結果を変えない。
	RecordAttempt(ctx context.Context, notification *logoutdomain.LogoutNotification) (bool, error)
	FindByID(ctx context.Context, tenantID, id string) (*logoutdomain.LogoutNotification, error)
}

type LogoutTokenInput struct {
	Issuer           string
	Subject          string
	Audience         string
	Sid              string
	JTI              string
	IssuedAt         time.Time
	SigningAlgorithm signingdomain.SignatureAlgorithm
}

type LogoutTokenSigner interface {
	SignLogoutToken(ctx context.Context, input LogoutTokenInput) (string, error)
}

type BackChannelLogoutClient interface {
	Deliver(ctx context.Context, targetURI, logoutToken string) error
}

type BackChannelLogoutJobParams struct {
	NotificationID   string                           `json:"notification_id"`
	Subject          string                           `json:"sub"`
	Issuer           string                           `json:"iss"`
	SigningAlgorithm signingdomain.SignatureAlgorithm `json:"id_token_signed_response_alg,omitempty"`
}
