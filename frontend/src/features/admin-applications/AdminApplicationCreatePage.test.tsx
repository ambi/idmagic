import { afterEach, describe, it, expect, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { screen, fireEvent, waitFor } from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminApplicationCreatePage } from './AdminApplicationCreatePage'
import { adminApplicationsDictionary } from './AdminApplicationsPage.i18n'

const t = adminApplicationsDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

describe('AdminApplicationCreatePage', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  //spec:covers REQ-FRONTEND-006: 作成の画面が Microsoft Entra ID の連携の入口を、見出しと何に使うかの説明とともに示し、登録の画面へ導くこと。
  it('offers the Microsoft Entra ID integration with a heading and an explanation', async () => {
    await renderWithRouter(<AdminApplicationCreatePage csrfToken="csrf" />)
    const heading = screen.getByRole('heading', { name: t.commonIntegrationsHeading })
    const entrance = screen.getByRole('link', { name: new RegExp(t.entraIdEntryLabel) })
    expect(heading.closest('section')).toContainElement(entrance)
    expect(entrance).toHaveTextContent(t.entraIdEntryDescription)
    expect(entrance).toHaveAttribute('href', '/admin/applications/entra-id/new')
  })

  //spec:covers EX-APPLICATION-001-01: 作成に成功したときのレスポンスがクライアントシークレットを運び、
  // 画面はその値を確認ダイアログで一度だけ示す。詳細画面が二度と示さないことは同じ id の
  // AdminApplicationDetailPage.test.tsx が固定する。
  it('creates an OIDC application and redirects to its detail page after confirming the secret', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (url.includes('/api/admin/v1/applications') && init?.method === 'POST') {
          return Promise.resolve(
            response(201, {
              application: { id: 'app-2', name: 'New App' },
              client_id: 'client-2',
              client_secret: 'secret-2',
            }),
          )
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(<AdminApplicationCreatePage csrfToken="csrf" />)

    fireEvent.change(screen.getByLabelText(t.nameFieldLabel), {
      target: { value: 'New App' },
    })
    fireEvent.change(screen.getByLabelText(t.redirectUriFieldLabel), {
      target: { value: 'https://app.example.com/callback' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.create }))

    expect(await screen.findByText('secret-2')).toBeInTheDocument()
    fireEvent.click(await screen.findByRole('button', { name: t.storedConfirm }))

    await waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith('/admin/applications/app-2'),
    )
  })

  it('shows an error and keeps the form when creation fails', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(409, { message: 'Could not create the application.' }))),
    )
    await renderWithRouter(<AdminApplicationCreatePage csrfToken="csrf" />)

    fireEvent.change(screen.getByLabelText(t.nameFieldLabel), {
      target: { value: 'New App' },
    })
    fireEvent.change(screen.getByLabelText(t.redirectUriFieldLabel), {
      target: { value: 'https://app.example.com/callback' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.create }))

    expect(await screen.findByText('Could not create the application.')).toBeInTheDocument()
    expect(window.location.assign).not.toHaveBeenCalled()
  })

  //spec:covers WCAG22-LABELS-ERRORS: 空白だけの名前の欄に aria-invalid とエラー文を付け、作成ボタンを無効にすること
  it('marks a blank name invalid with a field error', async () => {
    await renderWithRouter(<AdminApplicationCreatePage csrfToken="csrf" />)

    const name = screen.getByLabelText(t.nameFieldLabel)
    fireEvent.change(name, { target: { value: '  ' } })

    expect(name.getAttribute('aria-invalid')).toBe('true')
    expect(name).toHaveAccessibleDescription('Enter a value for this field.')
    expect(screen.getByRole('button', { name: t.create })).toBeDisabled()
  })

  //spec:covers WCAG22-LABELS-ERRORS: URL でないリダイレクト URI を値で名指すエラー文で示し、作成ボタンを無効にすること
  it('names a redirect URI that is not an absolute URL', async () => {
    await renderWithRouter(<AdminApplicationCreatePage csrfToken="csrf" />)

    fireEvent.change(screen.getByLabelText(t.nameFieldLabel), { target: { value: 'New App' } })
    const redirects = screen.getByLabelText(t.redirectUriFieldLabel)
    fireEvent.change(redirects, {
      target: { value: 'https://app.example.com/callback\napp.example.com/other' },
    })

    expect(redirects.getAttribute('aria-invalid')).toBe('true')
    expect(redirects).toHaveAccessibleDescription(
      '"app.example.com/other" is not a URL. Include a scheme and a host, such as https://app.example.com.',
    )
    expect(screen.getByRole('button', { name: t.create })).toBeDisabled()

    fireEvent.change(redirects, { target: { value: 'https://app.example.com/callback' } })
    expect(screen.getByRole('button', { name: t.create })).toBeEnabled()
  })
})
