// Package mcpgateway は、既存の MCP サーバーの手前で要求を認可する実行単位 idmagic-mcp-gateway の入口である。
// サーバーのモジュールを import しない。
package mcpgateway

import (
	"context"
	"io"
	"net/http"

	"github.com/ambi/idmagic/backend/mcpgateway/internal/cli"
)

// Server は設定から組み立てたゲートウェイである。
type Server struct{ gateway *cli.Gateway }

// Option は組み込む側がゲートウェイの組み立てを変える。
type Option func(*options)

type options struct {
	idmagic  http.RoundTripper
	upstream http.RoundTripper
}

// WithUpstreamTransport は外部サービスへの通信をテストの相手に差し替える。
func WithUpstreamTransport(transport http.RoundTripper) Option {
	return func(o *options) { o.upstream = transport }
}

// WithIdMagicTransport は IdMagic への通信（Discovery、JWKS、評価、交換）を transport で送る。Discovery の
// jwks_uri が組み込む側の手元の IdMagic と別の名前を指すテストとデモで、送り先を手元へ向けるのに使う。
func WithIdMagicTransport(transport http.RoundTripper) Option {
	return func(o *options) { o.idmagic = transport }
}

// Load は設定ファイルを読み、監査ログを audit へ書くゲートウェイを組み立てる。
func Load(path string, audit io.Writer, opts ...Option) (*Server, error) {
	return LoadContext(context.Background(), path, audit, opts...)
}

// LoadContext は起動処理の期限を呼び出し元から受け取る。
func LoadContext(ctx context.Context, path string, audit io.Writer, opts ...Option) (*Server, error) {
	var o options
	for _, apply := range opts {
		apply(&o)
	}
	gateway, err := cli.Load(ctx, path, audit, o.idmagic, o.upstream)
	if err != nil {
		return nil, err
	}
	return &Server{gateway: gateway}, nil
}

// Handler は MCP クライアントを受ける HTTP ハンドラーを返す。
func (s *Server) Handler() http.Handler { return s.gateway.Handler }

func (s *Server) Close() { s.gateway.Close() }

// Main は引数の設定で待ち受け、終了コードを返す。
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return cli.Main(ctx, args, stdout, stderr)
}
