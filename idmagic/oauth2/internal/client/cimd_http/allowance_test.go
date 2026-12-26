package cimd_http

import (
	"context"

	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	clientmemory "github.com/ambi/idmagic/idmagic/oauth2/internal/client/db_memory"
	clientdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/client/domain"
)

// allowEveryDocument は、URL の形の client_id をすべて管理者が許可した文書として返す登録簿である。
// 文書の取得と検証の規則を調べるテストが、URL ごとに許可の行を置かずに済むようにする。
type allowEveryDocument struct {
	clientports.OAuth2ClientRepository
}

func newAllowEveryDocument() allowEveryDocument {
	return allowEveryDocument{OAuth2ClientRepository: clientmemory.NewClientRepository()}
}

func (r allowEveryDocument) FindByID(_ context.Context, tenantID, clientID string) (*clientdomain.OAuth2Client, error) {
	if !clientdomain.IsClientIDMetadataDocumentURL(clientID) {
		return nil, nil //nolint:nilnil // the registry has nothing else
	}
	return &clientdomain.OAuth2Client{
		TenantID: tenantID, ClientID: clientID, ApplicationID: "allowed-application", MetadataDocument: true, Scope: "openid profile offline_access",
	}, nil
}
