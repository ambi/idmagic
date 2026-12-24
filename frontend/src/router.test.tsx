import { afterEach, describe, expect, it, mock } from 'bun:test'
import { render, screen } from '@testing-library/react'
import { request, UnauthenticatedError } from './api/core'
import { commonDictionary } from './lib/i18n/common.i18n'
import { ErrorScreen } from './router'
import { restoreGlobals, stubGlobal } from './test/globals'

const t = commonDictionary.en

function openPath(pathname: string) {
  stubGlobal('location', { ...window.location, pathname, search: '' })
}

function respondWith(status: number, body: object = {}) {
  stubGlobal(
    'fetch',
    mock().mockResolvedValue({
      ok: false,
      status,
      headers: new Headers(),
      json: async () => body,
    }),
  )
}

// 画面の読み込みと同じく request() を通して、応答からエラーを作る。
async function loaderError(): Promise<unknown> {
  return request('/api/admin/v1/users').catch((error: unknown) => error)
}

function expectNoSignIn() {
  expect(screen.queryByText(t.signInAgain)).toBeNull()
  expect(screen.queryByText(t.cannotContinueAuthentication)).toBeNull()
}

describe('ErrorScreen', () => {
  afterEach(() => restoreGlobals())

  it('does not blame the session for a rendering failure', () => {
    render(<ErrorScreen error={new TypeError('null is not an object')} />)
    expect(screen.getByText(t.pageFailedTitle)).toBeInTheDocument()
    expect(screen.queryByText(t.sessionExpiredMessage)).toBeNull()
    expect(screen.queryByText(t.signInAgain)).toBeNull()
  })

  it('still reports authentication failures as authentication failures', () => {
    render(<ErrorScreen error={new UnauthenticatedError('expired', 'unauthenticated')} />)
    expect(screen.getByText(t.cannotContinueAuthentication)).toBeInTheDocument()
  })

  it('shows a server failure with reload instead of sign-in', async () => {
    //spec:covers REQ-FRONTEND-008: 読み込みの 5xx はサーバーの失敗として再読み込みを示し、再ログインを示さない。
    openPath('/realms/acme/admin/users')
    respondWith(500, { title: 'Internal Server Error' })
    render(<ErrorScreen error={await loaderError()} />)
    expect(screen.getByText(t.serverFailedMessage)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.reloadPage })).toBeInTheDocument()
    expectNoSignIn()
  })

  it('shows forbidden and not found on portal pages without sign-in', async () => {
    //spec:covers REQ-FRONTEND-008: ポータルの 403 と 404 は権限の不足と見つからないことを示し、ポータルの最初の画面へ導き、再ログインを示さない。
    openPath('/realms/acme/admin/users')
    respondWith(403, { type: 'urn:idmagic:error:forbidden', title: 'Forbidden' })
    const forbidden = render(<ErrorScreen error={await loaderError()} />)
    expect(screen.getByText(t.forbiddenTitle)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: t.openAdmin })).toBeInTheDocument()
    expectNoSignIn()
    forbidden.unmount()

    respondWith(404, { type: 'urn:idmagic:error:not_found', title: 'Not Found' })
    render(<ErrorScreen error={await loaderError()} />)
    expect(screen.getByText(t.notFoundTitle)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: t.openAdmin })).toBeInTheDocument()
    expectNoSignIn()
  })

  it('refuses the gateway console like the admin console', async () => {
    //spec:covers REQ-FRONTEND-011: admin のロールを持たない利用者には、ゲートウェイ コンソールでも権限の不足を示す。未認証なら管理コンソールと同じく再ログインへ導く。
    openPath('/realms/acme/gateway/servers')
    respondWith(403, { type: 'urn:idmagic:error:forbidden', title: 'Forbidden' })
    const forbidden = render(<ErrorScreen error={await loaderError()} />)
    expect(screen.getByText(t.forbiddenTitle)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: t.openAdmin })).toBeInTheDocument()
    expectNoSignIn()
    forbidden.unmount()

    render(<ErrorScreen error={new UnauthenticatedError('expired', 'unauthenticated')} />)
    expect(screen.getByRole('button', { name: t.signInAgain })).toBeInTheDocument()
  })

  it('does not show a step-up request as missing permission', async () => {
    openPath('/realms/acme/admin/users')
    respondWith(403, { type: 'urn:idmagic:error:step_up_required' })
    render(<ErrorScreen error={await loaderError()} />)
    expect(screen.queryByText(t.forbiddenTitle)).toBeNull()
  })

  it('shows a network failure with reload', async () => {
    //spec:covers REQ-FRONTEND-008: 応答を得られない読み込みは接続できないことと再読み込みを示し、再ログインを示さない。
    openPath('/realms/acme/admin/users')
    stubGlobal('fetch', mock().mockRejectedValue(new TypeError('Failed to fetch')))
    render(<ErrorScreen error={await loaderError()} />)
    expect(screen.getByText(t.serverUnreachableTitle)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.reloadPage })).toBeInTheDocument()
    expectNoSignIn()
  })

  it('keeps auth flow client errors as authentication failures', async () => {
    //spec:covers REQ-FRONTEND-008: 認証フローの画面の 4xx は認証を続行できないことを示す。
    openPath('/realms/acme/login')
    respondWith(404, { title: 'Not Found', detail: 'login request was not found' })
    render(<ErrorScreen error={await loaderError()} />)
    expect(screen.getByText(t.cannotContinueAuthentication)).toBeInTheDocument()
    expect(screen.queryByText(t.notFoundTitle)).toBeNull()
  })
})
