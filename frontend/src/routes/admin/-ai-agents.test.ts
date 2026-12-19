import { describe, expect, it } from 'bun:test'
import { isRedirect } from '@tanstack/react-router'
import { Route } from './ai-agents'

describe('admin AI agents route', () => {
  // 廃止した使い方の入口は、描画せずに Agent の一覧へ置き換えて転送する。転送しない、
  // 別の画面へ送る、履歴に旧 URL を残す実装をここで検出する。
  //spec:covers REQ-FRONTEND-010: AI エージェントの旧入口を開いたとき、Agent の一覧へ転送する。
  it('redirects the retired use-case entry to the agent list', () => {
    const beforeLoad = Route.options.beforeLoad as unknown as () => void
    let thrown: unknown
    try {
      beforeLoad()
    } catch (error) {
      thrown = error
    }
    expect(isRedirect(thrown)).toBe(true)
    expect((thrown as { options: { to: string; replace?: boolean } }).options).toEqual(
      expect.objectContaining({ to: '/admin/agents', replace: true }),
    )
    expect(Route.options.component).toBeUndefined()
  })
})
