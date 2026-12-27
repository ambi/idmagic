import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import {
  AdminWagProviderDetailPage,
  AdminWagProviderEditPage,
  WagProviderForm,
} from './AdminWagProviders'
import { WagAcceptanceCard } from './WagAcceptanceCard'
import { wagDictionary } from './Wag.i18n'

const t = wagDictionary.en
const provider = {
  id: 'provider-1',
  name: 'External workloads',
  issuer: 'https://issuer.example/tenant',
  profile: 'wag' as const,
  identity_claim: 'sub',
  enabled: true,
}
const response = (status: number, body: unknown) => ({
  ok: status < 400,
  status,
  headers: new Headers(),
  json: async () => body,
})
const fill = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } })
afterEach(() => {
  restoreGlobals()
  sessionStorage.clear()
})

//spec:covers REQ-WORKLOADIDENTITY-024: 発行元を一回で登録し、テナントの受け入れ状態を変えず詳細へ移る。
it('registers a generic issuer without enabling tenant acceptance', async () => {
  const fetchMock = mock((_url: string, _init?: RequestInit) =>
    Promise.resolve(response(201, provider)),
  )
  const assign = mock()
  stubGlobal('fetch', fetchMock)
  stubGlobal('location', { assign, pathname: '/', search: '' })
  await renderWithRouter(<WagProviderForm csrfToken="csrf" profile="wag" />)
  fill(t.name, provider.name)
  fill(t.issuer, provider.issuer)
  fill(t.jwksUri, 'https://issuer.example/keys')
  // 個体を識別しないクレームは選べない (REQ-WORKLOADIDENTITY-020)。
  fill(t.identityClaim, 'jti')
  expect(screen.getByRole('button', { name: t.register })).toBeDisabled()
  fill(t.identityClaim, 'agent')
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
    identity_claim: 'agent',
  })
  expect(String(assign.mock.calls[0][0])).toContain('/wag-providers/provider-1')
})

//spec:covers REQ-WORKLOADIDENTITY-024: Claude Managed Agents の登録では、種類が決めている識別クレームと区別クレームの欄を示さない。
it('asks only for the fields a Claude Managed Agents issuer needs', async () => {
  await renderWithRouter(<WagProviderForm csrfToken="csrf" profile="claude_managed_agents" />)
  expect(screen.getByLabelText(t.audienceTenant)).toBeInTheDocument()
  expect(screen.queryByLabelText(t.identityClaim)).toBeNull()
  expect(screen.queryByLabelText(t.partitionName)).toBeNull()
})

//spec:covers REQ-WORKLOADIDENTITY-024: 編集では種類を変える欄を示さず、拒否されたら入力を保つ。
it('keeps edited input and saved keys when an update is refused', async () => {
  const fetchMock = mock((_url: string, _init?: RequestInit) =>
    Promise.resolve(
      response(400, { type: 'urn:idmagic:error:invalid_request', detail: 'Update refused.' }),
    ),
  )
  const assign = mock()
  stubGlobal('fetch', fetchMock)
  stubGlobal('location', { assign, pathname: '/', search: '' })
  await renderWithRouter(<AdminWagProviderEditPage csrfToken="csrf" provider={provider} />)
  expect(screen.queryByRole('combobox', { name: t.kind })).toBeNull()
  fill(t.name, 'Updated name')
  fireEvent.click(screen.getByRole('button', { name: t.save }))
  expect(await screen.findByRole('alert')).toHaveTextContent('Update refused.')
  expect(screen.getByLabelText(t.name)).toHaveValue('Updated name')
  expect(assign).not.toHaveBeenCalled()
  expect(JSON.parse(String(fetchMock.mock.calls[0][1]?.body))).toEqual({ name: 'Updated name' })
})

it('changes tenant acceptance only after confirmation and reads the current state again', async () => {
  const fetchMock = mock((_url: string, _init?: RequestInit) =>
    Promise.resolve(response(200, { enabled: true })),
  )
  const onChange = mock()
  stubGlobal('fetch', fetchMock)
  await renderWithRouter(
    <WagAcceptanceCard csrfToken="csrf" settings={{ enabled: false }} onChange={onChange} />,
  )
  fireEvent.click(screen.getByRole('button', { name: t.enableAcceptance }))
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: t.cancel }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: t.enableAcceptance }))
  expect(fetchMock).not.toHaveBeenCalled()
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: t.confirm }))
  expect(await screen.findByRole('status')).toHaveTextContent(t.saved)
  expect(fetchMock.mock.calls.map(([, init]) => init?.method ?? 'GET')).toEqual(['PUT', 'GET'])
  expect(JSON.parse(String(fetchMock.mock.calls[0][1]?.body))).toEqual({ enabled: true })
  expect(onChange).toHaveBeenCalledWith({ enabled: true })
})

it('confirms provider disable and displays freshly loaded detail', async () => {
  const requests: string[] = []
  stubGlobal('fetch', async (url: string, init?: RequestInit) => {
    if (!url.includes('/wag-providers/')) return response(200, {})
    requests.push(init?.method ?? 'GET')
    return response(200, { ...provider, enabled: false, name: 'Reloaded provider' })
  })
  await renderWithRouter(<AdminWagProviderDetailPage csrfToken="csrf" provider={provider} />)
  fireEvent.click(screen.getByRole('button', { name: t.disable }))
  expect(requests).toEqual([])
  expect(screen.getByRole('dialog')).toHaveTextContent(provider.name)
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: t.confirm }))
  expect(await screen.findByText(t.saved)).toBeInTheDocument()
  expect(screen.getByText('Reloaded provider')).toBeInTheDocument()
  expect(requests).toEqual(['PATCH', 'GET'])
})
