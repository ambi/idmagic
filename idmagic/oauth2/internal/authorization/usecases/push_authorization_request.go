// /par (RFC 9126 Pushed Authorization Request)
package usecases

import (
	"context"
	"strings"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// PARRequestURIPrefix は PAR が発行する request_uri の接頭辞 (RFC 9126 §2.2)。認可要求は、
// これで始まらない request_uri を request object の参照として扱う。
const PARRequestURIPrefix = "urn:ietf:params:oauth:request_uri:"

type PARInput struct {
	ClientID   string
	Parameters map[string]string
	// Resource は RFC 8707 resource indicator。form の resource は複数指定され得るため
	// Parameters (単一値に平坦化済み) とは別に slice で受ける。
	Resource []string
}

type PARResult struct {
	RequestURI string
	ExpiresIn  int
}

type PARDeps struct {
	ClientRepo            oauthports.OAuth2ClientRepository
	Store                 oauthports.PARStore
	AuthzDetailTypeRepo   oauthports.AuthorizationDetailTypeRepository
	McpResourceServerRepo oauthports.McpResourceServerRepository
	Emit                  func(spec.DomainEvent)
}

func PushAuthorizationRequest(ctx context.Context, deps PARDeps, in PARInput, now time.Time) (*PARResult, error) {
	if now.IsZero() {
		now = clock.Now()
	}
	tenantID := tenantports.TenantID(ctx)
	client, err := deps.ClientRepo.FindByID(ctx, tenantID, in.ClientID)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, NewOAuthError("invalid_client", "unknown client_id")
	}
	// OIDC Core §6.1: 保存すると /authorize で初めて拒否されるので、push の時点で拒否する。
	if _, ok := in.Parameters["request"]; ok {
		return nil, NewOAuthError("request_not_supported", "request objects are not supported")
	}
	// RFC 9126 §2.1: PAR の要求は request_uri を含めてはならない。保存すると、/authorize が
	// 組み直した要求に別の request_uri が残る。
	if _, ok := in.Parameters["request_uri"]; ok {
		return nil, NewOAuthError("invalid_request", "request_uri must not be sent to the pushed authorization request endpoint")
	}
	// RFC 9396 — authorization_details があれば push 時点で fail-closed 検証する。
	if _, err := acceptAuthorizationDetails(ctx, deps.AuthzDetailTypeRepo, deps.Emit, detailsRequest{
		ClientID: in.ClientID, Raw: in.Parameters["authorization_details"], Now: now,
	}); err != nil {
		return nil, err
	}
	// RFC 8707 resource indicator — push 時点で早期に fail-closed 検証する。
	// 確定検証は /authorize 消費時・/token 発行時にも再度行う (registry 状態変化への防御)。
	if _, err := ResolveResourceIndicator(ctx, deps.McpResourceServerRepo, tenantID, in.Resource, strings.Fields(in.Parameters["scope"])); err != nil {
		emit(deps.Emit, &oauthdomain.ResourceAudienceRejected{At: now, TenantID: tenantID, ClientID: in.ClientID, Reason: errorCode(err)})
		return nil, err
	}
	id, err := generateOpaqueToken()
	if err != nil {
		return nil, err
	}
	requestURI := PARRequestURIPrefix + id
	rec := &oauthdomain.PARRecord{
		TenantID:   tenantID,
		RequestURI: requestURI,
		ClientID:   in.ClientID,
		Parameters: in.Parameters,
		IssuedAt:   now,
		ExpiresAt:  now.Add(90 * time.Second), // RFC 9126 §4 推奨上限
	}
	if err := rec.Validate(); err != nil {
		return nil, err
	}
	if err := deps.Store.Create(ctx, rec); err != nil {
		return nil, err
	}
	emit(deps.Emit, &oauthdomain.PARStored{At: now, TenantID: tenantID, RequestURI: requestURI, ClientID: in.ClientID})
	return &PARResult{RequestURI: requestURI, ExpiresIn: 90}, nil
}
