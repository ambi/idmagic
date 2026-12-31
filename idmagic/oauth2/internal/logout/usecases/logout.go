package usecases

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	logoutdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/logout/domain"
	logoutports "github.com/ambi/idmagic/idmagic/oauth2/logout/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// EndedSession は、ログアウトで失効したログインセッションである。
type EndedSession struct {
	TenantID string
	Sid      string
	Subject  string
	Issuer   string
	At       time.Time
}

// RecordLogoutStores は、失効と同じトランザクションに参加する保存先である。
type RecordLogoutStores struct {
	ClientSessions logoutports.ClientSessionStore
	Clients        clientports.OAuth2ClientRepository
	Notifications  logoutports.LogoutNotificationStore
}

// RecordLogoutDeps は RecordLogoutNotifications の依存である。
type RecordLogoutDeps struct {
	// Isolate は、run が失敗したときに run の書き込みだけを取り消し、外側のトランザクションを続けられるようにする。
	Isolate func(ctx context.Context, run func(RecordLogoutStores) error) error
	NewID   func() (string, error)
}

// RecordLogoutNotifications は、session に参加した backchannel_logout_uri を持つクライアントごとに Pending の通知を残す。
// 配送のジョブは DispatchLogoutNotifications が投入する。
// 通知を残せないことを理由に失効を取り消さないので、失敗は記録し、残りのクライアントを続ける。
func RecordLogoutNotifications(ctx context.Context, deps RecordLogoutDeps, session EndedSession) {
	var participants []*logoutdomain.ClientSession
	if err := deps.Isolate(ctx, func(stores RecordLogoutStores) (err error) {
		participants, err = stores.ClientSessions.ListBySid(ctx, session.TenantID, session.Sid)
		return err
	}); err != nil {
		logging.Error(ctx, "oauth2: back-channel logout targets could not be read", "error", err, "sid", session.Sid)
		return
	}
	for _, participant := range participants {
		if err := deps.Isolate(ctx, func(stores RecordLogoutStores) error {
			return recordLogoutNotification(ctx, stores, deps.NewID, session, participant.ClientID)
		}); err != nil {
			logging.Error(ctx, "oauth2: back-channel logout notification could not be recorded", "error", err, "sid", session.Sid, "client_id", participant.ClientID)
		}
	}
}

func recordLogoutNotification(ctx context.Context, stores RecordLogoutStores, newID func() (string, error), session EndedSession, clientID string) error {
	client, err := stores.Clients.FindByID(ctx, session.TenantID, clientID)
	if err != nil {
		return fmt.Errorf("logout: find client: %w", err)
	}
	if client == nil || client.BackChannelLogoutURI == nil {
		return nil
	}
	alg, err := client.IDTokenSigningAlgorithm()
	if err != nil {
		return fmt.Errorf("logout: client signing algorithm: %w", err)
	}
	id, err := newID()
	if err != nil {
		return fmt.Errorf("logout: create notification id: %w", err)
	}
	jti, err := newID()
	if err != nil {
		return fmt.Errorf("logout: create logout token jti: %w", err)
	}
	return stores.Notifications.Create(ctx, &logoutdomain.LogoutNotification{
		ID: id, TenantID: session.TenantID, Sid: session.Sid, ClientID: client.ClientID,
		LogoutTokenJTI: jti, TargetURI: *client.BackChannelLogoutURI,
		State: logoutdomain.LogoutNotificationPending, CreatedAt: session.At,
		Subject: session.Subject, Issuer: session.Issuer, SigningAlgorithm: alg,
	})
}

// JobLinker は、投入したジョブを通知へ関連付ける。
type JobLinker interface {
	LinkJob(ctx context.Context, tenantID, id, jobID string) (bool, error)
}

// DispatchTransaction は、run が受け取る投入と関連付けを一つのトランザクションで確定する。
// run がエラーを返すと、ジョブと active_jobs の加算を残さずに同じエラーを返す。投入のイベントは確定の後に発行する。
type DispatchTransaction func(ctx context.Context, run func(jobsports.Enqueuer, JobLinker) error) error

