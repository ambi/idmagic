import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import {
  AdminWagProviderFormPage,
  AdminWagProvidersPage,
  AdminWagProviderDetailPage,
} from './AdminWagProviders'
import { wagDictionary } from './Wag.i18n'

const t = wagDictionary.en
const newPolicy = {
  resource: 'https://mcp.example/mcp',
  scopes: ['tools:read'],
  default_scopes: ['tools:read'],
}
const provider = {
  id: 'provider-1',
  name: 'External workloads',
  issuer: 'https://issuer.example/tenant',
  profile: 'wag' as const,
  enabled: true,
  policies: [{ id: 'policy-1', ...newPolicy }],
}
const response = (status: number, body: unknown) => ({
  ok: status < 400,
  status,
  headers: new Headers(),
  json: async () => body,
})
afterEach(() => {
  restoreGlobals()
  sessionStorage.clear()
})

//spec:covers REQ-WORKLOADIDENTITY-024: 発行元とポリシーを一回で登録し、テナントの受け入れ状態を変えず詳細へ移る。
it('registers issuer and policies together without enabling tenant acceptance', async () => {
  const fetchMock = mock((_url: string, _init?: RequestInit) =>
    Promise.resolve(response(201, provider)),
  )
  const assign = mock()
  stubGlobal('fetch', fetchMock)
  stubGlobal('location', { assign, pathname: '/', search: '' })
  await renderWithRouter(<AdminWagProviderFormPage csrfToken="csrf" />)
  for (const [label, value] of [
    [t.name, provider.name],
    [t.issuer, provider.issuer],
    [t.jwksUri, 'https://issuer.example/keys'],
    [t.policies, JSON.stringify(provider.policies)],
  ]) {
    fireEvent.change(screen.getByLabelText(label), { target: { value } })
  }
  // 登録ではポリシーの id を指定させない (REQ-WORKLOADIDENTITY-020)。
  expect(screen.getByRole('button', { name: t.register })).toBeDisabled()
  fireEvent.change(screen.getByLabelText(t.policies), {
    target: { value: JSON.stringify([newPolicy]) },
  })
  fireEvent.click(screen.getByRole('button', { name: t.register }))
  await waitFor(() => expect(assign).toHaveBeenCalled())
  expect(fetchMock.mock.calls).toHaveLength(1)
  const [url, init] = fetchMock.mock.calls[0]
  expect(url).toContain('/wag-providers')
  expect(init?.method).toBe('POST')
  expect(JSON.parse(String(init?.body))).toEqual({
    name: provider.name,
    issuer: provider.issuer,
    profile: 'wag',
    jwks_uri: 'https://issuer.example/keys',
    policies: [newPolicy],
  })
  expect(String(assign.mock.calls[0][0])).toContain('/wag-providers/provider-1')
})

//spec:covers REQ-WORKLOADIDENTITY-024: 既存の発行ポリシーの ID を保って送信し、拒否されたら入力を保つ。
it('keeps edited input, saved keys and policy ids when policy update is refused', async () => {
  const fetchMock = mock((_url: string, _init?: RequestInit) =>
    Promise.resolve(
      response(400, { type: 'urn:idmagic:error:invalid_request', detail: 'Policy refused.' }),
    ),
  )
  const assign = mock()
  stubGlobal('fetch', fetchMock)
  stubGlobal('location', { assign, pathname: '/', search: '' })
  await renderWithRouter(<AdminWagProviderFormPage csrfToken="csrf" provider={provider} />)
  fireEvent.change(screen.getByLabelText(t.name), { target: { value: 'Updated name' } })
  fireEvent.click(screen.getByRole('button', { name: t.save }))
  expect(await screen.findByRole('alert')).toHaveTextContent('Policy refused.')
  expect(screen.getByLabelText(t.name)).toHaveValue('Updated name')
  expect(assign).not.toHaveBeenCalled()
  const body = JSON.parse(String(fetchMock.mock.calls[0][1]?.body))
  expect(body).toEqual({ name: 'Updated name', policies: provider.policies })
})

