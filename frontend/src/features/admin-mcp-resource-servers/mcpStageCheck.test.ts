import { afterEach, describe, expect, it, mock } from 'bun:test'
import { checkStages, conclude, widestStage } from './mcpStageCheck'

const originalFetch = globalThis.fetch
afterEach(() => {
  globalThis.fetch = originalFetch
})

type CheckBody = {
  relation: string
  subject_type: string
  subject_id: string
  actor_chain?: { type: string; id: string }[]
}

// stubCheck は判定の API を、与えた関数の結果で答える。
function stubCheck(permitted: (body: CheckBody) => boolean) {
  const bodies: CheckBody[] = []
  globalThis.fetch = mock(async (_input: RequestInfo | URL, init?: RequestInit) => {
    const body = JSON.parse(String(init?.body)) as CheckBody
    bodies.push(body)
    return Response.json({
      result: {
        permitted: permitted(body),
        model_version: 0,
        consistency: '',
        relation_path: [],
        reasons: [],
      },
    })
  }) as unknown as typeof fetch
  return bodies
}

describe('conclude', () => {
  //spec:covers REQ-OAUTH2-120: 組、利用者だけ、Agent だけの三つの判定から結論を表のとおりに決める
  it('maps the three decisions to the conclusions of the table', () => {
    expect(conclude({ pair: true, user: false, agent: false })).toBe('allowed')
    expect(conclude({ pair: false, user: false, agent: true })).toBe('userMissing')
    expect(conclude({ pair: false, user: true, agent: false })).toBe('agentMissing')
    expect(conclude({ pair: false, user: false, agent: false })).toBe('bothMissing')
    expect(conclude({ pair: false, user: true, agent: true })).toBe('other')
  })

  //spec:covers REQ-OAUTH2-120: Agent を選ばなければ利用者だけの判定で「実行できる」か「本人の割当が足りない」を示す
  it('uses only the user decision without an agent', () => {
    expect(conclude({ user: true })).toBe('allowed')
    expect(conclude({ user: false })).toBe('userMissing')
  })
})

describe('checkStages', () => {
  it('asks the pair with the agent as actor, the user alone and the agent alone for each stage', async () => {
    const bodies = stubCheck(
      (body) =>
        body.subject_type === 'agent' || (body.relation === 'use_read' && !body.actor_chain),
    )
    const result = await checkStages('csrf', 's1', 'u1', 'a1')
    expect(result).toEqual({
      use_read: 'other',
      use_reversible: 'userMissing',
      use_all: 'userMissing',
    })
    expect(bodies).toContainEqual(
      expect.objectContaining({
        relation: 'use_read',
        subject_type: 'user',
        subject_id: 'u1',
        actor_chain: [{ type: 'agent', id: 'a1' }],
      }),
    )
    expect(bodies).toHaveLength(9)
  })

  //spec:covers REQ-OAUTH2-120: 判定を求められなければ結論を示さず失敗にする
  it('fails without a conclusion when a decision is unavailable', async () => {
    globalThis.fetch = mock(
      async () => new Response('', { status: 503 }),
    ) as unknown as typeof fetch
    await expect(checkStages('csrf', 's1', 'u1')).rejects.toBeDefined()
  })
})

describe('widestStage', () => {
  it('returns the widest permitted stage or null', async () => {
    stubCheck((body) => body.relation !== 'use_all')
    expect(await widestStage('csrf', 's1', { type: 'agent', id: 'a1' })).toBe('use_reversible')
    stubCheck(() => false)
    expect(await widestStage('csrf', 's1', { type: 'agent', id: 'a1' })).toBeNull()
  })
})
