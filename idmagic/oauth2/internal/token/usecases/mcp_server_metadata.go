package usecases

import (
	"context"
	"errors"
	"net/http"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/protocol/resourcemetadata"
)

// メタデータの取得の上限は REQ-OAUTH2-137 が定める。
const (
	mcpServerMetadataLimit   = 64 << 10
	mcpServerMetadataTimeout = 5 * time.Second
)

// ErrMcpServerMetadataInvalid は、MCP サーバーのメタデータを読めないか、別の resource のものであることを表す。
var ErrMcpServerMetadataInvalid = errors.New("MCP server metadata is invalid")

// McpServerRequiresDPoP は、公開された MCP サーバーがメタデータで DPoP の束縛を必須と宣言しているかを返す
// (REQ-OAUTH2-137)。読めないか宣言がなければ偽を返す。
func McpServerRequiresDPoP(ctx context.Context, fetcher oauthports.McpServerFetcher, resource string) bool {
	body, err := readMcpServerMetadata(ctx, fetcher, resource)
	return err == nil && oauthdomain.DeclaresDPoPRequired(body, resource)
}

// DiscoverMcpServerScopes は、公開された MCP サーバーがメタデータで宣言したスコープを返す (REQ-OAUTH2-144)。
// 読めないか、メタデータの resource が一致しなければ ErrMcpServerMetadataInvalid を返す。
func DiscoverMcpServerScopes(ctx context.Context, fetcher oauthports.McpServerFetcher, resource string) ([]string, error) {
	body, err := readMcpServerMetadata(ctx, fetcher, resource)
	if err != nil {
		return nil, err
	}
	scopes, ok := oauthdomain.DeclaredMcpScopes(body, resource)
	if !ok {
		return nil, ErrMcpServerMetadataInvalid
	}
	return scopes, nil
}

// readMcpServerMetadata は、資格情報を送らずにメタデータの本文を読む。path を継いだ URL から順に GET し、
// 404 のときだけ次の URL を試す。
func readMcpServerMetadata(ctx context.Context, fetcher oauthports.McpServerFetcher, resource string) ([]byte, error) {
	// ループバックの HTTP を実際に読むかは、発行者に応じて fetcher が決める。
	if fetcher == nil || oauthdomain.ValidateMcpUpstreamURL(resource) != nil && !oauthdomain.IsLoopbackHTTPURL(resource) {
		return nil, ErrMcpServerMetadataInvalid
	}
	urls, err := resourcemetadata.URLs(resource)
	if err != nil {
		return nil, ErrMcpServerMetadataInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, mcpServerMetadataTimeout)
	defer cancel()
	for _, target := range urls {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
		if err != nil {
			return nil, ErrMcpServerMetadataInvalid
		}
		request.Header.Set("Accept", "application/json")
		status, body, err := fetcher.Do(request, mcpServerMetadataLimit)
		if err == nil && status == http.StatusNotFound {
			continue
		}
		if err != nil || status != http.StatusOK {
			return nil, ErrMcpServerMetadataInvalid
		}
		return body, nil
	}
	return nil, ErrMcpServerMetadataInvalid
}
