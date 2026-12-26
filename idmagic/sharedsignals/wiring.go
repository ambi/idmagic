package sharedsignals

import (
	"context"
	"time"

	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	"github.com/ambi/idmagic/idmagic/sharedsignals/internal/db_memory"
	"github.com/ambi/idmagic/idmagic/sharedsignals/internal/db_postgres"
	"github.com/ambi/idmagic/idmagic/sharedsignals/internal/handlers_http"
	"github.com/ambi/idmagic/idmagic/sharedsignals/internal/push_http"
	"github.com/ambi/idmagic/idmagic/sharedsignals/internal/sign_jose"
	ssusecases "github.com/ambi/idmagic/idmagic/sharedsignals/internal/usecases"
	"github.com/ambi/idmagic/idmagic/sharedsignals/internal/verify_jose"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/jackc/pgx/v5"

	"github.com/labstack/echo/v5"
)

func NewAgentRevocationEpochRepository() ssports.AgentRevocationEpochRepository {
	return db_memory.NewAgentRevocationEpochRepository()
}

// NewUserRevocationEpochRepository はメモリの User の失効エポックを返す。
func NewUserRevocationEpochRepository() ssports.UserRevocationEpochRepository {
	return db_memory.NewUserRevocationEpochRepository()
}

func NewSsfStreamRepository() ssports.SsfStreamRepository { return db_memory.NewSsfStreamRepository() }

func NewSsfTransmitterConfigRepository() ssports.SsfTransmitterConfigRepository {
	return db_memory.NewSsfTransmitterConfigRepository()
}

func NewSsfReceiverConfigRepository() ssports.SsfReceiverConfigRepository {
	return db_memory.NewSsfReceiverConfigRepository()
}

func NewSecurityEventDeliveryRepository() ssports.SecurityEventDeliveryRepository {
	return db_memory.NewSecurityEventDeliveryRepository()
}

func NewReceivedSecurityEventRepository() ssports.ReceivedSecurityEventRepository {
	return db_memory.NewReceivedSecurityEventRepository()
}

func NewMemoryModule() Module {
	streams, deliveries := db_memory.NewLinkedRepositories()
	return Module{
		RevocationEpochRepo: NewAgentRevocationEpochRepository(), UserRevocationEpochRepo: NewUserRevocationEpochRepository(), StreamRepo: streams,
		TransmitterConfigRepo: NewSsfTransmitterConfigRepository(), ReceiverConfigRepo: NewSsfReceiverConfigRepository(),
		DeliveryRepo: deliveries, ReceivedEventRepo: NewReceivedSecurityEventRepository(),
	}
}

func NewPostgresModule(pool sharedpg.DB) Module {
	return Module{
		RevocationEpochRepo:     &db_postgres.AgentRevocationEpochRepository{Pool: pool},
		UserRevocationEpochRepo: &db_postgres.UserRevocationEpochRepository{Pool: pool},
		StreamRepo:              &db_postgres.SsfStreamRepository{Pool: pool},
		TransmitterConfigRepo:   &db_postgres.SsfTransmitterConfigRepository{Pool: pool},
		ReceiverConfigRepo:      &db_postgres.SsfReceiverConfigRepository{Pool: pool},
		DeliveryRepo:            &db_postgres.SecurityEventDeliveryRepository{Pool: pool},
		ReceivedEventRepo:       &db_postgres.ReceivedSecurityEventRepository{Pool: pool},
	}
}

func (m Module) AgentRevocationReactor(agents agentports.AgentRepository, emit func(spec.DomainEvent)) *ssusecases.AgentRevocationReactor {
	return ssusecases.NewAgentRevocationReactor(ssusecases.RevocationReactorDeps{
		EpochRepo: m.RevocationEpochRepo, UserEpochRepo: m.UserRevocationEpochRepo, AgentRepo: agents,
		Projector: ssusecases.ProjectorDeps{StreamRepo: m.StreamRepo, DeliveryRepo: m.DeliveryRepo}, Emit: emit,
	})
}

// ProjectAccountLifecycle は RISC の利用者状態変更を購読中の送信先に配送する。
func (m Module) ProjectAccountLifecycle(ctx context.Context, tenantID, userID string, kind ssdomain.CaepEventType, at time.Time) error {
	return ssusecases.ProjectAccountLifecycle(ctx, ssusecases.ProjectorDeps{StreamRepo: m.StreamRepo, DeliveryRepo: m.DeliveryRepo}, tenantID, userID, kind, at)
}

type RouteDeps struct {
	support.Deps
	*support.Authenticator
	AgentRepo   agentports.AgentRepository
	QuotaRepo   tenantports.QuotaRepository
	JWKResolver *tokens_jose.JWKResolver
	// Users と EndUserSessions は、受理した SET の主体を User として反映する。
	Users           userports.UserRepository
	EndUserSessions func(ctx context.Context, userID string) error
	// ClientScopes は、受信側が作るストリームの許可を要求ごとに確かめる。
	ClientScopes ClientScopes
	Emit         func(spec.DomainEvent) error
}

