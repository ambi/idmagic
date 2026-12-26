import { describe, expect, it } from 'bun:test'
import { standaloneGatewayViolations } from './standalone-gateway.ts'

const MODULE = 'example.com/product'

function go(path: string, ...imports: string[]) {
  const block = imports.map((imported) => `\t"${MODULE}/${imported}"`).join('\n')
  return { path, source: `package p\n\nimport (\n${block}\n)\n` }
}

const SOURCES = [
  go('mcpgateway/cmd/idmagic-mcp-gateway/main.go', 'mcpgateway'),
  go(
    'mcpgateway/mcpgateway.go',
    'mcpgateway/internal/upstreamoauth/selfhost',
    'idmagic/shared/jose',
  ),
  go('mcpgateway/internal/upstreamoauth/selfhost/store.go', 'idmagic/shared/storage/db_postgres'),
  go('idmagic/cmd/idmagic/main.go', 'idmagic/oauth2', 'infra/schema'),
]
const QUERIES = [
  { schemas: ['mcpgateway/schema.sql'], packagePath: 'mcpgateway/db', files: [] },
  { schemas: ['infra/schema/postgres.sql'], packagePath: 'idmagic/oauth2/db', files: [] },
]
const SHARED = ['idmagic/shared/jose', 'idmagic/shared/storage/db_postgres']
const messages = (sources = SOURCES, queries = QUERIES) =>
  standaloneGatewayViolations(MODULE, sources, queries, SHARED).map((found) => found.message)

describe('standaloneGatewayViolations', () => {
  it('ゲートウェイと、両方で使うと宣言した共有ライブラリだけの依存を受け入れる', () => {
    expect(messages()).toEqual([])
  })

  it('許した依存を経て IdMagic のモジュールへ届く経路を示す', () => {
    expect(
      messages([...SOURCES, go('idmagic/shared/jose/keys.go', 'idmagic/oauth2/domain')]),
    ).toEqual([
      'mcpgateway/cmd/idmagic-mcp-gateway reaches IdMagic package idmagic/oauth2/domain: mcpgateway/cmd/idmagic-mcp-gateway -> mcpgateway -> idmagic/shared/jose -> idmagic/oauth2/domain',
    ])
  })

  it('宣言していない共有ライブラリと、backend の外の IdMagic のパッケージを拒否する', () => {
    const found = messages([
      ...SOURCES,
      go('mcpgateway/extra.go', 'idmagic/shared/logging', 'infra/schema'),
    ])
    expect(found).toHaveLength(2)
  })

  it('IdMagic の実行ファイルが中継と外部サービスの資格情報の部品へ届く経路を示す', () => {
    expect(
      messages([
        ...SOURCES,
        go('idmagic/oauth2/module.go', 'mcpgateway/internal/upstreamoauth/selfhost'),
      ]),
    ).toEqual([
      'idmagic/cmd/idmagic reaches gateway package mcpgateway/internal/upstreamoauth/selfhost: idmagic/cmd/idmagic -> idmagic/oauth2 -> mcpgateway/internal/upstreamoauth/selfhost',
    ])
  })

  it('ゲートウェイの問い合わせが IdMagic のスキーマを使うことを拒否する', () => {
    expect(messages(SOURCES, [{ ...QUERIES[0]!, schemas: ['infra/schema/postgres.sql'] }])).toEqual(
      ['mcpgateway/db queries the IdMagic schema infra/schema/postgres.sql'],
    )
  })
})
