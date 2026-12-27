import type { AgentSignInPolicyResponse, AgentSummaryResponse, SignInRule } from '../../types'
import { afterEach, expect, mock, test } from 'bun:test'
import { fireEvent, screen, within } from '@testing-library/react'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { adminSignInPolicyDictionary } from '../admin-sign-in-policy/AdminSignInPolicyPage.i18n'
import { agentSignInPolicyDictionary } from './agentSignInPolicy.i18n'
import { AgentSignInPolicySection } from './AgentSignInPolicySection'

const t = agentSignInPolicyDictionary.en
const policyText = adminSignInPolicyDictionary.en

const agent: AgentSummaryResponse = {
  id: 'agent-1',
  tenant_id: 'tenant-1',
  name: 'Claude Code',
  kind: 'autonomous',
  owner_user_id: 'user-1',
  status: 'active',
  client_ids: [],
  created_at: '',
}

const rule = (strength: 'password' | 'mfa', reauth?: number): SignInRule => ({
  rule_id: 'rule-1',
  name: 'rule',
  enabled: true,
  required_authn: { strength },
  condition: { reauth_max_age_seconds: reauth },
})

const view = (own: SignInRule[], weaker = false): AgentSignInPolicyResponse => ({
  policy: { agent_id: agent.id, rules: own, created_at: '', updated_at: '' },
  tenant_default: { tenant_id: 't', rules: [rule('mfa')], created_at: '', updated_at: '' },
  effective_rules: own.length > 0 ? own : [rule('mfa')],
  weaker_than_default: weaker,
})

function respond(status: number, body: unknown) {
  const bodies: { rules: SignInRule[] }[] = []
  stubGlobal(
    'fetch',
    mock((_url: string, init?: RequestInit) => {
      if (init?.body) bodies.push(JSON.parse(String(init.body)))
      return Promise.resolve({
        ok: status < 300,
        status,
        json: () => Promise.resolve(body),
        headers: new Headers(),
      })
    }),
  )
  return bodies
}

const render = (initial: AgentSignInPolicyResponse) =>
  renderWithRouter(<AgentSignInPolicySection agent={agent} csrfToken="csrf" view={initial} />)

afterEach(() => restoreGlobals())

//spec:covers REQ-IDMANAGEMENT-121: デフォルトを使っていることを示し、上書きの保存で Agent の規則だけを送り、上書きの状態に変える
test('overrides the tenant default for one agent', async () => {
  const bodies = respond(200, view([rule('mfa', 600)]))
  await render(view([]))
  expect(screen.getByText(t.sourceDefault)).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: t.override }))
  // 登録の猶予はテナントのデフォルトだけが持つので、第二要素を求める上書きでも入力を求めない。
  expect(screen.queryByLabelText(policyText.enforcementStartLabel)).toBeNull()
  fireEvent.change(screen.getByLabelText(policyText.reauthSecondsFieldLabel), {
    target: { value: '600' },
  })
  fireEvent.click(screen.getByRole('button', { name: policyText.save }))
  expect(await screen.findByText(t.sourceOverride)).toBeInTheDocument()
  expect(bodies).toHaveLength(1)
  expect(bodies[0]?.rules).toEqual([
    {
      rule_id: '',
      name: 'agent-override',
      enabled: true,
      required_authn: { strength: 'mfa' },
      condition: { reauth_max_age_seconds: 600 },
    },
  ])
})

//spec:covers REQ-IDMANAGEMENT-121: 弱い上書きを警告し、上書きをやめると空の規則を送ってデフォルトに戻す
test('warns about a weaker override and goes back to the tenant default', async () => {
  const bodies = respond(200, view([]))
  await render(view([rule('password')], true))
  expect(screen.getByText(t.weaker)).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: t.reset }))
  fireEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: t.reset }))
  expect(await screen.findByText(t.sourceDefault)).toBeInTheDocument()
  expect(screen.queryByText(t.weaker)).toBeNull()
  expect(bodies).toEqual([{ rules: [] }])
})

//spec:covers REQ-IDMANAGEMENT-121: 保存が失敗したら失敗を示し、入力を保持する
test('keeps the input when saving fails', async () => {
  respond(412, { type: 'about:blank', detail: 'changed by someone else' })
  await render(view([]))
  fireEvent.click(screen.getByRole('button', { name: t.override }))
  fireEvent.change(screen.getByLabelText(policyText.reauthSecondsFieldLabel), {
    target: { value: '600' },
  })
  fireEvent.click(screen.getByRole('button', { name: policyText.save }))
  expect(await screen.findByRole('alert')).toBeInTheDocument()
  expect(screen.getByLabelText(policyText.reauthSecondsFieldLabel)).toHaveValue(600)
  expect(screen.getByText(t.sourceDefault)).toBeInTheDocument()
})
