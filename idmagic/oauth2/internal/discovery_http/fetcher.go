// Package discovery_http は、管理者の操作で公開された MCP サーバーへ接続する外向きの HTTP を持つ
// (REQ-OAUTH2-137)。宛先の制限は safehttp に任せ、リダイレクトを追わず、本文の量を限る。
package discovery_http

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/security/safehttp"

	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
)

// RequestTimeout は一回の要求の期限である。取得全体の期限は呼び出し元の context が決める。
const RequestTimeout = 10 * time.Second

// ErrResponseTooLarge は本文が呼び出し元の上限を超えたことを表す。接続の失敗とは区別する。
var ErrResponseTooLarge = oauthports.ErrMcpResponseTooLarge

var _ oauthports.McpServerFetcher = (*Fetcher)(nil)

// Fetcher は一つの要求を送り、状態コードと上限までの本文を返す。
type Fetcher struct {
	client *http.Client
	// loopback は手元の開発でだけ持つ、ループバック宛ての HTTP のクライアントである。
	loopback *http.Client
}

var (
	errPlainHTTP   = errors.New("plain HTTP is not allowed")
	errNotLoopback = errors.New("address is not loopback")
)

// AllowLoopbackHTTP は、ループバック宛ての HTTP の要求も送る写しを返す (REQ-OAUTH2-137)。
func (f *Fetcher) AllowLoopbackHTTP() *Fetcher {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		// 名前解決の後のアドレスを検査する。
		target, err := netip.ParseAddrPort(address)
		if err != nil || !target.Addr().Unmap().IsLoopback() {
			return errNotLoopback
		}
		return nil
	}}
	allowed := *f
	allowed.loopback = &http.Client{
		Timeout:       RequestTimeout,
		Transport:     tracing.Transport("mcp_metadata", &http.Transport{DialContext: dialer.DialContext}),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &allowed
}

// NewFetcher は client を複製し、リダイレクトを追わず、要求ごとの期限を付ける。nil なら本番の
// safehttp のクライアントを使う。テストだけが接続先を差し替える。
func NewFetcher(client *http.Client) *Fetcher {
	if client == nil {
		client = tracing.Client("mcp_metadata", safehttp.NewClient(safehttp.Config{
			DialTimeout: 5 * time.Second, TLSTimeout: 5 * time.Second, RequestTimeout: RequestTimeout,
			ValidateURL: oauthdomain.ValidateMcpUpstreamURL,
		}))
	}
	cloned := *client
	cloned.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	cloned.Timeout = RequestTimeout
	return &Fetcher{client: &cloned}
}

// Do は要求を送り、limit バイトを超える本文を ErrResponseTooLarge にする。接続の失敗はそのまま返す。
func (f *Fetcher) Do(request *http.Request, limit int64) (int, []byte, error) {
	client := f.client
	if request.URL.Scheme != "https" {
		if client = f.loopback; client == nil {
			return 0, nil, errPlainHTTP
		}
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return 0, nil, err
	}
	if int64(len(body)) > limit {
		return 0, nil, ErrResponseTooLarge
	}
	return response.StatusCode, body, nil
}
