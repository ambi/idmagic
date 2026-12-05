import { afterEach, describe, expect, it, mock } from 'bun:test'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminApplicationTemplateCreatePage } from './AdminApplicationTemplateCreatePage'
import { applicationTemplatesDictionary } from './ApplicationTemplates.i18n'

const t = applicationTemplatesDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

const github = {
  id: 'github-enterprise-cloud-organization',
  kind: 'template',
  name: 'GitHub Enterprise Cloud',
  publisher: 'GitHub',
  description: { ja: 'GitHub の組織', en: 'Sign in to a GitHub organization.' },
  protocol: 'saml',
  inputs: [
    {
      key: 'organization',
      label: { ja: '組織の名前', en: 'Organization name' },
      help: { ja: '組織の URL の名前', en: 'The name in the organization URL.' },
      format: 'dns_label',
      example: 'octo-org',
    },
  ],
  saml: {
    entity_id: 'https://github.com/orgs/{organization}',
    acs_url: 'https://github.com/orgs/{organization}/saml/consume',
    launch_url: 'https://github.com/orgs/{organization}/sso',
    name_id_format: 'urn:oasis:names:tc:SAML:2.0:nameid-format:persistent',
    name_id_source: 'user_id',
    sign_response: false,
    rules: [{ claim_type: 'emails', source: 'user_attribute', source_key: 'email' }],
  },
  verified_at: '2026-12-05',
  verification: 'documentation',
  sources: ['https://docs.github.com/saml-reference'],
}

const entra = {
  id: 'microsoft-entra-id',
  kind: 'dedicated_registration',
  name: 'Microsoft Entra ID',
  publisher: 'Microsoft',
  description: { ja: 'Entra', en: 'Entra' },
  inputs: [],
  verified_at: '2026-10-24',
  verification: 'documentation',
  sources: ['https://learn.microsoft.com'],
}

describe('AdminApplicationTemplateCreatePage', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  //spec:covers REQ-APPLICATION-021: 画面が入力の欄と案内、入力から作る entityID と ACS URL、開示するクレーム、確認日、出典と、実機で確かめていないことを示し、作成した詳細へ進むこと。
  it('previews the settings, explains the verification and creates the application', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const fetchMock = mock((url: string, init?: RequestInit) => {
      if (url.includes('/api/admin/v1/application-templates')) {
        return Promise.resolve(response(200, { templates: [entra, github] }))
      }
      if (url.includes('/api/admin/v1/applications/from-template') && init?.method === 'POST') {
        return Promise.resolve(
          response(201, { application: { id: 'app-9', name: 'GitHub Enterprise Cloud' } }),
        )
      }
      throw new Error(`unexpected fetch ${url}`)
    })
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(
      <AdminApplicationTemplateCreatePage csrfToken="csrf" templateID={github.id} />,
    )

    const organization = await screen.findByLabelText(/Organization name/)
    expect(screen.getByText('The name in the organization URL.')).toBeInTheDocument()
    expect(screen.getByText(t.verificationDocumentation)).toBeInTheDocument()
    expect(screen.getByText(`${t.verifiedAtLabel}: 2026-12-05`)).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'https://docs.github.com/saml-reference' }),
    ).toBeInTheDocument()
    expect(screen.getByText('emails ← email')).toBeInTheDocument()

    fireEvent.change(organization, { target: { value: ' octo-org ' } })
    expect(screen.getByText('https://github.com/orgs/octo-org/saml/consume')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: t.create }))
    await waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith('/admin/applications/app-9'),
    )
    const post = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')
    expect(JSON.parse(String(post?.[1]?.body))).toEqual({
      template_id: github.id,
      inputs: { organization: 'octo-org' },
    })
  })

  //spec:covers REQ-APPLICATION-021: 形式に合わない組織の名前を欄のエラーで示し、作成を送らないこと。
  it('rejects an organization name that could change the host or path', async () => {
    const fetchMock = mock((_url: string, _init?: RequestInit) =>
      Promise.resolve(response(200, { templates: [github] })),
    )
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(
      <AdminApplicationTemplateCreatePage csrfToken="csrf" templateID={github.id} />,
    )

    const organization = await screen.findByLabelText(/Organization name/)
    fireEvent.change(organization, { target: { value: 'evil.example/x' } })
    expect(organization.getAttribute('aria-invalid')).toBe('true')
    expect(organization).toHaveAccessibleDescription(t.dnsLabelInvalid)
    fireEvent.click(screen.getByRole('button', { name: t.create }))
    expect(fetchMock.mock.calls.some(([, init]) => init?.method === 'POST')).toBe(false)
  })

  it('does not offer a dedicated registration as a template', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { templates: [entra] }))),
    )
    await renderWithRouter(
      <AdminApplicationTemplateCreatePage csrfToken="csrf" templateID={entra.id} />,
    )
    expect(await screen.findByText(t.templateNotFound)).toBeInTheDocument()
  })

  it('keeps the input and shows the reason when the server refuses', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock((_url: string, init?: RequestInit) =>
        Promise.resolve(
          init?.method === 'POST'
            ? response(409, {
                message: 'A relying party or service provider with this identifier already exists.',
              })
            : response(200, { templates: [github] }),
        ),
      ),
    )
    await renderWithRouter(
      <AdminApplicationTemplateCreatePage csrfToken="csrf" templateID={github.id} />,
    )
    const organization = await screen.findByLabelText(/Organization name/)
    fireEvent.change(organization, { target: { value: 'octo-org' } })
    fireEvent.click(screen.getByRole('button', { name: t.create }))

    expect(
      await screen.findByText(
        'A relying party or service provider with this identifier already exists.',
      ),
    ).toBeInTheDocument()
    expect(organization).toHaveValue('octo-org')
    expect(window.location.assign).not.toHaveBeenCalled()
  })
})
