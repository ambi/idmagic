import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import type { UpstreamOAuthConnector } from '../../types'
import { AdminUpstreamOAuthPage } from './AdminUpstreamOAuthPage'
import { chooseSelectValue } from '../../test/select'
import { AdminUpstreamOAuthCreatePage } from './AdminUpstreamOAuthCreatePage'
import { adminUpstreamOAuthDictionary } from './AdminUpstreamOAuthPage.i18n'
import { executionRuleProblems } from './executionRuleProblems'
import { serviceTemplates } from './serviceTemplates'

const t = adminUpstreamOAuthDictionary.en
const connector: UpstreamOAuthConnector = {
  id: 'c1',
  tenant_id: 'tenant',
  name: 'Calendar',
  status: 'active',
  authorization_endpoint: 'https://idp.example/authorize',
  token_endpoint: 'https://idp.example/token',
  client_id: 'client',
  token_endpoint_auth_method: 'client_secret_basic',
  client_secret_configured: true,
  allowed_scopes: ['read'],
  rules: [],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}
const originalFetch = globalThis.fetch

afterEach(() => {
  globalThis.fetch = originalFetch
})

//spec:covers REQ-UPSTREAMOAUTH-019: どのテンプレートの初期値も、サーバーの検証と同じ規則を満たすこと
describe('serviceTemplates', () => {
  it('offers the five services with valid initial values', () => {
    expect(serviceTemplates.map((template) => template.name)).toEqual([
      'Google Workspace',
      'Microsoft 365',
      'Slack',
      'GitHub',
      'Box',
    ])
    for (const template of serviceTemplates) {
      expect(executionRuleProblems(template.rules, template.allowed_scopes.split(' '))).toEqual(
        template.rules.map(() => ({})),
      )
    }
  })
})

