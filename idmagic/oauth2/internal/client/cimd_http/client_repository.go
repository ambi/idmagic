package cimd_http

import (
	"context"

	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	clientdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/client/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// DocumentFetcher は文書を取得し、プロトコルで使うクライアント設定に変換する。
type DocumentFetcher interface {
	Fetch(ctx context.Context, clientIDURL string) (*clientdomain.OAuth2Client, error)
}

// ClientRepositoryWithCIMD は、プロトコルでクライアントを参照するときに、
// 同じテナントのアプリケーションか Agent のクライアントとして許可した文書を解決する。保存側には許可の設定を持つ。
type ClientRepositoryWithCIMD struct {
	clientports.OAuth2ClientRepository
	Fetcher DocumentFetcher
	// AgentBound は、クライアントが Agent に束縛されているかを返す。nil なら、アプリケーションとして許可した
	// 文書だけを解決する。
	AgentBound func(ctx context.Context, tenantID, clientID string) (bool, error)
	Emit       func(spec.DomainEvent)
}

// allowed は、許可の行がアプリケーションか Agent のどちらかに結び付いているかを返す。どちらにも結び付かない
// 行は、割当を確かめる相手がないので解決しない。Agent との束縛を解くと、この条件で使えなくなる。
func (r *ClientRepositoryWithCIMD) allowed(ctx context.Context, tenantID string, client *clientdomain.OAuth2Client) (bool, error) {
	if client == nil {
		return false, nil
	}
	if client.ApplicationID != "" {
		return true, nil
	}
	if r.AgentBound == nil {
		return false, nil
	}
	return r.AgentBound(ctx, tenantID, client.ClientID)
}

func (r *ClientRepositoryWithCIMD) FindByID(ctx context.Context, tenantID, clientID string) (*clientdomain.OAuth2Client, error) {
	client, err := r.OAuth2ClientRepository.FindByID(ctx, tenantID, clientID)
	if err != nil {
		return nil, err
	}
	if client != nil && !client.MetadataDocument {
		return client, nil
	}
	if !clientdomain.IsClientIDMetadataDocumentURL(clientID) {
		return nil, nil //nolint:nilnil // URL の形を満たさない ID は未知のクライアントとして扱う。
	}
	allowed, err := r.allowed(ctx, tenantID, client)
	if err != nil {
		return nil, err
	}
	if !allowed {
		r.reject(tenantID, clientID, "client id metadata document is not allowed")
		return nil, nil //nolint:nilnil // 許可のない URL は未知のクライアントとして扱う（REQ-OAUTH2-118）。
	}
	resolved, fetchErr := r.Fetcher.Fetch(ctx, clientID)
	if fetchErr != nil {
		r.reject(tenantID, clientID, fetchErr.Error())
		return nil, nil //nolint:nilnil // 取得に失敗した URL は未知のクライアントとして扱う。
	}
	r.emit(&clientdomain.ClientIdMetadataDocumentResolved{
		At: clock.Now(), TenantID: tenantID, ClientID: clientID,
	})
	return allowedDocumentClient(client, resolved), nil
}

// allowedDocumentClient は、キャッシュされる文書の値を複製し、
// テナントごとの許可で決まるスコープ上限とアプリケーションを重ねる。
func allowedDocumentClient(allowance, resolved *clientdomain.OAuth2Client) *clientdomain.OAuth2Client {
	out := *resolved
	out.TenantID = allowance.TenantID
	out.ApplicationID = allowance.ApplicationID
	out.Scope = allowance.Scope
	out.MetadataDocument = true
	out.FirstParty = false
	out.CreatedAt, out.UpdatedAt = allowance.CreatedAt, allowance.UpdatedAt
	return &out
}

func (r *ClientRepositoryWithCIMD) reject(tenantID, clientID, reason string) {
	r.emit(&clientdomain.ClientIdMetadataDocumentRejected{
		At: clock.Now(), TenantID: tenantID, ClientID: clientID, Reason: reason,
	})
}

func (r *ClientRepositoryWithCIMD) emit(event spec.DomainEvent) {
	if r.Emit != nil {
		r.Emit(event)
	}
}