// DispatchLogoutDeps は DispatchLogoutNotifications の依存である。
type DispatchLogoutDeps struct {
	Notifications logoutports.LogoutNotificationStore
	InTransaction DispatchTransaction
}

// errLinkedElsewhere は、別の worker が先に関連付けたので、自身の投入を巻き戻すことを表す。
var errLinkedElsewhere = errors.New("logout: the notification was linked by another worker")

// DispatchLogoutNotifications は、配送のジョブを持たない通知のジョブを limit 件まで投入し、投入した件数を返す。
// 失敗した通知は次の実行に残し、ほかの通知を続ける。失敗はまとめて返す。
// クォータで拒否されたテナントは、この実行の残りの通知を読み飛ばす。
func DispatchLogoutNotifications(ctx context.Context, deps DispatchLogoutDeps, limit int, now time.Time) (dispatched int, err error) {
	var after *logoutdomain.LogoutNotification
	var failures []error
	full := map[string]bool{}
	for dispatched < limit {
		page, err := deps.Notifications.ListUndispatched(ctx, after, limit)
		if err != nil {
			return dispatched, errors.Join(append(failures, fmt.Errorf("logout: list undispatched notifications: %w", err))...)
		}
		if len(page) == 0 {
			break
		}
		for _, notification := range page {
			after = notification
			if dispatched == limit {
				break
			}
			if full[notification.TenantID] {
				continue
			}
			err := dispatchLogoutNotification(ctx, deps.InTransaction, notification, now)
			if errors.Is(err, errLinkedElsewhere) {
				continue
			}
			if err != nil {
				_, full[notification.TenantID] = errors.AsType[*tenancydomain.QuotaExceededError](err)
				failures = append(failures, fmt.Errorf("logout: dispatch notification %s: %w", notification.ID, err))
				continue
			}
			dispatched++
		}
	}
	return dispatched, errors.Join(failures...)
}

func dispatchLogoutNotification(ctx context.Context, inTransaction DispatchTransaction, notification *logoutdomain.LogoutNotification, now time.Time) error {
	params, err := json.Marshal(logoutports.BackChannelLogoutJobParams{
		NotificationID: notification.ID, Subject: notification.Subject, Issuer: notification.Issuer, SigningAlgorithm: notification.SigningAlgorithm,
	})
	if err != nil {
		return err
	}
	dedupKey := "logout-notification:" + notification.ID
	return inTransaction(ctx, func(jobs jobsports.Enqueuer, notifications JobLinker) error {
		job, err := jobs.Enqueue(ctx, jobsports.EnqueueInput{
			TenantID: notification.TenantID, Kind: logoutdomain.KindBackChannelLogoutDelivery, Params: params, DedupKey: &dedupKey,
		}, now)
		if err != nil {
			return err
		}
		linked, err := notifications.LinkJob(ctx, notification.TenantID, notification.ID, job.ID)
		if err == nil && !linked {
			return errLinkedElsewhere
		}
		return err
	})
}

type FrontChannelLogoutDeps struct {
	ClientSessions logoutports.ClientSessionStore
	Clients        clientports.OAuth2ClientRepository
}

