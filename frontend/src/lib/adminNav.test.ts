import { describe, it, expect, beforeEach, afterEach } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../test/globals'
import { adminNavGroups, adminNavItems } from './adminNav'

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
        label: '接続先',
        href: '/realms/test-tenant/admin/mcp-resource-servers',
        active: false,
      }),
    )
  })

  // ADR-ARCH-008 と管理コンソールのサイドバーの定めに従い、AI エージェントに関わる項目は
  // 入口、四つの名詞、共通の運用の順で一つのまとまりに収まり、既存の URL を保つ。
  it('keeps every AI agent item in one group, in order, at the existing URLs', () => {
    const groups = adminNavGroups('ai-agents')
    const aiAgents = groups.find((group) => group.label === 'AI エージェント')
    expect(aiAgents?.items.map((item) => [item.label, item.href])).toEqual([
      ['使い方', '/realms/test-tenant/admin/ai-agents'],
      ['接続先', '/realms/test-tenant/admin/mcp-resource-servers'],
      ['AI アプリ', '/realms/test-tenant/admin/cross-app-access'],
      ['エージェント', '/realms/test-tenant/admin/agents'],
      ['ワークロード ID 連携', '/realms/test-tenant/admin/workload-identity'],
      ['外部サービス接続', '/realms/test-tenant/admin/token-vault'],
      ['承認と記録', '/realms/test-tenant/admin/consents'],
      ['エージェントのアクセス権', '/realms/test-tenant/admin/authorization/access'],
      ['OAuth2 認可詳細', '/realms/test-tenant/admin/authorization-detail-types'],
    ])
    expect(aiAgents?.items.find((item) => item.active)?.key).toBe('ai-agents')
  })
})