it('changes tenant acceptance only after confirmation and reads the current state again', async () => {
  const fetchMock = mock((_url: string, _init?: RequestInit) =>
    Promise.resolve(response(200, { enabled: true })),
  )
  stubGlobal('fetch', fetchMock)
  await renderWithRouter(
    <AdminWagProvidersPage csrfToken="csrf" providers={[]} settings={{ enabled: false }} />,
  )
  fireEvent.click(screen.getByRole('button', { name: t.enableAcceptance }))
  expect(fetchMock).not.toHaveBeenCalled()
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: t.confirm }))
  expect(await screen.findByRole('status')).toHaveTextContent(t.saved)
  expect(fetchMock.mock.calls.map(([, init]) => init?.method ?? 'GET')).toEqual(['PUT', 'GET'])
  expect(JSON.parse(String(fetchMock.mock.calls[0][1]?.body))).toEqual({ enabled: true })
})

it('confirms provider disable and displays freshly loaded detail', async () => {
  const fetchMock = mock((_url: string, _init?: RequestInit) =>
    Promise.resolve(response(200, { ...provider, enabled: false, name: 'Reloaded provider' })),
  )
  stubGlobal('fetch', fetchMock)
  await renderWithRouter(<AdminWagProviderDetailPage csrfToken="csrf" provider={provider} />)
  fireEvent.click(screen.getByRole('button', { name: t.disable }))
  expect(fetchMock).not.toHaveBeenCalled()
  expect(screen.getByRole('dialog')).toHaveTextContent(provider.name)
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: t.confirm }))
  expect(await screen.findByRole('status')).toHaveTextContent(t.saved)
  expect(screen.getByText('Reloaded provider')).toBeInTheDocument()
  expect(fetchMock.mock.calls.map(([, init]) => init?.method ?? 'GET')).toEqual(['PATCH', 'GET'])
})

it('does not submit invalid policies and preserves the exact claims in valid policies', async () => {
  const fetchMock = mock((_url: string, _init?: RequestInit) =>
    Promise.resolve(response(200, provider)),
  )
  stubGlobal('fetch', fetchMock)
  const assign = mock()
  stubGlobal('location', { assign, pathname: '/', search: '' })
  await renderWithRouter(<AdminWagProviderFormPage csrfToken="csrf" provider={provider} />)
  const policies = screen.getByLabelText(t.policies)
  for (const value of [
    '{',
    '[]',
    JSON.stringify([{ resource: 'http://mcp.example', scopes: ['read'] }]),
    JSON.stringify([{ ...provider.policies[0], default_scopes: ['admin'] }]),
    JSON.stringify([
      { ...provider.policies[0], claims: [{ name: 'nickname', value: 'display-only' }] },
    ]),
  ]) {
    fireEvent.change(policies, { target: { value } })
    expect(policies).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByRole('button', { name: t.save })).toBeDisabled()
    fireEvent.submit(policies.closest('form')!)
  }
  expect(fetchMock).not.toHaveBeenCalled()
  const valid = [{ ...provider.policies[0], claims: [{ name: 'workspace', value: ' exact ' }] }]
  fireEvent.change(policies, { target: { value: JSON.stringify(valid) } })
  fireEvent.click(screen.getByRole('button', { name: t.save }))
  await waitFor(() => expect(assign).toHaveBeenCalled())
  expect(JSON.parse(String(fetchMock.mock.calls[0][1]?.body)).policies).toEqual(valid)
})

it('cancelling tenant acceptance does not change the saved state', async () => {
  const fetchMock = mock()
  stubGlobal('fetch', fetchMock)
  await renderWithRouter(
    <AdminWagProvidersPage csrfToken="csrf" providers={[]} settings={{ enabled: false }} />,
  )
  fireEvent.click(screen.getByRole('button', { name: t.enableAcceptance }))
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: t.cancel }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(fetchMock).not.toHaveBeenCalled()
  expect(screen.getByRole('button', { name: t.enableAcceptance })).toBeInTheDocument()
})
