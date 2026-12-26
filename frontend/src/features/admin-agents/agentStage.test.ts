import { afterEach, describe, expect, it, mock } from 'bun:test'
import { widestStage } from './agentStage'

const originalFetch = globalThis.fetch
afterEach(() => {
  globalThis.fetch = originalFetch
})

// stubCheck は判定の API を、関係ごとの結果で答える。
function stubCheck(permitted: (relation: string) => boolean) {
  globalThis.fetch = mock(async (_input: RequestInfo | URL, init?: RequestInit) => {
    const { relation } = JSON.parse(String(init?.body)) as { relation: string }
    return Response.json({
      result: {
        permitted: permitted(relation),
        model_version: 0,
        consistency: '',
        relation_path: [],
        reasons: [],
      },
    })
  }) as unknown as typeof fetch
}

describe('widestStage', () => {
  it('returns the widest permitted stage or null', async () => {
    stubCheck((relation) => relation !== 'use_all')
    expect(await widestStage('csrf', 's1', { type: 'agent', id: 'a1' })).toBe('use_reversible')
    stubCheck(() => false)
    expect(await widestStage('csrf', 's1', { type: 'agent', id: 'a1' })).toBeNull()
  })

  it('fails without a stage when a decision is unavailable', async () => {
    globalThis.fetch = mock(
      async () => new Response('', { status: 503 }),
    ) as unknown as typeof fetch
    await expect(widestStage('csrf', 's1', { type: 'agent', id: 'a1' })).rejects.toBeDefined()
  })
})