describe('AdminUpstreamOAuthPage', () => {
  it('stops a connector through the status update', async () => {
    const calls: { method?: string; body?: unknown }[] = []
    globalThis.fetch = mock(async (_input: RequestInfo | URL, init?: RequestInit) => {
      calls.push({ method: init?.method, body: init?.body })
      const body =
        init?.method === 'PATCH' ? connector : { items: [{ ...connector, status: 'disabled' }] }
      return new Response(JSON.stringify(body), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    }) as unknown as typeof fetch
    await renderWithRouter(<AdminUpstreamOAuthPage csrfToken="csrf" connectors={[connector]} />)
    fireEvent.click(screen.getByRole('button', { name: t.disable }))
    fireEvent.click(
      (await screen.findByRole('dialog')).querySelector('button:last-child') as HTMLButtonElement,
    )
    await waitFor(() => expect(screen.getByRole('button', { name: t.enable })).toBeInTheDocument())
    expect(calls[0]).toEqual({ method: 'PATCH', body: JSON.stringify({ status: 'disabled' }) })
  })

  it('does not delete without confirmation', async () => {
    const fetcher = mock(async () => new Response(null, { status: 204 }))
    globalThis.fetch = fetcher as unknown as typeof fetch
    await renderWithRouter(<AdminUpstreamOAuthPage csrfToken="csrf" connectors={[connector]} />)
    fireEvent.click(screen.getByRole('button', { name: t.delete }))
    expect(fetcher).not.toHaveBeenCalled()
  })

  it('shows the redirect URL to register at the external service', async () => {
    await renderWithRouter(<AdminUpstreamOAuthPage csrfToken="csrf" connectors={[connector]} />)
    expect(screen.getByText(/\/api\/upstream-oauth\/v1\/callback\/c1$/)).toBeInTheDocument()
  })

  //spec:covers REQ-UPSTREAMOAUTH-019: テンプレートがエンドポイント、認証方式、スコープ、規則を埋め、資格情報だけを足して登録でき、JSON の欄を持たないこと
  it('registers an external service from a template', async () => {
    const calls: unknown[] = []
    globalThis.fetch = mock(async (_input: RequestInfo | URL, init?: RequestInit) => {
      calls.push(JSON.parse(String(init?.body)))
      return Response.json(connector, { status: 201 })
    }) as unknown as typeof fetch
    const onCreated = mock()
    await renderWithRouter(<AdminUpstreamOAuthCreatePage csrfToken="csrf" onCreated={onCreated} />)
    await chooseSelectValue(screen.getByLabelText(t.template), 'slack')
    expect(document.querySelector('textarea')).toBeNull()
    fireEvent.change(screen.getByLabelText(t.clientId), { target: { value: 'client' } })
    fireEvent.change(screen.getByLabelText(t.clientSecret), { target: { value: 'secret' } })
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    await waitFor(() => expect(onCreated).toHaveBeenCalled())
    expect(calls).toEqual([
      {
        name: 'Slack',
        authorization_endpoint: 'https://slack.com/oauth/v2_user/authorize',
        token_endpoint: 'https://slack.com/api/oauth.v2.user.access',
        token_endpoint_auth_method: 'client_secret_post',
        client_id: 'client',
        client_secret: 'secret',
        allowed_scopes: ['search:read.public'],
        rules: [
          {
            id: 'mcp',
            method: 'POST',
            origin: 'https://mcp.slack.com',
            path_prefix: '/mcp',
            required_scopes: ['search:read.public'],
          },
        ],
      },
    ])
  })

  //spec:covers REQ-UPSTREAMOAUTH-019, REQ-UPSTREAMOAUTH-001: 規則を行で編集し、サーバーが拒む値を保存の前に欄へ示すこと
  it('edits execution rules as rows and shows invalid values', async () => {
    const calls: { rules?: unknown }[] = []
    globalThis.fetch = mock(async (_input: RequestInfo | URL, init?: RequestInit) => {
      calls.push(JSON.parse(String(init?.body)))
      return Response.json(connector, { status: 201 })
    }) as unknown as typeof fetch
    await renderWithRouter(<AdminUpstreamOAuthCreatePage csrfToken="csrf" onCreated={() => {}} />)
    const input = (label: string, value: string) =>
      fireEvent.change(screen.getByLabelText(label), { target: { value } })
    input(t.name, 'Calendar')
    input(t.clientId, 'client')
    input(t.clientSecret, 'secret')
    input(t.authorizationEndpoint, 'https://idp.example/authorize')
    input(t.tokenEndpoint, 'https://idp.example/token')
    input(t.allowedScopes, 'read write')
    const register = screen.getByRole('button', { name: t.register })
    expect(register).toBeEnabled()
    fireEvent.click(screen.getByRole('button', { name: t.ruleAdd }))
    expect(register).toBeDisabled()
    for (const value of ['http://api.example', 'https://api.example/v1', 'https://API.example']) {
      input(t.ruleOrigin, value)
      expect(screen.getByLabelText(t.ruleOrigin)).toHaveAccessibleDescription(t.ruleOriginInvalid)
    }
    input(t.ruleOrigin, 'https://api.example')
    for (const value of ['events', '/events/../admin']) {
      input(t.rulePath, value)
      expect(screen.getByLabelText(t.rulePath)).toHaveAccessibleDescription(t.rulePathInvalid)
    }
    input(t.rulePath, '/events')
    await chooseSelectValue(screen.getByLabelText(t.ruleMethod), 'DELETE')
    fireEvent.click(screen.getByRole('checkbox', { name: 'write' }))
    input(t.allowedScopes, 'read')
    expect(screen.getByText(t.ruleScopeNotAllowed)).toBeInTheDocument()
    expect(register).toBeDisabled()
    input(t.allowedScopes, 'read write')
    fireEvent.click(register)
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0]?.rules).toEqual([
      {
        id: 'rule-1',
        method: 'DELETE',
        origin: 'https://api.example',
        path_prefix: '/events',
        required_scopes: ['write'],
      },
    ])
  })

  //spec:covers WCAG22-LABELS-ERRORS: サーバーが拒む端点を欄のエラー文で示し、登録ボタンを無効にすること
  it('asks for https endpoints without a user name or a fragment', async () => {
    await renderWithRouter(<AdminUpstreamOAuthCreatePage csrfToken="csrf" onCreated={() => {}} />)

    const endpoint = screen.getByLabelText(t.authorizationEndpoint)
    for (const value of ['http://idp.example/authorize', 'https://user@idp.example/authorize']) {
      fireEvent.change(endpoint, { target: { value } })
      expect(endpoint.getAttribute('aria-invalid')).toBe('true')
      expect(endpoint).toHaveAccessibleDescription(
        'Enter a URL that starts with https:// and has no user name or # fragment.',
      )
    }
    expect(screen.getByRole('button', { name: t.register })).toBeDisabled()
    fireEvent.change(endpoint, { target: { value: 'https://idp.example/authorize' } })
    expect(endpoint.getAttribute('aria-invalid')).toBeNull()
  })
})
