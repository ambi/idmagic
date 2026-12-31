import type { ApiTokenMetadata } from '../types'
import { afterEach, beforeEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../test/globals'
import * as adminAPI from './admin'
import {
  addAdminGroupMember,
  assignApplication,
  bindAdminAgentCredential,
  clearAdminUserRequiredAction,
  createApiToken,
  createAdminApplication,
  createAdminGroup,
  deleteAdminAgent,
  deleteAdminApplication,
  deleteAdminGroup,
  deleteAdminUser,
  disableAdminAgent,
  disableTenantKey,
  enableAdminAgent,
  killAdminAgent,
  issueApplicationClientSecret,
  listAdminUserSessions,
  listApiTokens,
  removeAdminGroupMember,
  restoreAdminUser,
  revokeAdminUserSession,
  revokeAllAdminUserSessions,
  revokeApiToken,
  revokeApplicationClientSecret,
  rotateTenantSigningKey,
  setAdminUserDisabled,
  setAdminUserRequiredAction,
  unassignApplication,
  unbindAdminAgentCredential,
  updateAdminAgent,
  updateAdminApplication,
  updateAdminGroup,
  updateAdminSettings,
  updateAdminUser,
  updateOidcApplicationSettings,
  updateApplicationSamlConfig,
  updateApplicationWsFedConfig,
  uploadApplicationIcon,
  updateTenantUserAttributeSchema,
} from './admin'

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

let fetchMock = mock().mockResolvedValue(response(204))

describe('admin API client', () => {
  beforeEach(() => {
    fetchMock = mock().mockResolvedValue(response(204))
    stubGlobal('fetch', fetchMock)
  })
  afterEach(() => restoreGlobals())

  it('client secret の追加発行・個別失効契約を ID encode と CSRF 付きで送信する', async () => {
    const credentials = [
      {
        credential_id: 'credential/a b',
        created_at: '2026-08-01T00:00:00Z',
        expires_at: '2026-10-30T00:00:00Z',
        status: 'active' as const,
      },
    ]
    const fetchMock = mock()
      .mockResolvedValueOnce(
        response(201, {
          client_secret: 'one-time-secret',
          credential: credentials[0],
          credentials,
        }),
      )
      .mockResolvedValueOnce(response(200, { credentials }))
    stubGlobal('fetch', fetchMock)

    await issueApplicationClientSecret('csrf', 'app/a b', 90)
    await revokeApplicationClientSecret('csrf', 'app/a b', 'credential/a b')

    const calls = fetchMock.mock.calls
    expect(calls[0][0]).toContain('/api/admin/v1/applications/app%2Fa%20b/oidc/client-secrets')
    expect(calls[0][1]).toEqual(
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ expires_in_days: 90 }),
      }),
    )
    expect(calls[1][0]).toContain(
      '/api/admin/v1/applications/app%2Fa%20b/oidc/client-secrets/credential%2Fa%20b',
    )
    expect(calls[1][1]).toEqual(expect.objectContaining({ method: 'DELETE' }))
  })

  it('Directory Connector の実行を正しい URL と envelope で読み、無効化に CSRF を送る', async () => {
    fetchMock = mock()
      .mockResolvedValueOnce(response(200, { runs: null }))
      .mockResolvedValueOnce(response(200, { id: 'run/1' }))
      .mockResolvedValueOnce(response(200, { id: 'connector/1' }))
    stubGlobal('fetch', fetchMock)

    await expect(adminAPI.listDirectoryIngestionRuns('connector/1')).resolves.toEqual([])
    await adminAPI.getDirectoryIngestionRun('connector/1', 'run/1')
    await adminAPI.disableDirectoryConnector('csrf-token', 'connector/1')

    const calls = fetchMock.mock.calls as [string, RequestInit][]
    expect(calls[0][0]).toContain('/api/admin/v1/directory-connectors/connector%2F1/ingestion-runs')
    expect(calls[1][0]).toContain(
      '/api/admin/v1/directory-connectors/connector%2F1/ingestion-runs/run%2F1',
    )
    expect(calls[2][0]).toContain('/api/admin/v1/directory-connectors/connector%2F1/disable')
    expect(calls[2][1]).toEqual(
      expect.objectContaining({
        method: 'POST',
        headers: expect.objectContaining({ 'X-CSRF-Token': 'csrf-token' }),
      }),
    )
  })

  it('MCP resource server 管理契約を公開する', () => {
    expect(adminAPI).toEqual(
      expect.objectContaining({
        listMcpResourceServers: expect.any(Function),
        createMcpResourceServer: expect.any(Function),
        updateMcpResourceServer: expect.any(Function),
        deleteMcpResourceServer: expect.any(Function),
      }),
    )
  })

  it('MCP resource server 管理契約を正しい envelope・URL・CSRF で送受信する', async () => {
    const resourceServer = {
      tenant_id: 'tenant-1',
      id: 'resource/a b',
      resource: 'https://mcp.example.com',
      name: 'Example MCP',
      scopes: ['docs.read'],
      state: 'active' as const,
      access_token_ttl_seconds: 300,
      dpop_bound_access_tokens_required: false,
      created_at: '2026-07-20T00:00:00Z',
      updated_at: '2026-07-20T00:00:00Z',
    }
    fetchMock = mock()
      .mockResolvedValueOnce(response(200, { resource_servers: [resourceServer] }))
      .mockResolvedValueOnce(response(201, resourceServer))
      .mockResolvedValueOnce(response(200, resourceServer))
      .mockResolvedValueOnce(response(204))
    stubGlobal('fetch', fetchMock)

    await expect(adminAPI.listMcpResourceServers()).resolves.toEqual([resourceServer])
    await adminAPI.createMcpResourceServer('csrf', {
      resource: resourceServer.resource,
      name: resourceServer.name,
      scopes: resourceServer.scopes,
      state: resourceServer.state,
    })
    await adminAPI.updateMcpResourceServer('csrf', resourceServer.id, {
      name: 'Renamed MCP',
      scopes: ['docs.read', 'docs.write'],
      state: 'disabled',
    })
    await adminAPI.deleteMcpResourceServer('csrf', resourceServer.id)

    const calls = fetchMock.mock.calls
    expect(calls.map(([url]) => url)).toEqual([
      expect.stringContaining('/api/admin/v1/mcp-resource-servers'),
      expect.stringContaining('/api/admin/v1/mcp-resource-servers'),
      expect.stringContaining('/api/admin/v1/mcp-resource-servers/resource%2Fa%20b'),
      expect.stringContaining('/api/admin/v1/mcp-resource-servers/resource%2Fa%20b'),
    ])
    expect(calls[1][1]).toEqual(expect.objectContaining({ method: 'POST' }))
    expect(calls[2][1]).toEqual(
      expect.objectContaining({
        method: 'PATCH',
        body: JSON.stringify({
          name: 'Renamed MCP',
          scopes: ['docs.read', 'docs.write'],
          state: 'disabled',
        }),
      }),
    )
    expect(calls[3][1]).toEqual(expect.objectContaining({ method: 'DELETE' }))
    expect(
      calls.slice(1).every(([, init]) => new Headers(init?.headers).get('X-CSRF-Token') === 'csrf'),
    ).toBe(true)
  })

  it('ユーザーとグループの破壊的な管理操作を CSRF 保護して送る', async () => {
    const id = 'user/a b'
    await updateAdminUser('csrf', id, { roles: ['admin'] })
    await setAdminUserRequiredAction('csrf', id, 'reset/password')
    await clearAdminUserRequiredAction('csrf', id, 'reset/password')
    await setAdminUserDisabled('csrf', id, true)
    await setAdminUserDisabled('csrf', id, false)
    await deleteAdminUser('csrf', id)
    await deleteAdminUser('csrf', id, { purge: true })
    await restoreAdminUser('csrf', id)
    await createAdminGroup('csrf', { name: 'operators' })
    await updateAdminGroup('csrf', 'group/a b', { description: 'updated' })
    await addAdminGroupMember('csrf', 'group/a b', id)
    await removeAdminGroupMember('csrf', 'group/a b', id)
    await deleteAdminGroup('csrf', 'group/a b')

    const calls = fetchMock.mock.calls
    expect(calls.map(([url]) => url)).toEqual(
      expect.arrayContaining([
        expect.stringContaining('/api/admin/v1/users/user%2Fa%20b'),
        expect.stringContaining('/required-actions/reset%2Fpassword'),
        expect.stringContaining('/api/admin/v1/users/user%2Fa%20b/disable'),
        expect.stringContaining('/api/admin/v1/users/user%2Fa%20b/enable'),
        expect.stringContaining('/api/admin/v1/users/user%2Fa%20b?purge=true'),
        expect.stringContaining('/api/admin/v1/groups/group%2Fa%20b/members/user%2Fa%20b'),
      ]),
    )
    expect(
      calls
        .filter(([, init]) => init?.method)
        .every(([, init]) => new Headers(init?.headers).get('X-CSRF-Token') === 'csrf'),
    ).toBe(true)
    expect(
      calls.find(([url]) => String(url).includes('/users/user%2Fa%20b?purge=true'))?.[1],
    ).toEqual(expect.objectContaining({ method: 'DELETE' }))
  })

  it('セッション管理が正しい URL に CSRF 保護付きで送る', async () => {
    fetchMock = mock().mockResolvedValue(response(200, { sessions: [] }))
    stubGlobal('fetch', fetchMock)
    await listAdminUserSessions('user/a b')
    await revokeAdminUserSession('csrf', 'user/a b', 'session/1')
    await revokeAllAdminUserSessions('csrf', 'user/a b')

    const calls = fetchMock.mock.calls
    expect(calls.map(([url]) => url)).toEqual([
      expect.stringContaining('/api/admin/v1/users/user%2Fa%20b/sessions'),
      expect.stringContaining('/api/admin/v1/users/user%2Fa%20b/sessions/session%2F1/revoke'),
      expect.stringContaining('/api/admin/v1/users/user%2Fa%20b/sessions/revoke-all'),
    ])
    expect(new Headers(calls[0][1]?.headers).get('X-CSRF-Token')).toBeNull()
    expect(calls[1][1]).toEqual(expect.objectContaining({ method: 'POST' }))
    expect(calls[2][1]).toEqual(expect.objectContaining({ method: 'POST' }))
    expect(
      calls.slice(1).every(([, init]) => new Headers(init?.headers).get('X-CSRF-Token') === 'csrf'),
    ).toBe(true)
  })

  it('エージェントとアプリケーションの高リスク操作を正しい URL と本文へ直列化する', async () => {
    const id = 'app/alpha beta'
    await updateAdminAgent('csrf', 'agent/a b', { name: 'Agent' })
    await disableAdminAgent('csrf', 'agent/a b')
    await enableAdminAgent('csrf', 'agent/a b')
    await killAdminAgent('csrf', 'agent/a b')
    await bindAdminAgentCredential('csrf', 'agent/a b', 'client/a b')
    await unbindAdminAgentCredential('csrf', 'agent/a b', 'client/a b')
    await deleteAdminAgent('csrf', 'agent/a b')
    await createAdminApplication('csrf', {
      name: 'Portal',
      type: 'oidc',
      redirect_uris: ['https://app/callback'],
    })
    await updateAdminApplication('csrf', id, { status: 'disabled' })
    await updateOidcApplicationSettings('csrf', id, { oidc: { scope: 'openid' } })
    await updateApplicationWsFedConfig('csrf', id, { audience: 'urn:app' })
    await updateApplicationSamlConfig('csrf', id, { audience: 'urn:app' })
    await assignApplication('csrf', id, { subject_type: 'user', subject_id: 'user/a b' })
    await unassignApplication('csrf', id, 'user', 'user/a b')
    await deleteAdminApplication('csrf', id)

    const calls = fetchMock.mock.calls
    expect(calls.map(([url]) => url)).toEqual(
      expect.arrayContaining([
        expect.stringContaining('/api/admin/v1/agents/agent%2Fa%20b/credentials/client%2Fa%20b'),
        expect.stringContaining('/api/admin/v1/applications/app%2Falpha%20beta/oidc'),
        expect.stringContaining('/api/admin/v1/applications/app%2Falpha%20beta/wsfed'),
        expect.stringContaining('/api/admin/v1/applications/app%2Falpha%20beta/saml'),
        expect.stringContaining('/assignments/user/user%2Fa%20b'),
      ]),
    )
    expect(calls.find(([url]) => String(url).endsWith('/applications'))?.[1]).toEqual(
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({
          name: 'Portal',
          type: 'oidc',
          redirect_uris: ['https://app/callback'],
        }),
      }),
    )
  })

  it('鍵・設定の更新を CSRF 保護し、管理 API の失敗を呼び出し元へ伝える', async () => {
    await rotateTenantSigningKey('csrf')
    await disableTenantKey('csrf', 'kid/a b')
    await updateAdminSettings('csrf', { display_name: 'New tenant' })
    await updateTenantUserAttributeSchema('csrf', [])
    await revokeApiToken('csrf', 'token/a b')

    expect(fetch).toHaveBeenCalledWith(
      expect.stringContaining('/api/admin/v1/keys/kid%2Fa%20b/disable'),
      expect.objectContaining({
        method: 'POST',
        headers: expect.objectContaining({ 'X-CSRF-Token': 'csrf' }),
      }),
    )
    expect(fetch).toHaveBeenCalledWith(
      expect.stringContaining('/api/admin/v1/tenant/user-attribute-schema'),
      expect.objectContaining({ method: 'PUT', body: JSON.stringify({ attributes: [] }) }),
    )

    stubGlobal(
      'fetch',
      mock().mockResolvedValue(response(403, { error: 'forbidden', message: 'denied' })),
    )
    await expect(deleteAdminUser('csrf', 'user')).rejects.toEqual(
      expect.objectContaining({
        name: 'AuthenticationAPIError',
        code: 'forbidden',
        message: 'denied',
      }),
    )
  })

  it('multipart uploadでもProblem Detailsのdetailとtypeを伝える', async () => {
    stubGlobal(
      'fetch',
      mock().mockResolvedValue(
        response(422, {
          type: 'urn:idmagic:error:invalid_icon',
          title: 'Invalid icon',
          detail: 'The icon format is not supported.',
        }),
      ),
    )

    await expect(
      uploadApplicationIcon('csrf', 'app', new File(['icon'], 'icon.png')),
    ).rejects.toMatchObject({
      message: 'The icon format is not supported.',
      code: 'invalid_icon',
    })
  })

  it('API token 管理契約を scopes 付きで新 endpoint へ送受信する', async () => {
    const token: ApiTokenMetadata = {
      id: 'token/a b',
      jti: 'jti/a b',
      user_id: 'user-1',
      description: 'SCIM',
      scopes: ['scim:users:read'],
      audience: 'https://idmagic.example/api/admin/v1',
      created_at: '2026-07-23T00:00:00Z',
    }
    fetchMock = mock()
      .mockResolvedValueOnce(response(200, { tokens: [token] }))
      .mockResolvedValueOnce(response(201, { token: 'header.payload.signature', meta: token }))
      .mockResolvedValueOnce(response(204))
    stubGlobal('fetch', fetchMock)

    await expect(listApiTokens()).resolves.toEqual([token])
    await createApiToken('csrf', {
      description: 'SCIM',
      scopes: ['scim:users:read'],
      expiry_days: 7,
    })
    await revokeApiToken('csrf', token.id)

    const calls = fetchMock.mock.calls
    expect(calls.map(([url]) => String(url))).toEqual([
      expect.stringContaining('/api/admin/v1/api-tokens'),
      expect.stringContaining('/api/admin/v1/api-tokens'),
      expect.stringContaining('/api/admin/v1/api-tokens/token%2Fa%20b'),
    ])
    expect(calls[1][1]).toEqual(
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({
          description: 'SCIM',
          scopes: ['scim:users:read'],
          expiry_days: 7,
        }),
      }),
    )
  })
})
