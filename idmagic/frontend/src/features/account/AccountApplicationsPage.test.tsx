import type { AccountConsentResponse } from '../../types'
import { afterEach, describe, it, expect, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { screen, fireEvent, waitFor } from '@testing-library/react'
import { renderWithRouter as renderWithRouterBase } from '../../test/renderWithRouter'
import {
  AccountApplicationsPage,
  AccountApplicationsPresentation,
  formatAccountConsentDate,
} from './AccountApplicationsPage'
import { accountApplicationsDictionary } from './AccountApplicationsPage.i18n'

const renderWithRouter = (ui: Parameters<typeof renderWithRouterBase>[0]) =>
  renderWithRouterBase(ui, { locale: 'ja' })

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

// 画面のブランディングの取得は 204 ではなく JSON の本文で答える。本文のない成功は undefined になる。
const brandingOr204 = (url: string) =>
  url.endsWith('/api/branding') ? response(200, {}) : response(204)

describe('formatAccountConsentDate', () => {
  it('英語を指定すると英語の日付書式で整形する', () => {
    const value = '2026-01-15T10:30:00Z'
    expect(formatAccountConsentDate(value, 'en')).toBe(
      new Intl.DateTimeFormat('en', { dateStyle: 'medium' }).format(new Date(value)),
    )
  })

  it('formats a valid ISO date string', () => {
    expect(formatAccountConsentDate('2026-01-15T10:30:00Z')).toContain('2026')
  })

  it('returns the raw value for an invalid date string', () => {
    expect(formatAccountConsentDate('not-a-date')).toBe('not-a-date')
  })
})

describe('AccountApplicationsPresentation', () => {
  const consent: AccountConsentResponse = {
    client_id: 'client-1',
    client_name: 'Example App',
    scopes: ['openid', 'profile'],
    state: 'granted',
    granted_at: '2026-01-01T00:00:00Z',
    expires_at: '2027-01-01T00:00:00Z',
  }

  const baseProps = {
    username: 'taro',
    isAdmin: false,
    consents: [consent],
    pending: '',
    error: '',
    notice: '',
    onDismissNotice: mock(),
    onRevoke: mock(),
  }

  it('英語の画面では承認日も英語で表示する', async () => {
    await renderWithRouterBase(<AccountApplicationsPresentation {...baseProps} />, { locale: 'en' })
    const date = new Intl.DateTimeFormat('en', { dateStyle: 'medium' }).format(
      new Date(consent.granted_at),
    )
    expect(
      screen.getByText(accountApplicationsDictionary.en.granted.replace('{date}', date)),
    ).toBeInTheDocument()
  })

  it('shows an empty state when there are no consents', async () => {
    await renderWithRouter(<AccountApplicationsPresentation {...baseProps} consents={[]} />)
    expect(screen.getByText('アクセスを許可したアプリはありません。')).toBeInTheDocument()
  })

  it('renders consent details', async () => {
    await renderWithRouter(<AccountApplicationsPresentation {...baseProps} />)
    expect(screen.getByText('Example App')).toBeInTheDocument()
    expect(screen.getByText('openid')).toBeInTheDocument()
  })

  it('calls onRevoke with the consent when revoke is clicked', async () => {
    const onRevoke = mock()
    await renderWithRouter(<AccountApplicationsPresentation {...baseProps} onRevoke={onRevoke} />)
    fireEvent.click(screen.getByRole('button', { name: /アクセスを取り消す/ }))
    expect(onRevoke).toHaveBeenCalledWith(consent)
  })

  it('names each revoke button after its application so they can be told apart', async () => {
    const onRevoke = mock()
    const other: AccountConsentResponse = {
      ...consent,
      client_id: 'client-2',
      client_name: 'Other App',
    }
    await renderWithRouter(
      <AccountApplicationsPresentation
        {...baseProps}
        consents={[consent, other]}
        onRevoke={onRevoke}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: '「Other App」へのアクセスを取り消す' }))
    expect(onRevoke).toHaveBeenCalledWith(other)
  })

  it('disables the revoke button while pending for that client', async () => {
    await renderWithRouter(<AccountApplicationsPresentation {...baseProps} pending="client-1" />)
    expect(screen.getByRole('button', { name: /取り消し中/ })).toBeDisabled()
  })

  it('shows an error message when present', async () => {
    await renderWithRouter(<AccountApplicationsPresentation {...baseProps} error="失敗しました" />)
    expect(screen.getByText('失敗しました')).toBeInTheDocument()
  })
})

describe('AccountApplicationsPage', () => {
  const consent: AccountConsentResponse = {
    client_id: 'client-1',
    client_name: 'Example App',
    scopes: ['openid', 'profile'],
    state: 'granted',
    granted_at: '2026-01-01T00:00:00Z',
    expires_at: '2027-01-01T00:00:00Z',
  }

  afterEach(() => restoreGlobals())

  //spec:covers WCAG22-STATUS: 同意の取り消し結果を status で通知する。
  it('revokes access and removes the application with a notice', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) => Promise.resolve(brandingOr204(url))),
    )
    await renderWithRouter(
      <AccountApplicationsPage
        csrfToken="csrf"
        username="taro"
        isAdmin={false}
        consents={[consent]}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: /アクセスを取り消す/ }))

    expect(await screen.findByRole('status')).toHaveTextContent(/アクセスを取り消しました/)
    expect(screen.queryByText('Example App')).not.toBeInTheDocument()
  })

  //spec:covers WCAG22-STATUS: 同意の取り消し失敗を alert として通知する。
  it('shows an error message when revoking fails', async () => {
    stubGlobal(
      'fetch',
      mock().mockResolvedValue(response(500, { message: '一時的に利用できません' })),
    )
    await renderWithRouter(
      <AccountApplicationsPage
        csrfToken="csrf"
        username="taro"
        isAdmin={false}
        consents={[consent]}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: /アクセスを取り消す/ }))

    expect(await screen.findByRole('alert')).toHaveTextContent('一時的に利用できません')
    expect(screen.getByText('Example App')).toBeInTheDocument()
    await waitFor(() =>
      expect(screen.getByRole('button', { name: /アクセスを取り消す/ })).toBeEnabled(),
    )
  })
})
