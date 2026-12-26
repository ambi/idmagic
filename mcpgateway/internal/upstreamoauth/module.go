// Package upstreamoauth は UpstreamOAuth モジュールの組み立て地点である。
package upstreamoauth

import (
	"net/http"

	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/db_memory"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/db_postgres"
	upstreamoauthports "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/ports"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/upstream_http"
)

// Module は UpstreamOAuth の保存先と外向きのクライアントを持つ。
type Module struct {
	Connectors  upstreamoauthports.ConnectorRepository
	Connections upstreamoauthports.ConnectionRepository
	Attempts    upstreamoauthports.AttemptStore
	Upstream    upstreamoauthports.UpstreamClient
	Discovery   upstreamoauthports.DiscoveryClient
	Lifecycle   upstreamoauthports.SubjectLifecycle
}

// NewMemoryModule はメモリの保存先のモジュールを返す。
func NewMemoryModule() Module {
	store, client := db_memory.NewStore(), upstream_http.New()
	return Module{Connectors: store.Connectors(), Connections: store.Connections(), Attempts: store.Attempts(), Upstream: client, Discovery: client, Lifecycle: store}
}

// WithUpstreamHTTPClient は外向きの通信を差し替える。テストがソケットを開かずに上流を演じるために使う。
func (m Module) WithUpstreamHTTPClient(client *http.Client) Module {
	outbound := upstream_http.NewWithHTTPClient(client)
	m.Upstream, m.Discovery = outbound, outbound
	return m
}

// SecretCipher は項目の暗号化である。実装は selfhost の fieldCipher である。
type SecretCipher = db_postgres.SecretCipher

// NewPostgresModule は PostgreSQL の保存先のモジュールを返す。
func NewPostgresModule(pool sharedpg.DB, cipher SecretCipher) Module {
	client := upstream_http.New()
	return Module{
		Connectors:  &db_postgres.ConnectorRepository{Pool: pool, Cipher: cipher},
		Connections: &db_postgres.ConnectionRepository{Pool: pool, Cipher: cipher},
		Attempts:    &db_postgres.AttemptStore{Pool: pool, Cipher: cipher},
		Upstream:    client,
		Discovery:   client,
		Lifecycle:   db_postgres.SubjectLifecycle{Pool: pool},
	}
}
