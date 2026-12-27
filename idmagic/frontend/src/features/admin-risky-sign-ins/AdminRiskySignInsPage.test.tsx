import type { RiskySignIn } from '../../types'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import type { RiskySignInPage } from '../../api'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { chooseSelectValue } from '../../test/select'
import { AdminRiskySignInsPage } from './AdminRiskySignInsPage'
import { adminRiskySignInsDictionary } from './AdminRiskySignInsPage.i18n'

const t = adminRiskySignInsDictionary.en

const signIn = (overrides: Partial<RiskySignIn> = {}): RiskySignIn => ({
  id: 'risky-1',
  user_id: 'user-1',
  preferred_username: 'alice',
  detected_at: '2026-12-20T00:00:00Z',
  risk_level: 'medium',
  risk_signals: ['unfamiliar_device', 'unfamiliar_network'],
  ip: '198.51.100.7',
  user_agent: 'Mozilla/5.0',
  state: 'unreviewed',
  ...overrides,
})

const pageOf = (signIns: RiskySignIn[], overrides: Partial<RiskySignInPage> = {}) => ({
  signIns,
  hasFirst: false,
  previousCursor: null,
  nextCursor: null,
  lastCursor: null,
  totalItems: signIns.length,
  totalPages: 1,
  currentPage: 1,
  pageSize: 50,
  ...overrides,
})

const response = (status: number, body: unknown) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
  headers: new Headers(),
})

async function renderPage(
  page: RiskySignInPage,
  props: Partial<Parameters<typeof AdminRiskySignInsPage>[0]> = {},
) {
  const onNavigate = mock()
  await renderWithRouter(
    <AdminRiskySignInsPage csrfToken="csrf" initial={page} onNavigate={onNavigate} {...props} />,
  )
  return onNavigate
}

async function confirmInDialog(name: string) {
  fireEvent.click(screen.getByRole('button', { name }))
  const dialog = await screen.findByRole('dialog')
  expect(dialog).toHaveTextContent('alice')
  fireEvent.click(within(dialog).getByRole('button', { name }))
}

describe('AdminRiskySignInsPage', () => {
  afterEach(() => restoreGlobals())

  //spec:covers REQ-AUTHENTICATION-048: 一覧は、ユーザー、水準、信号、送信元、確認の状態を示す。
  it('shows who signed in, from where, and why it was risky', async () => {
    await renderPage(pageOf([signIn(), signIn({ id: 'risky-2', preferred_username: undefined })]))
    const rows = screen.getAllByRole('row').slice(1)
    for (const text of [
      'alice',
      t.levelMedium,
      t.signalUnfamiliarDevice,
      t.signalUnfamiliarNetwork,
      '198.51.100.7',
      t.stateUnreviewed,
    ])
      expect(rows[0]).toHaveTextContent(text)
    expect(rows[1]).toHaveTextContent(t.deletedUser)
  })

  //spec:covers REQ-AUTHENTICATION-048: 一覧は、IP の国と、IP の情報による信号を示す。
  //spec:covers REQ-AUTHENTICATION-058: リスクのあるサインインのページは、IP のデータの提供元へのリンクを示す。
  it('shows the country, the IP signals, and who provides the IP data', async () => {
    await renderPage(
      pageOf([
        signIn({
          country_code: 'BR',
          risk_signals: [
            'unfamiliar_country',
            'unfamiliar_asn',
            'impossible_travel',
            'anonymous_ip',
          ],
        }),
      ]),
      { ipDataSources: [{ name: 'DB-IP', url: 'https://db-ip.com' }] },
    )
    for (const text of [
      'Brazil',
      t.signalUnfamiliarCountry,
      t.signalUnfamiliarASN,
      t.signalImpossibleTravel,
      t.signalAnonymousIP,
    ])
      expect(screen.getAllByRole('row')[1]).toHaveTextContent(text)
    expect(screen.getByRole('link', { name: 'DB-IP' })).toHaveAttribute('href', 'https://db-ip.com')
  })

  it('shows an empty state', async () => {
    await renderPage(pageOf([]))
    expect(screen.getByText(t.empty)).toBeInTheDocument()
  })

  //spec:covers REQ-AUTHENTICATION-049: 安全の確認は、確認ダイアログの後に送り、行の状態を更新する。
  it('confirms a sign-in safe', async () => {
    const fetchMock = mock((_url: string) =>
      Promise.resolve(response(200, signIn({ state: 'confirmed_safe' }))),
    )
    stubGlobal('fetch', fetchMock)
    await renderPage(pageOf([signIn()]))
    await confirmInDialog(t.confirmSafe)
    expect(await screen.findByText(t.safeConfirmed)).toBeInTheDocument()
    expect(String(fetchMock.mock.calls[0]?.[0])).toEndWith(
      '/api/admin/v1/risky-sign-ins/risky-1/confirm-safe',
    )
    expect(screen.getAllByRole('row')[1]).toHaveTextContent(t.stateConfirmedSafe)
    expect(screen.queryByRole('button', { name: t.confirmSafe })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.confirmCompromised })).toBeInTheDocument()
  })

  //spec:covers REQ-AUTHENTICATION-050: 侵害の確認の後、パスワードが変わっていないことと、ユーザーの画面への入口を示す。
  it('points to the user after confirming a sign-in compromised', async () => {
    const fetchMock = mock((_url: string) =>
      Promise.resolve(response(200, signIn({ state: 'confirmed_compromised' }))),
    )
    stubGlobal('fetch', fetchMock)
    await renderPage(pageOf([signIn()]))
    await confirmInDialog(t.confirmCompromised)
    expect(await screen.findByText(t.compromisedConfirmed)).toBeInTheDocument()
    expect(String(fetchMock.mock.calls[0]?.[0])).toEndWith(
      '/api/admin/v1/risky-sign-ins/risky-1/confirm-compromised',
    )
    expect(screen.getByRole('link', { name: t.openUser }).getAttribute('href')).toEndWith(
      '/admin/users/user-1',
    )
  })

  it('keeps the dialog open and the state unchanged when confirming fails', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.reject(new Error('offline'))),
    )
    await renderPage(pageOf([signIn()]))
    await confirmInDialog(t.confirmCompromised)
    const dialog = screen.getByRole('dialog')
    expect(await within(dialog).findByRole('alert')).toBeInTheDocument()
    expect(screen.queryByText(t.compromisedConfirmed)).not.toBeInTheDocument()
  })

  it('drops the cursor when the filter changes and keeps the filter across pages', async () => {
    const onNavigate = await renderPage(pageOf([signIn()], { nextCursor: 'next', totalPages: 2 }), {
      state: 'unreviewed',
      cursor: 'current',
    })
    fireEvent.click(screen.getByRole('button', { name: /next/i }))
    expect(onNavigate).toHaveBeenLastCalledWith({ state: 'unreviewed', cursor: 'next' })
    await chooseSelectValue(
      screen.getByRole('combobox', { name: t.stateFilterLabel }),
      'confirmed_safe',
    )
    await waitFor(() => expect(onNavigate).toHaveBeenLastCalledWith({ state: 'confirmed_safe' }))
  })
})
