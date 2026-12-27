import type { AdminApplicationResponse } from '../../types'
import { afterEach, describe, it, expect, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { screen, fireEvent } from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminApplicationsPage } from './AdminApplicationsListPage'
import { adminApplicationsDictionary } from './AdminApplicationsPage.i18n'
import { commonDictionary } from '../../lib/i18n/common.i18n'

const t = adminApplicationsDictionary.en
const tCommon = commonDictionary.en

const response = (status: number, body: unknown = {}, headers: Record<string, string> = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
  headers: new Headers({
    'Pagination-Total-Items': '0',
    'Pagination-Total-Pages': '0',
    'Pagination-Current-Page': '0',
    'Pagination-Page-Size': '50',
    ...headers,
  }),
})

const app: AdminApplicationResponse = {
  id: 'app-1',
  name: 'Payroll',
  kind: 'federated',
  status: 'active',
  protocol: { type: 'oidc', client_id: 'client-1' },
  category_ids: [],
  category_names: [],
  assigned_subject_count: 0,
  sign_in_policy_summary: '',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

describe('locale', () => {
  afterEach(() => restoreGlobals())

  it('renders the application list in English by default', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { applications: [] }))),
    )
    await renderWithRouter(
      <AdminApplicationsPage csrfToken="csrf" applications={[]} nextCursor={null} />,
    )
    expect(
      screen.getByRole('heading', { level: 1, name: adminApplicationsDictionary.en.pageTitle }),
    ).toBeInTheDocument()
    expect(
      screen.getByText(adminApplicationsDictionary.en.selectApplicationPrompt),
    ).toBeInTheDocument()
  })

  it('renders the application list in Japanese when explicitly selected', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { applications: [] }))),
    )
    await renderWithRouter(
      <AdminApplicationsPage csrfToken="csrf" applications={[]} nextCursor={null} />,
      {
        locale: 'ja',
      },
    )
    expect(
      screen.getByRole('heading', { level: 1, name: adminApplicationsDictionary.ja.pageTitle }),
    ).toBeInTheDocument()
  })
})

describe('AdminApplicationsPage', () => {
  afterEach(() => restoreGlobals())

  //spec:covers REQ-APPLICATION-017: 一覧の詳細ペインにも組み込みアプリケーションの削除操作を出さない。
  it('hides deletion for a protected application', async () => {
    const protectedApp = { ...app, deletion_protected: true }
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { applications: [protectedApp] }))),
    )
    await renderWithRouter(
      <AdminApplicationsPage csrfToken="csrf" applications={[protectedApp]} nextCursor={null} />,
    )
    expect(screen.queryByRole('button', { name: t.deleteApplication })).not.toBeInTheDocument()
  })

  it('links "add application" to the dedicated create route instead of a modal', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { applications: [app] }))),
    )
    await renderWithRouter(
      <AdminApplicationsPage csrfToken="csrf" applications={[app]} nextCursor={null} />,
    )

    expect(screen.getByRole('button', { name: new RegExp(t.addApplication) })).toHaveAttribute(
      'href',
      '/admin/applications/new',
    )
  })

  it('deletes an application and refreshes the list on success', async () => {
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (url.includes('/api/admin/v1/applications') && init?.method === 'DELETE') {
          return Promise.resolve(response(204))
        }
        if (url.includes('/api/admin/v1/applications')) {
          return Promise.resolve(response(200, { applications: [] }))
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(
      <AdminApplicationsPage csrfToken="csrf" applications={[app]} nextCursor={null} />,
    )

    fireEvent.click(screen.getByRole('button', { name: t.deleteApplication }))
    fireEvent.click(screen.getByRole('button', { name: t.confirmDelete }))

    expect(await screen.findByText(t.applicationDeletedNotice)).toBeInTheDocument()
    expect(screen.getByText(t.selectApplicationPrompt)).toBeInTheDocument()
  })

  //spec:covers REQ-APPLICATION-019: 連携したドメインが残る削除の拒否を、API の英文ではなく解除が必要なことの案内で示すこと。
  it('explains a refused deletion of a Microsoft 365 application with domains', async () => {
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (url.includes('/api/admin/v1/applications') && init?.method === 'DELETE') {
          return Promise.resolve(
            response(409, {
              type: 'urn:idmagic:error:entra_relying_party',
              title: 'Entra relying party',
              status: 409,
              detail:
                "Manage this application's trust and removal from Microsoft Entra ID integration.",
            }),
          )
        }
        if (url.endsWith(`/applications/${app.id}`) && !init?.method)
          return Promise.resolve(response(200, { application: app }))
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(
      <AdminApplicationsPage csrfToken="csrf" applications={[app]} nextCursor={null} />,
    )

    fireEvent.click(screen.getByRole('button', { name: t.deleteApplication }))
    fireEvent.click(screen.getByRole('button', { name: t.confirmDelete }))

    expect(await screen.findByText(t.microsoft365DeletionBlocked)).toBeInTheDocument()
  })

  it('shows an error when deleting an application fails', async () => {
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (url.includes('/api/admin/v1/applications') && init?.method === 'DELETE') {
          return Promise.resolve(response(409, { message: 'Could not delete the application.' }))
        }
        if (url.endsWith(`/applications/${app.id}`) && !init?.method)
          return Promise.resolve(response(200, { application: app }))
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(
      <AdminApplicationsPage csrfToken="csrf" applications={[app]} nextCursor={null} />,
    )

    fireEvent.click(screen.getByRole('button', { name: t.deleteApplication }))
    fireEvent.click(screen.getByRole('button', { name: t.confirmDelete }))

    expect(await screen.findByText('Could not delete the application.')).toBeInTheDocument()
  })

  it('navigates to the next addressable page without appending rows', async () => {
    const onPage = mock()
    await renderWithRouter(
      <AdminApplicationsPage
        csrfToken="csrf"
        applications={[app]}
        nextCursor="abc"
        onPage={onPage}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: tCommon.nextPage }))

    expect(onPage).toHaveBeenCalledWith('abc')
    expect(screen.getAllByText('Payroll').length).toBeGreaterThan(0)
  })
})
