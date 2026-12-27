import type { McpResourceServerResponse } from '../../types'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { allowedRange } from './agentScopes'

const originalFetch = globalThis.fetch
afterEach(() => {
  globalThis.fetch = originalFetch
})

const server = { id: 's1', scopes: ['docs.read', 'docs.write'] } as McpResourceServerResponse

// stubCheck は判定の API を、確かめるスコープ（省けば「すべて」）ごとの結果で答える。
function stubCheck(permitted: (scope?: string) => boolean) {
  globalThis.fetch = mock(async (_input: RequestInfo | URL, init?: RequestInit) => {
    const { scope } = JSON.parse(String(init?.body)) as { scope?: string }
    return Response.json({ result: { permitted: permitted(scope), reasons: [] } })
  }) as unknown as typeof fetch
}

describe('allowedRange', () => {
  it('returns all, the permitted scopes, or null', async () => {
    stubCheck(() => true)
    expect(await allowedRange('csrf', server, 'a1')).toBe('all')
    stubCheck((scope) => scope === 'docs.read')
    expect(await allowedRange('csrf', server, 'a1')).toEqual(['docs.read'])
    stubCheck(() => false)
    expect(await allowedRange('csrf', server, 'a1')).toBeNull()
  })

  it('fails without a range when a decision is unavailable', async () => {
    globalThis.fetch = mock(
      async () => new Response('', { status: 503 }),
    ) as unknown as typeof fetch
    await expect(allowedRange('csrf', server, 'a1')).rejects.toBeDefined()
  })
})
