import { act, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, mock } from 'bun:test'
import { AdminShell } from '../components/AdminShell'
import { AdminTheme } from '../components/AdminTheme'
import type { Locale } from '../lib/i18n'
import { shellDictionary } from '../lib/i18n/shell.i18n'
import { restoreGlobals, stubGlobal } from '../test/globals'
import { renderWithRouter } from '../test/renderWithRouter'
import { requirePortalAccount } from './-guards'

const origin = 'https://idp.test'

function openTenant(base: string) {
  stubGlobal('location', {
    origin,
    hostname: 'idp.test',
    port: '',
    href: `${origin}${base}/admin/users`,
    pathname: `${base}/admin/users`,
    search: '',
    assign: mock(),
    replace: mock(),
  })
}

// 表示名もブランドも同じ二つのテナントを返す。
function answer(url: string) {
  if (url.endsWith('/api/branding')) return Response.json({ product_name: 'Shared brand' })
  const realm = url.match(/realms\/([^/]+)/)?.[1] ?? 'by-host'
  return Response.json({ csrf_token: 'csrf', id: 'u', realm, tenant_display_name: 'Shared name' })
}

const load = () => requirePortalAccount('admin', '/admin/users', '')

const renderShell = (locale: Locale = 'en') =>
  renderWithRouter(
    <AdminTheme>
      <AdminShell active="users" title="Users">
        <p>content</p>
      </AdminShell>
    </AdminTheme>,
    { locale },
  )

const tenantOf = (locale: Locale = 'en') =>
  within(screen.getByRole('banner')).queryByRole('region', {
    name: shellDictionary[locale].currentTenant,
  })

describe('管理コンソールのヘッダーのテナント', () => {
  beforeEach(() => {
    sessionStorage.clear()
    sessionStorage.setItem(
      'ra_oidc_token_admin',
      JSON.stringify({ accessToken: 'token', expiresAt: Date.now() + 120_000 }),
    )
    stubGlobal(
      'fetch',
      mock(async (url: string) => answer(url)),
    )
  })
  afterEach(() => restoreGlobals())

  //spec:covers REQ-FRONTEND-012: 表示名とブランドが同じ二つのテナントを realm で区別し、切り替えの取得が終わるまで前のテナントを見せない。
  it('distinguishes two tenants that share a name and a brand', async () => {
    openTenant('/realms/alpha')
    await renderShell()
    expect(tenantOf()).toBeNull()
    await act(load)
    expect(await screen.findByText('Shared brand')).toBeInTheDocument()
    expect(tenantOf()).toHaveTextContent('Shared name')
    expect(tenantOf()).toHaveTextContent('alpha')
    expect(tenantOf()).not.toHaveTextContent('Shared brand')

    openTenant('/realms/beta')
    let finish!: () => void
    const pending = new Promise<void>((resolve) => (finish = resolve))
    stubGlobal(
      'fetch',
      mock(async (url: string) => {
        await pending
        return answer(url)
      }),
    )
    let loading!: Promise<unknown>
    await act(async () => {
      loading = load()
    })
    expect(tenantOf()).toBeNull()
    await act(async () => {
      finish()
      await loading
    })
    expect(tenantOf()).toHaveTextContent('beta')
    expect(tenantOf()).not.toHaveTextContent('alpha')
  })

  //spec:covers REQ-FRONTEND-012: 切り替えた後に届いた前のテナントの応答で、今のテナントの表示を置き換えない。
  it('ignores a late answer from the previous tenant', async () => {
    let finish!: () => void
    const pending = new Promise<void>((resolve) => (finish = resolve))
    stubGlobal(
      'fetch',
      mock(async (url: string) => {
        if (url.includes('/realms/old/api/auth')) await pending
        return answer(url)
      }),
    )
    openTenant('/realms/old')
    const late = load()
    await Promise.resolve()
    await Promise.resolve()
    openTenant('/realms/new')
    await renderShell()
    await act(load)
    expect(tenantOf()).toHaveTextContent('new')
    await act(async () => {
      finish()
      await late
    })
    expect(tenantOf()).toHaveTextContent('new')
  })

  //spec:covers REQ-FRONTEND-012: 取得に失敗したらテナントの表示を消し、入口が realm を含まないサブドメイン方式でも応答の realm を示す。
  it('clears the tenant when loading fails and shows the realm on a tenant host', async () => {
    openTenant('')
    await renderShell('ja')
    await act(load)
    expect(tenantOf('ja')).toHaveTextContent('by-host')

    stubGlobal(
      'fetch',
      mock(async () => Response.json({ type: 'about:blank' }, { status: 503 })),
    )
    await act(async () => {
      await expect(load()).rejects.toThrow()
    })
    expect(tenantOf('ja')).toBeNull()
  })
})
