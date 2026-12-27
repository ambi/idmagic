import type { AdminUserResponse, UserRisk } from '../../types'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { fireEvent, render, screen, within } from '@testing-library/react'
import { LocaleProvider } from '../../lib/i18n'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { UserRiskSection } from './UserRiskSection'
import { userRiskDictionary } from './UserRiskSection.i18n'

const t = userRiskDictionary.en

const user: AdminUserResponse = {
  id: 'user-1',
  status: 'active',
  preferred_username: 'taro',
  email_verified: true,
  mfa_enrolled: false,
  roles: [],
  required_actions: [],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const high: UserRisk = {
  level: 'high',
  reasons: ['leaked_credentials', 'admin_confirmed_compromised'],
  updated_at: '2026-12-27T00:00:00Z',
}

function renderRisk(initial: UserRisk) {
  render(
    <LocaleProvider initialLocale="en">
      <UserRiskSection user={user} csrfToken="csrf" initial={initial} />
    </LocaleProvider>,
  )
}

function stubClear(status: number, body: unknown) {
  const fetcher = mock((_url: string, _init?: RequestInit) =>
    Promise.resolve({
      ok: status < 300,
      status,
      headers: new Headers(),
      json: mock().mockResolvedValue(body),
    }),
  )
  stubGlobal('fetch', fetcher)
  return fetcher
}

async function confirmClear() {
  fireEvent.click(screen.getByRole('button', { name: t.clear }))
  const dialog = await screen.findByRole('dialog')
  fireEvent.click(within(dialog).getByRole('button', { name: t.clear }))
  return dialog
}

describe('UserRiskSection', () => {
  afterEach(() => restoreGlobals())

  //spec:covers REQ-AUTHENTICATION-054: 水準と理由を示し、確認の後にだけ解除を送り、応答の水準へ表示を変える。
  it('clears the risk after confirmation', async () => {
    const fetcher = stubClear(200, { level: 'none', reasons: [] })
    renderRisk(high)
    expect(screen.getByText(t.levelHigh)).toBeInTheDocument()
    expect(screen.getByText(t.reasonLeakedCredentials)).toBeInTheDocument()
    expect(screen.getByText(t.reasonAdminConfirmedCompromised)).toBeInTheDocument()
    expect(fetcher).not.toHaveBeenCalled()

    await confirmClear()
    expect(await screen.findByText(t.levelNone)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: t.clear })).toBeNull()
    expect(screen.getByText(t.cleared)).toBeInTheDocument()
    const [url, init] = fetcher.mock.calls[0]
    expect(url).toEndWith('/api/admin/v1/users/user-1/risk/clear')
    expect(init?.method).toBe('POST')
  })

  it('keeps the risk when clearing fails', async () => {
    stubClear(500, {})
    renderRisk(high)
    const dialog = await confirmClear()
    expect(await within(dialog).findByRole('alert')).toBeInTheDocument()
    expect(screen.getByText(t.levelHigh)).toBeInTheDocument()
  })

  it('offers nothing to clear without a risk', () => {
    renderRisk({ level: 'none', reasons: [] })
    expect(screen.getByText(t.levelNone)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: t.clear })).toBeNull()
  })
})
