import { describe, it, expect, beforeEach, afterEach } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../test/globals'
import { pageTitle } from '../routes/-page'
import { adminNavGroups, adminNavItems, adminNavPageLabels } from './adminNav'

describe('adminNavItems', () => {
  const originalLocation = window.location

  beforeEach(() => {
    stubGlobal('location', {
      ...originalLocation,
      pathname: '/realms/test-tenant',
    })
  })

  afterEach(() => {
    restoreGlobals()
  })

  it('should return all admin nav items with specified item active', () => {
    const items = adminNavItems('users')
    expect(items.length).toBeGreaterThan(5)

    const dashboard = items.find((i) => i.key === 'dashboard')
    const users = items.find((i) => i.key === 'users')
    const mcpResourceServers = items.find((i) => i.key === 'mcp-resource-servers')
    const settings = items.find((i) => i.key === 'settings')

    expect(dashboard?.active).toBe(false)
    expect(users?.active).toBe(true)
    expect(settings?.active).toBe(false)

    expect(users?.href).toBe('/realms/test-tenant/admin/users')
    expect(mcpResourceServers).toEqual(
      expect.objectContaining({
        label: 'MCP リソースサーバー',
        href: '/realms/test-tenant/admin/mcp-resource-servers',
        active: false,
      }),
    )
  })

  // REQ-FRONTEND-010 のメニュー構成を日英で固定する。項目が別の領域へ移る、旧「使い方」が
  // 残る、表示名だけ替えて遷移先を変える、のいずれもここで検出する。
  //spec:covers REQ-FRONTEND-010: 管理コンソールのナビゲーションは、管理対象と業務の領域から各管理画面へ直接移る。
  it('groups every admin page by managed object and business area', () => {
    const groups = adminNavGroups('agents', 'ja')
    expect(
      groups.map((group) => [group.label, group.items.map((item) => [item.label, item.href])]),
    ).toEqual([
      ['概要', [['ダッシュボード', '/realms/test-tenant/admin']]],
      [
        'ディレクトリ',
        [
          ['ユーザー', '/realms/test-tenant/admin/users'],
          ['グループ', '/realms/test-tenant/admin/groups'],
          ['エージェント', '/realms/test-tenant/admin/agents'],
          ['ワークロード ID 連携', '/realms/test-tenant/admin/workload-identity'],
          ['ユーザー属性', '/realms/test-tenant/admin/tenant/attributes'],
          ['グループ属性', '/realms/test-tenant/admin/tenant/group_attributes'],
          ['ディレクトリ同期', '/realms/test-tenant/admin/directory-connectors'],
        ],
      ],
      [
        'アプリケーション',
        [
          ['アプリケーション', '/realms/test-tenant/admin/applications'],
          ['Cross App Access', '/realms/test-tenant/admin/cross-app-access'],
          ['MCP リソースサーバー', '/realms/test-tenant/admin/mcp-resource-servers'],
          ['MCP Gateway', '/realms/test-tenant/admin/mcp-gateways'],
          ['外部サービスの OAuth 設定', '/realms/test-tenant/admin/upstream-oauth'],
          ['プロビジョニング', '/realms/test-tenant/admin/provisioning'],
        ],
      ],
      [
        'セキュリティ',
        [
          ['サインインポリシー', '/realms/test-tenant/admin/sign-in-policy'],
          ['外部 ID プロバイダー', '/realms/test-tenant/admin/identity-providers'],
          ['ロール', '/realms/test-tenant/admin/roles'],
        ],
      ],
      [
        'ガバナンス',
        [
          ['ライフサイクルワークフロー', '/realms/test-tenant/admin/lifecycle-workflows'],
          ['アクセスの見直し', '/realms/test-tenant/admin/access-reviews'],
          ['同意と委任', '/realms/test-tenant/admin/consents'],
        ],
      ],
      [
        '運用と設定',
        [
          ['監査イベント', '/realms/test-tenant/admin/audit_events'],
          ['非同期ジョブ', '/realms/test-tenant/admin/jobs'],
          ['署名鍵', '/realms/test-tenant/admin/keys'],
          ['API アクセストークン', '/realms/test-tenant/admin/api-tokens'],
          ['設定', '/realms/test-tenant/admin/settings'],
        ],
      ],
    ])
    expect(groups.flatMap((group) => group.items).filter((item) => item.active)).toEqual([
      expect.objectContaining({ key: 'agents' }),
    ])
  })

  it('names the areas and items in English', () => {
    const groups = adminNavGroups('dashboard', 'en')
    expect(groups.map((group) => group.label)).toEqual([
      'Overview',
      'Directory',
      'Applications',
      'Security',
      'Governance',
      'Operations and settings',
    ])
    const labels = groups.flatMap((group) => group.items.map((item) => item.label))
    expect(labels).toEqual(
      expect.arrayContaining([
        'Agents',
        'Cross App Access',
        'MCP resource servers',
        'Lifecycle workflows',
        'Consents and delegations',
      ]),
    )
    expect(labels).not.toContain('Use cases')
  })
})

describe('adminNavPageLabels', () => {
  //spec:covers REQ-FRONTEND-010: メニューの項目名は、移る画面のページ種別と、そのタブの題名の名前になる。
  it('names a page kind that every admin route marks', async () => {
    const kinds = new Set<string>()
    for await (const path of new Bun.Glob('**/*.tsx').scan(`${import.meta.dir}/../routes/admin`)) {
      const source = await Bun.file(`${import.meta.dir}/../routes/admin/${path}`).text()
      for (const match of source.matchAll(/PageMarker kind="([^"]+)"/g)) kinds.add(match[1] ?? '')
    }
    const missing = Object.keys(adminNavPageLabels('ja')).filter((kind) => !kinds.has(kind))
    expect(missing).toEqual([])
  })

  it('titles each admin tab with its menu label', () => {
    for (const locale of ['ja', 'en'] as const) {
      for (const [kind, label] of Object.entries(adminNavPageLabels(locale))) {
        expect(pageTitle(kind, locale).split(' | ')[0]).toBe(label)
      }
    }
  })
})
