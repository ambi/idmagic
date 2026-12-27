import type { AdminSettingsResponse } from '../../types'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { LocaleProvider } from '../../lib/i18n'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { adminSettingsDictionary } from './AdminSettingsPage.i18n'
import { DelegationPolicyTab } from './DelegationPolicyTab'

const t = adminSettingsDictionary.en

const settings: AdminSettingsResponse = {
  tenant_id: 'tenant-1',
  realm: 'acme',
  display_name: 'Acme',
  password_policy_defaults: { min_length: 8, max_length: 64, history_depth: 5 },
  max_delegation_depth_default: 3,
  trusted_device_max_age_seconds_ceiling: 7776000,
  supported_locales: ['ja', 'en'],
}

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

describe('DelegationPolicyTab', () => {
  afterEach(() => restoreGlobals())

  //spec:covers REQ-TENANCY-021, EX-TENANCY-021-01, EX-TENANCY-021-02, EX-TENANCY-021-05: 現在値とシステム既定を表示し、厳しい上書きを保存して空欄から 0 を送り継承へ戻す。
  it('saves a tighter delegation depth and can clear it back to the system default', async () => {
    const fetch = mock()
      .mockResolvedValueOnce(response(200, { ...settings, max_delegation_depth: 1 }))
      .mockResolvedValueOnce(response(200, settings))
    stubGlobal('fetch', fetch)

    const onSaved = mock()
    render(
      <LocaleProvider initialLocale="en">
        <DelegationPolicyTab csrfToken="csrf-token" settings={settings} onSaved={onSaved} />
      </LocaleProvider>,
    )

    expect(screen.getByText(t.delegationDepthInheritedValue)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: t.edit }))
    fireEvent.change(screen.getByLabelText(t.maxDelegationDepthFieldLabel), {
      target: { value: '1' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.save }))

    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1))
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({ max_delegation_depth: 1 })
    expect(await screen.findByText(t.delegationPolicyUpdatedNotice)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: t.edit }))
    fireEvent.change(screen.getByLabelText(t.maxDelegationDepthFieldLabel), {
      target: { value: '' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.save }))

    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2))
    expect(JSON.parse(fetch.mock.calls[1][1].body)).toEqual({ max_delegation_depth: 0 })
  })

  //spec:covers REQ-TENANCY-021, EX-TENANCY-021-03: システム上限を超える値は往復前に presentation logic で拒否する。
  it('rejects a value above the system ceiling without sending it', () => {
    const fetch = mock()
    stubGlobal('fetch', fetch)

    render(
      <LocaleProvider initialLocale="en">
        <DelegationPolicyTab csrfToken="csrf-token" settings={settings} onSaved={mock()} />
      </LocaleProvider>,
    )

    fireEvent.click(screen.getByRole('button', { name: t.edit }))
    fireEvent.change(screen.getByLabelText(t.maxDelegationDepthFieldLabel), {
      target: { value: '4' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.save }))

    expect(screen.getByLabelText(t.maxDelegationDepthFieldLabel)).toHaveAccessibleDescription(
      'Enter a whole number from 0 to 3.',
    )
    expect(screen.getByRole('button', { name: t.save })).toBeDisabled()
    expect(fetch).not.toHaveBeenCalled()
  })
})
