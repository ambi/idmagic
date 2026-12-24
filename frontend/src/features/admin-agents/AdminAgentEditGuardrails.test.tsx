import { afterEach, describe, expect, it, mock, spyOn } from 'bun:test'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import * as api from '../../api'
import { renderWithRouter } from '../../test/renderWithRouter'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import type { AdminAgent } from '../../types'
import { AdminAgentEditPage } from './AdminAgentEditPage'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { agentGuardrailDictionary } from './AgentGuardrailPanel.i18n'
import { takeAgentNotice } from './agentNavigation'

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
  version: 'v1',
  updated_at: '2026-01-01T00:00:00Z',
  max_token_ttl_seconds: 60,
}

afterEach(() => {
  mock.restore()
  restoreGlobals()
  sessionStorage.clear()
})

describe('Agent guardrails in the edit page', () => {
  it('returns to the detail only after saving and delivers a success notice once', async () => {
    spyOn(api, 'getAgentGuardrailPolicy').mockResolvedValue({ agent: policy })
    const put = spyOn(api, 'putAgentGuardrailPolicy').mockResolvedValue({
      ...policy,
      version: 'v2',
    })
    const assign = mock()
    stubGlobal('location', { ...window.location, assign })
    await renderWithRouter(<AdminAgentEditPage csrfToken="csrf" agent={agent} />)
    fireEvent.change(await screen.findByLabelText(t.ttlLabel), { target: { value: '120' } })
    fireEvent.click(screen.getByRole('button', { name: edit.save }))
    await waitFor(() => expect(assign).toHaveBeenCalledWith('/admin/agents/bot'))
    expect(put.mock.calls[0]?.[3]).toBe('v1')
    expect(takeAgentNotice('other')).toBe('')
    expect(takeAgentNotice('bot')).toBe(edit.agentUpdatedNotice)
    expect(takeAgentNotice('bot')).toBe('')
  })

  it('keeps edits on a conflict and does not deliver a success notice', async () => {
    spyOn(api, 'getAgentGuardrailPolicy').mockResolvedValue({ agent: policy })
    spyOn(api, 'putAgentGuardrailPolicy').mockRejectedValue(
      new api.AuthenticationAPIError('conflict', 'agent_guardrail_conflict'),
    )
    const assign = mock()
    stubGlobal('location', { ...window.location, assign })
    await renderWithRouter(<AdminAgentEditPage csrfToken="csrf" agent={agent} />)
    fireEvent.change(await screen.findByLabelText(t.ttlLabel), { target: { value: '120' } })
    fireEvent.click(screen.getByRole('button', { name: edit.save }))
    expect(await screen.findByRole('alert')).toHaveTextContent(t.conflict)
    expect(screen.getByLabelText(t.ttlLabel)).toHaveValue('120')
    expect(assign).not.toHaveBeenCalled()
    expect(takeAgentNotice('bot')).toBe('')
  })

  //spec:covers REQ-IDMANAGEMENT-110: 主要な制限だけを最初に示し、残りは閉じた詳細設定に置き、値のない制限の扱いを選ばせない。
  it('shows only the primary limits until the advanced settings are opened', async () => {
    spyOn(api, 'getAgentGuardrailPolicy').mockResolvedValue({})
    await renderWithRouter(<AdminAgentEditPage csrfToken="csrf" agent={agent} />)
    const resources = await screen.findByLabelText(t.resourcesLabel)
    const advanced = screen.getByText(t.advanced).closest('details') as HTMLDetailsElement
    expect(advanced.open).toBe(false)
    for (const label of [t.resourcesLabel, t.requireApprovalLabel, t.expiresAtLabel])
      expect(advanced).not.toContainElement(screen.getByLabelText(label))
    for (const label of [
      t.detailTypesLabel,
      t.maxIssuancesLabel,
      t.windowSecondsLabel,
      t.ttlLabel,
      t.depthLabel,
    ])
      expect(advanced).toContainElement(screen.getByLabelText(label))
    expect(screen.queryByText(t.actionLabel)).toBeNull()
    fireEvent.change(resources, { target: { value: 'https://mcp.example/' } })
    expect(screen.getAllByText(t.actionLabel)).toHaveLength(1)
  })

  //spec:covers REQ-IDMANAGEMENT-110: 詳細設定に保存済みの制限があれば、開いて示す。
  it('opens the advanced settings when one of them is already set', async () => {
    spyOn(api, 'getAgentGuardrailPolicy').mockResolvedValue({ agent: policy })
    await renderWithRouter(<AdminAgentEditPage csrfToken="csrf" agent={agent} />)
    const ttl = await screen.findByLabelText(t.ttlLabel)
    expect((ttl.closest('details') as HTMLDetailsElement).open).toBe(true)
  })

  it('can cancel without sending the draft', async () => {
    spyOn(api, 'getAgentGuardrailPolicy').mockResolvedValue({})
    const put = spyOn(api, 'putAgentGuardrailPolicy')
    await renderWithRouter(<AdminAgentEditPage csrfToken="csrf" agent={agent} />)
    const cancel = screen.getByRole('button', { name: edit.cancel })
    fireEvent.change(await screen.findByLabelText(t.ttlLabel), { target: { value: '120' } })
    expect(cancel).toHaveAttribute('href', '/admin/agents/bot')
    expect(put).not.toHaveBeenCalled()
  })

  //spec:covers REQ-IDMANAGEMENT-110: 基本情報が反映された後の失敗を示し、未保存のガードレールだけを再送する。
  it('retries a failed guardrail update without saving the profile again', async () => {
    spyOn(api, 'getAgentGuardrailPolicy').mockResolvedValue({ agent: policy })
    const patch = spyOn(api, 'updateAdminAgent').mockResolvedValue({
      ...agent,
      name: 'Updated bot',
    })
    const put = spyOn(api, 'putAgentGuardrailPolicy')
      .mockRejectedValueOnce(new Error('unavailable'))
      .mockResolvedValueOnce({ ...policy, max_token_ttl_seconds: 120 })
    const assign = mock()
    stubGlobal('location', { ...window.location, assign })
    await renderWithRouter(<AdminAgentEditPage csrfToken="csrf" agent={agent} />)
    fireEvent.change(await screen.findByLabelText(t.ttlLabel), { target: { value: '120' } })
    fireEvent.change(screen.getByLabelText(edit.agentNameLabel), {
      target: { value: 'Updated bot' },
    })
    fireEvent.click(screen.getByRole('button', { name: edit.save }))
    await screen.findByText(edit.profileSavedGuardrailFailed)
    expect(screen.getByLabelText(t.ttlLabel)).toHaveValue('120')
    expect(assign).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: edit.save }))
    await waitFor(() => expect(assign).toHaveBeenCalledWith('/admin/agents/bot'))
    expect(patch).toHaveBeenCalledTimes(1)
    expect(put).toHaveBeenCalledTimes(2)
    expect(put.mock.calls[1]?.[2]).toMatchObject({ max_token_ttl_seconds: 120 })
  })

  it('stages guardrail deletion until the combined form is saved', async () => {
    spyOn(api, 'getAgentGuardrailPolicy').mockResolvedValue({ agent: policy })
    const remove = spyOn(api, 'deleteAgentGuardrailPolicy').mockResolvedValue(undefined)
    stubGlobal('location', { ...window.location, assign: mock() })
    await renderWithRouter(<AdminAgentEditPage csrfToken="csrf" agent={agent} />)
    fireEvent.click(await screen.findByRole('button', { name: t.remove }))
    const dialog = await screen.findByRole('dialog')
    fireEvent.click(within(dialog).getByRole('button', { name: t.remove }))
    expect(screen.getByText(t.removeOnSave)).toBeInTheDocument()
    expect(remove).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: edit.save }))
    await waitFor(() => expect(remove).toHaveBeenCalledWith('csrf', 'bot'))
  })
})
