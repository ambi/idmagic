import type { AdminConsentResponse } from '../../types'
import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter as renderWithRouterBase } from '../../test/renderWithRouter'
import {
  AdminConsentsPage,
  ConsentStateBadge,
  filterAdminConsents,
  NameWithId,
} from './AdminConsentsPage'
import { adminConsentsDictionary } from './AdminConsentsPage.i18n'

const consent: AdminConsentResponse = {
  user_id: 'user-1',
  preferred_username: 'taro',
  client_id: 'client-1',
  client_name: 'Payroll',
  scopes: ['openid', 'profile'],
  state: 'granted',
  granted_at: '2026-01-01T00:00:00Z',
  expires_at: '2026-02-01T00:00:00Z',
}

describe('filterAdminConsents', () => {
  it('matches a normalized query against user, client, state, and scopes', () => {
    expect(filterAdminConsents([consent], '  PROFILE ')).toEqual([consent])
    expect(filterAdminConsents([consent], 'missing')).toEqual([])
  })
})

describe('consent presentation components', () => {
  it('keeps an identifier as supporting text and renders the state', () => {
    render(
      <>
        <NameWithId name="taro" id="user-1" />
        <ConsentStateBadge state="granted" />
      </>,
    )

    expect(screen.getByText('taro')).toBeInTheDocument()
    expect(screen.getByText('user-1')).toBeInTheDocument()
    expect(screen.getByText(adminConsentsDictionary.en.stateGranted)).toBeInTheDocument()
  })
})

describe('AdminConsentsPage', () => {
  afterEach(() => restoreGlobals())

  it('renders in English by default', async () => {
    await renderWithRouterBase(<AdminConsentsPage csrfToken="csrf" consents={[]} />)
    expect(
      screen.getByRole('heading', { name: adminConsentsDictionary.en.pageTitle }),
    ).toBeInTheDocument()
    expect(
      screen.getByText(adminConsentsDictionary.en.noMatchingConsentsNotice),
    ).toBeInTheDocument()
  })

  it('renders in Japanese when explicitly selected', async () => {
    await renderWithRouterBase(<AdminConsentsPage csrfToken="csrf" consents={[consent]} />, {
      locale: 'ja',
    })
    expect(
      screen.getByRole('heading', { name: adminConsentsDictionary.ja.pageTitle }),
    ).toBeInTheDocument()
    expect(screen.getByText(adminConsentsDictionary.ja.detailsHeading)).toBeInTheDocument()
  })

  //spec:covers WCAG22-KEYBOARD: 同じ利用者の同意を、利用者とアプリケーションを名前に持つボタンで選び分けられ、選択状態と詳細が選んだ行に一致する。行の取り消しの操作を始めても選択は変わらない。
  it('selects a consent through a named button and leaves the selection when a row action starts', async () => {
    const other = {
      ...consent,
      client_id: 'client-2',
      client_name: 'Expenses',
      scopes: ['expenses:read'],
    }
    await renderWithRouterBase(<AdminConsentsPage csrfToken="csrf" consents={[consent, other]} />)
    const [table] = screen.getAllByRole('table').map((element) => within(element))
    const first = table.getByRole('button', { name: /taro.*Payroll/ })
    const second = table.getByRole('button', { name: /taro.*Expenses/ })
    expect(first).toHaveAttribute('aria-pressed', 'true')
    expect(second).toHaveAttribute('aria-pressed', 'false')

    fireEvent.click(
      table.getAllByRole('button', { name: adminConsentsDictionary.en.revoke })[1] as HTMLElement,
    )
    expect(first).toHaveAttribute('aria-pressed', 'true')
    expect(second).toHaveAttribute('aria-pressed', 'false')
    expect(screen.queryByText('expenses:read')).not.toBeInTheDocument()

    fireEvent.click(second)
    expect(first).toHaveAttribute('aria-pressed', 'false')
    expect(second).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByText('expenses:read')).toBeInTheDocument()
  })

  it('keeps the selected consent when another consent is revoked', async () => {
    const other: AdminConsentResponse = {
      ...consent,
      client_id: 'client-2',
      client_name: 'Expenses',
    }
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (init?.method === 'DELETE' || init?.method === 'POST') {
          return Promise.resolve(new Response(null, { status: 204 }))
        }
        if (url.includes('/consents')) {
          return Promise.resolve(
            Response.json({ consents: [consent, { ...other, state: 'revoked' }] }),
          )
        }
        return Promise.resolve(Response.json({}))
      }),
    )
    await renderWithRouterBase(<AdminConsentsPage csrfToken="csrf" consents={[consent, other]} />)
    const [table] = screen.getAllByRole('table').map((element) => within(element))

    fireEvent.click(
      table.getAllByRole('button', { name: adminConsentsDictionary.en.revoke })[1] as HTMLElement,
    )
    await act(async () => {
      fireEvent.click(
        screen.getByRole('button', { name: adminConsentsDictionary.en.confirmRevoke }),
      )
    })

    expect(await screen.findByText(adminConsentsDictionary.en.revokedNotice)).toBeInTheDocument()
    expect(table.getByText(adminConsentsDictionary.en.stateRevoked)).toBeInTheDocument()
    expect(table.getByRole('button', { name: /taro.*Payroll/ })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    expect(table.getByRole('button', { name: /taro.*Expenses/ })).toHaveAttribute(
      'aria-pressed',
      'false',
    )
  })
})
