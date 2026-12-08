import { afterEach, describe, expect, it, mock, spyOn } from 'bun:test'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import * as api from '../../api'
import { renderWithRouter } from '../../test/renderWithRouter'
import type { AdminAgent, AgentGuardrailLimits } from '../../types'
import { AgentGuardrailPanel } from './AgentGuardrailPanel'
import { AdminAgentEditPage } from './AdminAgentEditPage'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { agentGuardrailDictionary } from './AgentGuardrailPanel.i18n'

const t = agentGuardrailDictionary.en
const edit = adminAgentsDictionary.en
const agent: AdminAgent = {
  id: 'bot',
  tenant_id: 'default',
  name: 'Bot',
  kind: 'autonomous',
  owner_user_id: 'owner',
  status: 'active',
  client_ids: [],
  created_at: '2026-01-01T00:00:00Z',
}

const policy = {
  agent_id: 'bot',
  version: 'version-one-long',
  updated_at: '2026-10-31T00:00:00Z',
  max_token_ttl_seconds: 60,
}

afterEach(() => mock.restore())

describe('AgentGuardrailPanel', () => {
  it('saves against the version it read and omits blank limits', async () => {
    spyOn(api, 'getAgentGuardrailPolicy').mockResolvedValue({ agent: policy })
    const put = spyOn(api, 'putAgentGuardrailPolicy').mockResolvedValue({
      ...policy,
      version: 'version-two',
    })
    await renderWithRouter(<AdminAgentEditPage agent={agent} csrfToken="csrf" />)
    await waitFor(() =>
      expect((screen.getByLabelText(t.ttlLabel) as HTMLInputElement).value).toBe('60'),
    )

    fireEvent.change(screen.getByLabelText(t.maxIssuancesLabel), { target: { value: '5' } })
    fireEvent.change(screen.getByLabelText(t.windowSecondsLabel), { target: { value: '60' } })
    fireEvent.click(screen.getByRole('button', { name: edit.save }))

    await waitFor(() => expect(put).toHaveBeenCalled())
    const [, , limits, expected] = put.mock.calls[0] as unknown as [
      string,
      string,
      AgentGuardrailLimits,
      string,
    ]
    expect(expected).toBe('version-one-long')
    expect(limits.issuance_rate).toEqual({ max_issuances: 5, window_seconds: 60 })
    // 空の許可は「何も許さない」なので、空欄から送らない。
    expect(limits.allowed_resources).toBeUndefined()
  })

  //spec:covers WCAG22-LABELS-ERRORS: 契約の範囲を外れる値、片方だけの発行の上限、日時でない値を欄のエラー文で示し、保存しないこと
  it('keeps limits the contract rejects from being saved', async () => {
    spyOn(api, 'getAgentGuardrailPolicy').mockResolvedValue({})
    const put = spyOn(api, 'putAgentGuardrailPolicy')
    await renderWithRouter(<AdminAgentEditPage agent={agent} csrfToken="csrf" />)
    const save = screen.getByRole('button', { name: edit.save })

    const depth = await screen.findByLabelText(t.depthLabel)
    fireEvent.change(depth, { target: { value: '17' } })
    expect(depth).toHaveAccessibleDescription('Enter a whole number from 0 to 16.')
    fireEvent.change(depth, { target: { value: '16' } })
    expect(depth.getAttribute('aria-invalid')).toBeNull()

    fireEvent.change(screen.getByLabelText(t.maxIssuancesLabel), { target: { value: '5' } })
    const window = screen.getByLabelText(t.windowSecondsLabel)
    fireEvent.blur(window)
    expect(window).toHaveAccessibleDescription('Enter a value for this field.')

    fireEvent.change(window, { target: { value: '60' } })
    const expires = screen.getByLabelText(t.expiresAtLabel)
    fireEvent.change(expires, { target: { value: '2026-02-30T00:00:00Z' } })
    expect(expires).toHaveAccessibleDescription(
      'Enter an RFC 3339 date and time, such as 2026-12-31T23:59:59Z.',
    )
    expect(save).toBeDisabled()
    fireEvent.submit(save.closest('form') as HTMLFormElement)
    expect(put).not.toHaveBeenCalled()

    fireEvent.change(expires, { target: { value: '2026-12-31T23:59:59+09:00' } })
    expect(save).toBeEnabled()
  })

  it('shows policies without a form when read-only', async () => {
    spyOn(api, 'getAgentGuardrailPolicy').mockResolvedValue({ tenant_default: policy })
    await renderWithRouter(<AgentGuardrailPanel agentID="bot" />)
    await screen.findByText(t.agentNone)
    expect(screen.getByText('60')).toBeTruthy()
  })
})
