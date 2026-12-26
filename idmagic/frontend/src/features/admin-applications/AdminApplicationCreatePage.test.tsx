import { afterEach, describe, it, expect, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { screen, fireEvent, waitFor } from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminApplicationCreatePage } from './AdminApplicationCreatePage'
import { adminApplicationsDictionary } from './AdminApplicationsPage.i18n'
import { applicationTemplatesDictionary } from './ApplicationTemplates.i18n'

const t = adminApplicationsDictionary.en
const templatesT = applicationTemplatesDictionary.en

const catalogTemplates = [
  {
    id: 'github-enterprise-cloud-organization',
    kind: 'template',
    name: 'GitHub Enterprise Cloud',
    publisher: 'GitHub',
    description: { ja: 'GitHub の組織', en: 'A GitHub organization.' },
    protocol: 'saml',
    inputs: [],
    verified_at: '2026-12-05',
    verification: 'documentation',
    sources: ['https://docs.github.com'],
  },
  {
    id: 'microsoft-entra-id',
    kind: 'dedicated_registration',
    name: 'Microsoft Entra ID',
    publisher: 'Microsoft',
    description: { ja: 'Microsoft 365 へサインイン', en: 'Sign in to Microsoft 365 with IdMagic.' },
    inputs: [],
    verified_at: '2026-10-24',
    verification: 'documentation',
    sources: ['https://learn.microsoft.com'],
  },
]

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

describe('AdminApplicationCreatePage', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  //spec:covers REQ-FRONTEND-006: 作成の画面が Microsoft Entra ID の連携を、統合テンプレートのカタログの一項目として何に使うかの説明とともに示し、登録の画面へ導くこと。
  //spec:covers REQ-APPLICATION-020: カタログのテンプレートの項目がテンプレートからの作成の画面へ、Microsoft Entra ID の項目が専用の登録の画面へ進ませること。
  it('lists the integration templates and leads each item to its creation screen', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/api/admin/v1/application-templates')) {
          return Promise.resolve(response(200, { templates: catalogTemplates }))
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(<AdminApplicationCreatePage csrfToken="csrf" />)

    const heading = await screen.findByRole('heading', { name: templatesT.catalogHeading })
    const entra = await screen.findByRole('link', { name: /Microsoft Entra ID/ })
    expect(heading.closest('section')).toContainElement(entra)
    expect(entra).toHaveTextContent('Sign in to Microsoft 365 with IdMagic.')
    expect(entra).toHaveAttribute('href', '/admin/applications/entra-id/new')
    expect(screen.getByRole('link', { name: /GitHub Enterprise Cloud/ })).toHaveAttribute(
      'href',
      '/admin/applications/templates/github-enterprise-cloud-organization/new',
    )
    // テンプレートを使わない作成のフォームは同じ画面に残る。
    expect(screen.getByLabelText(t.nameFieldLabel)).toBeInTheDocument()
  })

  //spec:covers REQ-APPLICATION-020: カタログを読み込めないとき、その旨を示し、テンプレートを使わない作成を続けさせること。
  it('explains a catalog that cannot be loaded and keeps the custom form', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(500, {}))),
    )
    await renderWithRouter(<AdminApplicationCreatePage csrfToken="csrf" />)

    expect(await screen.findByText(templatesT.catalogLoadFailed)).toBeInTheDocument()
    expect(screen.getByLabelText(t.nameFieldLabel)).toBeEnabled()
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

  //spec:covers REQ-APPLICATION-007: CIMD の作成フォームは URL とスコープ上限を送り、文書が決める設定を送らない。
  it('allows a CIMD URL without supplying client metadata or a secret', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const fetch = mock((_url: string, init?: RequestInit) => {
      if (init?.method === 'POST') {
        return Promise.resolve(response(201, { application: { id: 'cimd-app' } }))
      }
      return Promise.resolve(response(200, { templates: [] }))
    })
    stubGlobal('fetch', fetch)
    await renderWithRouter(<AdminApplicationCreatePage csrfToken="csrf" />)

    fireEvent.change(screen.getByLabelText(t.nameFieldLabel), { target: { value: 'Claude Code' } })
    fireEvent.click(screen.getByRole('combobox', { name: t.oidcRegistrationFieldLabel }))
    const option = await screen.findByRole('option', { name: t.oidcMetadataDocumentLabel })
    fireEvent.pointerDown(option)
    fireEvent.click(option)
    expect(screen.queryByLabelText(t.redirectUriFieldLabel)).not.toBeInTheDocument()
    fireEvent.change(screen.getByLabelText(t.clientIdMetadataDocumentFieldLabel), {
      target: { value: 'https://claude.ai/oauth/claude-code-client-metadata' },
    })
    fireEvent.change(screen.getByLabelText(t.cimdScopeFieldLabel), { target: { value: 'mcp' } })
    fireEvent.click(screen.getByRole('button', { name: t.create }))

    await waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith('/admin/applications/cimd-app'),
    )
    const post = fetch.mock.calls.find(([, request]) => request?.method === 'POST')
    expect(JSON.parse(String(post?.[1]?.body))).toEqual({
      name: 'Claude Code',
      type: 'oidc',
      client_id_metadata_document: 'https://claude.ai/oauth/claude-code-client-metadata',
      scope: 'mcp',
    })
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
