import { describe, expect, it } from 'bun:test'
import { standaloneGatewayViolations } from './standalone-gateway.ts'

const MODULE = 'example.com/product'

function go(path: string, ...imports: string[]) {
  const block = imports.map((imported) => `\t"${MODULE}/${imported}"`).join('\n')
  return { path, source: `package p\n\nimport (\n${block}\n)\n` }
}

const SOURCES = [
  go('backend/cmd/idmagic-mcp-gateway/main.go', 'backend/mcpgateway'),
  go('backend/mcpgateway/mcpgateway.go', 'backend/upstreamoauth/selfhost', 'backend/shared/spec'),
  go('backend/upstreamoauth/selfhost/store.go', 'backend/shared/storage/db_postgres'),
  go('backend/cmd/idmagic/main.go', 'backend/oauth2', 'infra/schema'),
]
const QUERIES = [
  { schemas: ['backend/mcpgateway/schema.sql'], packagePath: 'backend/mcpgateway/db', files: [] },
  { schemas: ['infra/schema/postgres.sql'], packagePath: 'backend/oauth2/db', files: [] },
]
const messages = (sources = SOURCES, queries = QUERIES) =>
  standaloneGatewayViolations(MODULE, sources, queries).map((found) => found.message)

describe('standaloneGatewayViolations', () => {
  it('ゲートウェイ、UpstreamOAuth、共有ライブラリだけの依存を受け入れる', () => {
    expect(messages()).toEqual([])
  })

  it('許した依存を経て IdMagic のモジュールへ届く経路を示す', () => {
    expect(
      messages([...SOURCES, go('backend/shared/spec/events.go', 'backend/oauth2/domain')]),
    ).toEqual([
      'backend/cmd/idmagic-mcp-gateway reaches IdMagic package backend/oauth2/domain: backend/cmd/idmagic-mcp-gateway -> backend/mcpgateway -> backend/shared/spec -> backend/oauth2/domain',
    ])
  })

  it('API を組み立てる入口と、backend の外の IdMagic のパッケージを拒否する', () => {
    const found = messages([
      ...SOURCES,
      go('backend/mcpgateway/extra.go', 'backend/shared/http/server_http', 'infra/schema'),
    ])
    expect(found).toHaveLength(2)
  })

  it('IdMagic の実行ファイルが中継と外部サービスの資格情報の部品へ届く経路を示す', () => {
    expect(
      messages([...SOURCES, go('backend/oauth2/module.go', 'backend/upstreamoauth/selfhost')]),
    ).toEqual([
      'backend/cmd/idmagic reaches gateway package backend/upstreamoauth/selfhost: backend/cmd/idmagic -> backend/oauth2 -> backend/upstreamoauth/selfhost',
    ])
  })

  it('ゲートウェイの問い合わせが IdMagic のスキーマを使うことを拒否する', () => {
    expect(messages(SOURCES, [{ ...QUERIES[0]!, schemas: ['infra/schema/postgres.sql'] }])).toEqual(
      ['backend/mcpgateway/db queries the IdMagic schema infra/schema/postgres.sql'],
    )
  })
})
