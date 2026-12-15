package cimd_http

import (
	"context"
	"time"

	clientports "github.com/ambi/idmagic/backend/oauth2/client/ports"
	clientdomain "github.com/ambi/idmagic/backend/oauth2/internal/client/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// DocumentFetcher は文書を取得し、プロトコルで使うクライアント設定に変換する。
type DocumentFetcher interface {
	Fetch(ctx context.Context, clientIDURL string) (*clientdomain.OAuth2Client, error)
}

// ClientRepositoryWithCIMD は、プロトコルでクライアントを参照するときに、
// 同じテナントのアプリケーションとして許可した文書を解決する。保存側には許可の設定を持つ。
type ClientRepositoryWithCIMD struct {
	clientports.OAuth2ClientRepository
	Fetcher DocumentFetcher
	Emit    func(spec.DomainEvent)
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
	if client == nil || client.ApplicationID == "" {
		r.reject(tenantID, clientID, "client id metadata document is not allowed")
		return nil, nil //nolint:nilnil // 許可のない URL は未知のクライアントとして扱う（REQ-OAUTH2-118）。
	}
	resolved, fetchErr := r.Fetcher.Fetch(ctx, clientID)
	if fetchErr != nil {
		r.reject(tenantID, clientID, fetchErr.Error())
		return nil, nil //nolint:nilnil // 取得に失敗した URL は未知のクライアントとして扱う。
	}
	r.emit(&clientdomain.ClientIdMetadataDocumentResolved{
		At: time.Now().UTC(), TenantID: tenantID, ClientID: clientID,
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
		At: time.Now().UTC(), TenantID: tenantID, ClientID: clientID, Reason: reason,
	})
}

func (r *ClientRepositoryWithCIMD) emit(event spec.DomainEvent) {
	if r.Emit != nil {
		r.Emit(event)
	}
}
