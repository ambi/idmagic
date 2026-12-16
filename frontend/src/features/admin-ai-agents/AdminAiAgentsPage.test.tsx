import { screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminAiAgentsPage } from './AdminAiAgentsPage'

describe('AdminAiAgentsPage', () => {
  const originalLocation = window.location

  beforeEach(() => {
    stubGlobal('location', { ...originalLocation, pathname: '/admin/ai-agents' })
  })

  afterEach(() => {
    restoreGlobals()
  })

  // REQ-FRONTEND-009: 使い方ごとに、最初に触れる画面へ移る。
  it('leads each use case to the first screen it sets up', async () => {
    await renderWithRouter(<AdminAiAgentsPage actorUsername="alice" />, { locale: 'ja' })

    const expected: [string, string, string][] = [
      ['社員の AI アプリ', '接続先を開く', '/admin/mcp-resource-servers'],
      ['アプリ間の ID 連携', 'AI アプリを開く', '/admin/cross-app-access'],
      ['自律エージェント', 'エージェントを登録', '/admin/agents/new'],
      ['外部 SaaS の代理実行', '外部サービス接続を開く', '/admin/token-vault'],
    ]
    for (const [title, action, href] of expected) {
      expect(screen.getByRole('heading', { level: 3, name: title })).toBeInTheDocument()
      expect(screen.getByRole('link', { name: action })).toHaveAttribute('href', href)
    }
  })

  // REQ-FRONTEND-009: 承認、棚卸し、停止、監査を共通の運用として示す。
  it('shows the shared operations with their screens', async () => {
    await renderWithRouter(<AdminAiAgentsPage actorUsername="alice" />, { locale: 'ja' })

    const operations = screen.getByRole('heading', { level: 2, name: '共通の運用' }).parentElement
    const links = [...(operations?.querySelectorAll('a') ?? [])].map((link) =>
      link.getAttribute('href'),
    )
    expect(links).toEqual([
      '/admin/consents',
      '/admin/agents/inventory',
      '/admin/agents',
      '/admin/audit_events',
    ])
  })
})
