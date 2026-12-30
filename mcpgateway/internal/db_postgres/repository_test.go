package db_postgres_test

import (
	"os"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/mcpgateway/internal/db_postgres"
	mcpgatewaydomain "github.com/ambi/idmagic/mcpgateway/internal/domain"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// requireStore は、配布するスキーマの SQL だけを適用した専用の名前空間への接続を返す。
func requireStore(t *testing.T) *pgxpool.Pool {
	t.Helper()
	config := pgtest.Require(t).Config()
	schema := "mcp_gateway_" + strings.ReplaceAll(uuid.NewV4().String(), "-", "")
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	statements, err := os.ReadFile("../../schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), "CREATE SCHEMA "+schema+";\n"+string(statements)); err != nil {
		t.Fatal(err)
	}
	return pool
}

//spec:covers REQ-MCPGATEWAY-030: 公開パスと集約の条件に反する設定は、作成でも更新でも保存せず、保存済みの設定とバージョンを変えないこと。条件に反する行は、設定として返さないこと。
func TestSettingsThatBreakTheirInvariantAreNeitherSavedNorRestored(t *testing.T) {
	pool, now := requireStore(t), pgtest.Now()
	repo := db_postgres.Repository{DB: pool, TenantID: uuid.NewV4().String()}
	scopes := []string{"read"}
	valid := mcpgatewaydomain.Settings{
		Upstreams:    []mcpgatewaydomain.UpstreamSettings{{Path: "tools", Upstream: "https://mcp.example.com/mcp", Scopes: &scopes}},
		Aggregations: []mcpgatewaydomain.AggregationSettings{{Path: "all", Members: []mcpgatewaydomain.MemberSettings{{UpstreamPath: "tools"}}}},
	}
	if version, err := repo.Save(t.Context(), valid, 0, "admin", now); err != nil || version != 1 {
		t.Fatalf("Save = (%d, %v)", version, err)
	}
	for name, version := range map[string]int64{"作成": 0, "更新": 1} {
		t.Run(name, func(t *testing.T) {
			testing_invariants.RequireRejected(t, valid,
				func(s *mcpgatewaydomain.Settings) error {
					_, err := repo.Save(t.Context(), *s, version, "admin", now)
					return err
				},
				func() (*mcpgatewaydomain.Settings, error) {
					got, saved, err := repo.Find(t.Context())
					if saved != 1 {
						t.Fatalf("保存済みのバージョン = %d、1 のはず", saved)
					}
					return &got, err
				})
		})
	}
	if _, err := pool.Exec(t.Context(), `UPDATE mcp_gateway_settings SET document = jsonb_set(document, '{upstreams,0,path}', '"Not A Path"')`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.Find(t.Context()); err == nil || !strings.Contains(err.Error(), "upstreams[0].path") {
		t.Fatalf("Find = %v、upstreams[0].path の違反のはず", err)
	}
}