func FrontChannelLogoutTargets(ctx context.Context, deps FrontChannelLogoutDeps, sid, issuer string) ([]logoutdomain.FrontChannelLogoutTarget, error) {
	if deps.ClientSessions == nil || deps.Clients == nil {
		return nil, errors.New("logout: incomplete front-channel dependencies")
	}
	tenantID := tenantports.TenantID(ctx)
	sessions, err := deps.ClientSessions.ListBySid(ctx, tenantID, sid)
	if err != nil {
		return nil, fmt.Errorf("logout: list client sessions: %w", err)
	}
	targets := make([]logoutdomain.FrontChannelLogoutTarget, 0, len(sessions))
	for _, session := range sessions {
		client, findErr := deps.Clients.FindByID(ctx, tenantID, session.ClientID)
		if findErr != nil {
			return nil, fmt.Errorf("logout: find client %q: %w", session.ClientID, findErr)
		}
		if client == nil || client.FrontChannelLogoutURI == nil {
			continue
		}
		iframeURI := *client.FrontChannelLogoutURI
		if client.FrontChannelLogoutSessionRequired {
			u, parseErr := url.Parse(iframeURI)
			if parseErr != nil {
				return nil, fmt.Errorf("logout: parse front-channel URI: %w", parseErr)
			}
			query := u.Query()
			query.Set("iss", issuer)
			query.Set("sid", sid)
			u.RawQuery = query.Encode()
			iframeURI = u.String()
		}
		targets = append(targets, logoutdomain.FrontChannelLogoutTarget{ClientID: client.ClientID, IframeURI: iframeURI})
	}
	return targets, nil
}

type BackChannelLogoutHandlerDeps struct {
	Notifications logoutports.LogoutNotificationStore
	Signer        logoutports.LogoutTokenSigner
	Client        logoutports.BackChannelLogoutClient
	Now           func() time.Time
}

func BackChannelLogoutHandler(deps BackChannelLogoutHandlerDeps) func(context.Context, *jobsdomain.Job) (json.RawMessage, error) {
	return func(ctx context.Context, job *jobsdomain.Job) (json.RawMessage, error) {
		if deps.Notifications == nil || deps.Signer == nil || deps.Client == nil {
			return nil, errors.New("logout: incomplete delivery dependencies")
		}
		var params logoutports.BackChannelLogoutJobParams
		if err := json.Unmarshal(job.Params, &params); err != nil {
			return nil, fmt.Errorf("logout: decode job params: %w", err)
		}
		notification, err := deps.Notifications.FindByID(ctx, job.TenantID, params.NotificationID)
		if err != nil {
			return nil, fmt.Errorf("logout: find notification: %w", err)
		}
		if notification == nil {
			return nil, errors.New("logout: notification not found")
		}
		if notification.State != logoutdomain.LogoutNotificationPending {
			return json.RawMessage("{}"), nil
		}
		now := clock.Now()
		if deps.Now != nil {
			now = deps.Now().UTC()
		}
		token, deliveryErr := deps.Signer.SignLogoutToken(ctx, logoutports.LogoutTokenInput{Issuer: params.Issuer, Subject: params.Subject, Audience: notification.ClientID, Sid: notification.Sid, JTI: notification.LogoutTokenJTI, IssuedAt: now, SigningAlgorithm: params.SigningAlgorithm})
		if deliveryErr == nil {
			deliveryErr = deps.Client.Deliver(ctx, notification.TargetURI, token)
		}
		notification.Attempts = int64(job.Attempts)
		if deliveryErr != nil {
			message := deliveryErr.Error()
			notification.LastError = &message
			if job.Attempts >= job.MaxAttempts {
				notification.State, err = logoutdomain.TransitionLogoutNotification(notification.State, logoutdomain.LogoutNotificationExhaust)
				if err != nil {
					return nil, err
				}
			}
			recorded, err := deps.Notifications.RecordAttempt(ctx, notification)
			if err != nil {
				return nil, fmt.Errorf("logout: save failed notification: %w", err)
			}
			if !recorded {
				// 別の試行が先に結果を確定したので、この失敗でジョブを再試行させない。
				return json.RawMessage("{}"), nil
			}
			return nil, deliveryErr
		}
		notification.State, err = logoutdomain.TransitionLogoutNotification(notification.State, logoutdomain.LogoutNotificationDeliver)
		if err != nil {
			return nil, err
		}
		notification.LastError = nil
		notification.DeliveredAt = &now
		if _, err := deps.Notifications.RecordAttempt(ctx, notification); err != nil {
			return nil, fmt.Errorf("logout: save delivered notification: %w", err)
		}
		return json.RawMessage("{}"), nil
	}
}