func (m Module) RegisterRoutes(g *echo.Group, d RouteDeps) {
	handlers_http.RegisterRoutes(g, handlers_http.Deps{
		Deps: d.Deps, Authenticator: d.Authenticator,
		StreamRepo: m.StreamRepo, TransmitterConfigRepo: m.TransmitterConfigRepo,
		ReceiverConfigRepo: m.ReceiverConfigRepo, DeliveryRepo: m.DeliveryRepo,
		ReceivedEventRepo: m.ReceivedEventRepo, EpochRepo: m.RevocationEpochRepo, UserEpochRepo: m.UserRevocationEpochRepo,
		Users: d.Users, EndUserSessions: d.EndUserSessions,
		AgentRepo: d.AgentRepo, Verifier: &verify_jose.Verifier{JWKResolver: d.JWKResolver},
		QuotaRepo: d.QuotaRepo, CheckDeliveryEndpoint: m.CheckDeliveryEndpoint, ClientScopes: d.ClientScopes, Emit: d.Emit,
	})
}

// RegisterPathMetadata は、発行者のホストとパスの間に挟む URL の設定メタデータを公開する。
func (m Module) RegisterPathMetadata(g *echo.Group, d support.Deps) {
	handlers_http.RegisterPathMetadata(g, handlers_http.Deps{Deps: d})
}

// WithDeliveryEndpointCheck は登録時の配送先の検査に、接続時と同じ解決先の検査を使う。
func (m Module) WithDeliveryEndpointCheck() Module {
	m.CheckDeliveryEndpoint = push_http.NewHTTPSecurityEventPusher().CheckDestination
	return m
}

// ClientScopes は登録済みのクライアントに許可しているスコープを返す。クライアントがなければ nil を返す。
type ClientScopes = ssusecases.ClientScopes

// DeliverySources は、配送が試行のたびに引くほかのモジュールの値である。
type DeliverySources struct {
	Keys signingports.KeyStore
	// Issuer はテナントの発行者を返す。
	Issuer       func(ctx context.Context, tenantID string) (string, error)
	ClientScopes ClientScopes
}

// DeliveryProcessor は worker の配送のループの一周を返す。
func (m Module) DeliveryProcessor(sources DeliverySources, emit func(spec.DomainEvent) error) func(context.Context, time.Time, int) (int, error) {
	return m.DeliveryProcessorWithPusher(push_http.NewHTTPSecurityEventPusher(), sources, emit)
}

// DeliveryProcessorWithPusher は送信先を差し替えた配送のループの一周を返す。公開アドレスへの
// 接続の制限を受けない受信側で、組み立てを確かめるテストのためのものである。
func (m Module) DeliveryProcessorWithPusher(pusher ssports.SecurityEventPusher, sources DeliverySources, emit func(spec.DomainEvent) error) func(context.Context, time.Time, int) (int, error) {
	d := ssusecases.DeliverDeps{
		DeliveryRepo: m.DeliveryRepo, TransmitterConfigRepo: m.TransmitterConfigRepo, StreamRepo: m.StreamRepo,
		Pusher: pusher, Signer: &sign_jose.Signer{KeyStore: sources.Keys},
		IssuerFor: sources.Issuer, ClientScopes: sources.ClientScopes, Emit: emit,
	}
	return func(ctx context.Context, now time.Time, limit int) (int, error) {
		return ssusecases.ProcessDueDeliveries(ctx, d, now, limit)
	}
}

// AuditCapture は監査の記録から配送の内容を作る入力である。
type AuditCapture struct {
	EventID, EventType, TenantID string
	OccurredAt                   time.Time
	Payload                      map[string]any
}

func (c AuditCapture) event() ssdomain.AuditSetEvent {
	return ssdomain.NewAuditSetEvent(c.EventID, c.EventType, c.TenantID, c.OccurredAt, c.Payload)
}

// CaptureAuditEventInTx は監査の記録と同じ Tx で配送を作る（REQ-SHAREDSIGNALS-015）。
func CaptureAuditEventInTx(ctx context.Context, tx pgx.Tx, capture AuditCapture, now time.Time) error {
	return db_postgres.CaptureAuditEventInTx(ctx, tx, capture.event(), now)
}

// CaptureAuditEvent はメモリの保存先の経路で、監査の記録の追記と同時に配送を作る。
func (m Module) CaptureAuditEvent(ctx context.Context, capture AuditCapture, now time.Time) error {
	if !ssdomain.CapturableAuditType(capture.EventType) || capture.TenantID == "" {
		return nil
	}
	return ssusecases.CaptureAuditEvent(ctx, m.StreamRepo, m.DeliveryRepo, capture.event(), now)
}

// PurgeExpiredDeliveries は保持期間を過ぎた配送を、状態を問わず消す。
func (m Module) PurgeExpiredDeliveries(ctx context.Context, now time.Time) (int64, error) {
	return m.DeliveryRepo.PurgeCreatedBefore(ctx, now.Add(-ssdomain.DeliveryRetention))
}
