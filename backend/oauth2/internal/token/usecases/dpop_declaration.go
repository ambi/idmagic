package usecases

import (
	"context"
	"net/http"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp"
)

// メタデータの取得の上限は REQ-OAUTH2-137 が定める。
const (
	dpopDeclarationLimit   = 64 << 10
	dpopDeclarationTimeout = 5 * time.Second
)

// McpServerRequiresDPoP は、公開された MCP サーバーがメタデータで DPoP の束縛を必須と宣言しているかを返す
// (REQ-OAUTH2-137)。資格情報を送らず、読めないか宣言がなければ偽を返す。
func McpServerRequiresDPoP(ctx context.Context, fetcher oauthports.McpServerFetcher, resource string) bool {
	if fetcher == nil || oauthdomain.ValidateMcpUpstreamURL(resource) != nil {
		return false
	}
	urls, err := mcp.ProtectedResourceMetadataURLs(resource)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, dpopDeclarationTimeout)
	defer cancel()
	// path を継いだ URL から順に GET し、404 のときだけ次の URL を試す。
	for _, target := range urls {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
		if err != nil {
			return false
		}
		request.Header.Set("Accept", "application/json")
		status, body, err := fetcher.Do(request, dpopDeclarationLimit)
		if err == nil && status == http.StatusNotFound {
			continue
		}
		return err == nil && status == http.StatusOK && oauthdomain.DeclaresDPoPRequired(body, resource)
	}
	return false
}
