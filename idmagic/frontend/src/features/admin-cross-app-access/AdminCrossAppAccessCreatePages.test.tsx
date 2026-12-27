import type {
  AdminApplicationResponse,
  AdminOAuth2ClientResponse,
  IdentityProviderConnection,
} from '../../types'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { chooseSelectValue, selectOptionValues } from '../../test/select'
import { renderWithRouter } from '../../test/renderWithRouter'
import {
  AdminCrossAppAccessNewIssuePage,
  AdminCrossAppAccessNewRedeemPage,
} from './AdminCrossAppAccessCreatePages'
import { adminCrossAppAccessDictionary } from './AdminCrossAppAccessPage.i18n'

const t = adminCrossAppAccessDictionary.en
const originalFetch = globalThis.fetch
afterEach(() => {
  globalThis.fetch = originalFetch
})

const clients = [
  { client_id: 'agent-client', client_name: 'Agent', client_type: 'confidential' },
  { client_id: 'spa', client_name: 'Browser app', client_type: 'public' },
] as AdminOAuth2ClientResponse[]
const applications = [
  { id: 'app-1', name: 'Chat', protocol: { type: 'oidc', client_id: 'chat-rp' } },
  { id: 'app-2', name: 'Payroll', protocol: { type: 'saml', entity_id: 'payroll' } },
] as AdminApplicationResponse[]
const providers = [
  { id: 'idp-1', display_name: 'Corporate', protocol: 'oidc' },
  { id: 'idp-2', display_name: 'Legacy', protocol: 'saml' },
] as IdentityProviderConnection[]

function captureBody() {
  const bodies: unknown[] = []
  // 失敗を返し、画面を移動させずに送った内容だけを確かめる。
  globalThis.fetch = mock(async (_input: RequestInfo | URL, init?: RequestInit) => {
    bodies.push(JSON.parse(String(init?.body)))
    return new Response(null, { status: 500 })
  }) as unknown as typeof fetch
  return bodies
}

const fill = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } })

describe('Cross App Access policy registration', () => {
  //spec:covers REQ-OAUTH2-139: 発行の許可は機密クライアントと OIDC のアプリケーションを名前で選ばせ、アプリケーションの client_id を送り、authorization_details は詳細設定に置く。
  it('picks the client and application of an issue policy', async () => {
    const bodies = captureBody()
    await renderWithRouter(
      <AdminCrossAppAccessNewIssuePage
        csrfToken="csrf"
        clients={clients}
        applications={applications}
      />,
    )
    const submit = screen.getByRole('button', { name: t.register })
    expect(submit).toBeDisabled()
    expect(screen.getByLabelText(t.detailTypesLabel).closest('details')).not.toHaveAttribute('open')
    const client = screen.getByLabelText(t.clientIdLabel)
    expect(await selectOptionValues(client)).toEqual(['agent-client'])
    await chooseSelectValue(client, 'agent-client')
    expect(client).toHaveTextContent('Agent (agent-client)')
    const application = screen.getByLabelText(t.relyingPartyLabel)
    expect(await selectOptionValues(application)).toEqual(['chat-rp'])
    await chooseSelectValue(application, 'chat-rp')
    expect(application).toHaveTextContent('Chat')
    fill(t.audienceLabel, 'https://auth.example.com/')
    fill(t.targetClientLabel, 'target')
    fill(t.resourcesLabel, 'https://api.example.com/')
    fill(t.scopesLabel, 'chat.read')
    expect(submit).toBeEnabled()
    fireEvent.submit(submit.closest('form') as HTMLFormElement)
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(bodies[0]).toEqual({
      client_id: 'agent-client',
      audience: 'https://auth.example.com/',
      relying_party_client_id: 'chat-rp',
      target_client_id: 'target',
      resources: ['https://api.example.com/'],
      scopes: ['chat.read'],
      authorization_detail_types: [],
      release_email: false,
    })
  })

  //spec:covers REQ-OAUTH2-139: 受け入れの許可は OIDC の接続と機密クライアントを名前で選ばせる。
  it('picks the provider and client of a redeem policy', async () => {
    const bodies = captureBody()
    await renderWithRouter(
      <AdminCrossAppAccessNewRedeemPage csrfToken="csrf" clients={clients} providers={providers} />,
    )
    const provider = screen.getByLabelText(t.providerLabel)
    expect(await selectOptionValues(provider)).toEqual(['idp-1'])
    await chooseSelectValue(provider, 'idp-1')
    expect(provider).toHaveTextContent('Corporate')
    await chooseSelectValue(screen.getByLabelText(t.clientIdLabel), 'agent-client')
    fill(t.scopesLabel, 'files.read')
    fireEvent.submit(
      screen.getByRole('button', { name: t.register }).closest('form') as HTMLFormElement,
    )
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(bodies[0]).toEqual({
      provider_id: 'idp-1',
      client_id: 'agent-client',
      scopes: ['files.read'],
    })
  })

  //spec:covers REQ-OAUTH2-139: 選ぶ対象がなければ、その登録の画面へ案内する。
  it('links to registration when there is nothing to pick', async () => {
    await renderWithRouter(
      <AdminCrossAppAccessNewRedeemPage csrfToken="csrf" clients={[]} providers={[]} />,
    )
    expect(screen.getByRole('link', { name: t.addProvider }).getAttribute('href')).toEndWith(
      '/admin/identity-providers/new',
    )
    expect(screen.getByRole('link', { name: t.addApplication }).getAttribute('href')).toEndWith(
      '/admin/applications/new',
    )
    expect(screen.getByRole('button', { name: t.register })).toBeDisabled()
  })
})
