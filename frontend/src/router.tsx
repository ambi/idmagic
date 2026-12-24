import { createBrowserHistory, createRouter } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import {
  AuthenticationAPIError,
  NetworkError,
  StepUpRequiredError,
  tenantBasePath,
  tenantLocalPath,
  tenantURL,
} from './api/core'
import { type PortalAudience, restartPortalLogin } from './api/oidc'
import { routeTree } from './routeTree.gen'
import { markErrorPage } from './routes/-page'
import { commonDictionary } from './lib/i18n/common.i18n'
import { useDictionary } from './lib/i18n'

type Portal = PortalAudience | 'system'

const PORTALS: readonly Portal[] = ['admin', 'account', 'system']

// currentPortal は現在のパスが管理コンソール、アカウントポータル、システムコンソールの
// どれの配下かを返す。それ以外は認証フローの画面である。
// ゲートウェイ コンソールは管理コンソールと同じ権限で使うので、管理コンソールとして扱う (REQ-FRONTEND-011)。
function currentPortal(): Portal | null {
  const local = tenantLocalPath()
  const under = (root: string) => local === `/${root}` || local.startsWith(`/${root}/`)
  if (under('gateway')) return 'admin'
  return PORTALS.find(under) ?? null
}

// portalReauthTarget は現在のパスが first-party portal (admin/account) 配下なら、
// 再ログイン後に戻す audience と同一オリジンの return_to を返す。行き止まり画面から
// 元の画面へ復帰する再ログイン導線を出すために使う (open redirect を避けるため
// return_to は現在の相対パスに固定する)。
function portalReauthTarget(): { audience: PortalAudience; returnTo: string } | null {
  const portal = currentPortal()
  if (portal !== 'admin' && portal !== 'account') return null
  return { audience: portal, returnTo: `${window.location.pathname}${window.location.search}` }
}

const primaryAction =
  'inline-flex h-10 items-center justify-center rounded-lg bg-slate-950 px-4 text-sm font-semibold text-white hover:bg-slate-800'
const secondaryAction =
  'inline-flex h-10 items-center justify-center rounded-lg border border-slate-300 bg-white px-4 text-sm font-semibold text-slate-800 hover:bg-slate-50'

function ErrorLayout({
  title,
  message,
  children,
}: {
  title: string
  message: string
  children?: ReactNode
}) {
  return (
    <main className="flex min-h-screen items-center justify-center bg-slate-100 p-6">
      <div className="w-full max-w-md rounded-2xl border bg-white p-8 text-center shadow-lg">
        <h1 className="text-xl font-semibold text-slate-950">{title}</h1>
        <p className="mt-3 text-sm leading-6 text-slate-600">{message}</p>
        {children ? <div className="mt-6 grid gap-2">{children}</div> : null}
      </div>
    </main>
  )
}

function PortalLink({ portal, primary }: { portal: Portal; primary?: boolean }) {
  const t = useDictionary(commonDictionary)
  const label = { admin: t.openAdmin, account: t.openAccount, system: t.openSystem }[portal]
  return (
    <a href={tenantURL(`/${portal}`)} className={primary ? primaryAction : secondaryAction}>
      {label}
    </a>
  )
}

function ReloadButton() {
  const t = useDictionary(commonDictionary)
  return (
    <button type="button" onClick={() => window.location.reload()} className={primaryAction}>
      {t.reloadPage}
    </button>
  )
}

// ErrorScreen は画面を表示できない失敗を種類ごとに示し、その種類で回復できる導線だけを出す。
// 再ログインは未認証の失敗だけを直すので、サーバーや接続の失敗、権限の不足には出さない。
export function ErrorScreen({ error }: { error: unknown }) {
  const t = useDictionary(commonDictionary)
  markErrorPage()
  if (error instanceof NetworkError) {
    return (
      <ErrorLayout title={t.serverUnreachableTitle} message={t.serverUnreachableMessage}>
        <ReloadButton />
      </ErrorLayout>
    )
  }
  // 描画の失敗は認証の問題ではない。再ログインへ誘導しても同じ失敗を繰り返すだけである。
  if (!(error instanceof AuthenticationAPIError)) {
    console.error(error)
    return <ErrorLayout title={t.pageFailedTitle} message={t.pageFailedMessage} />
  }
  if (error.status !== undefined && error.status >= 500) {
    return (
      <ErrorLayout title={t.pageFailedTitle} message={t.serverFailedMessage}>
        <ReloadButton />
      </ErrorLayout>
    )
  }
  // 認証フローの画面の 4xx は、ログイン要求の不正や期限切れのように認証をやり直せば回復する。
  // ポータルの 403 と 404 だけを認証と別の失敗として示す。ステップアップの要求は権限の不足ではない。
  const portal = currentPortal()
  if (portal && !(error instanceof StepUpRequiredError)) {
    if (error.status === 403) {
      return (
        <ErrorLayout title={t.forbiddenTitle} message={t.forbiddenMessage}>
          <PortalLink portal={portal} primary />
        </ErrorLayout>
      )
    }
    if (error.status === 404) {
      return (
        <ErrorLayout title={t.notFoundTitle} message={t.notFoundMessage}>
          <PortalLink portal={portal} primary />
        </ErrorLayout>
      )
    }
  }
  return <AuthenticationFailure message={error.message} />
}

function AuthenticationFailure({ message: rawMessage }: { message: string }) {
  const t = useDictionary(commonDictionary)
  const expiredLogin = rawMessage.toLowerCase().includes('transaction')
  if (expiredLogin) {
    return (
      <ErrorLayout title={t.loginRequestExpired} message={t.expiredLoginMessage}>
        <PortalLink portal="account" primary />
        <PortalLink portal="admin" />
      </ErrorLayout>
    )
  }
  const reauth = portalReauthTarget()
  if (!reauth) {
    return (
      <ErrorLayout
        title={t.cannotContinueAuthentication}
        message={rawMessage || t.retryAuthenticationMessage}
      />
    )
  }
  return (
    <ErrorLayout title={t.cannotContinueAuthentication} message={t.sessionExpiredMessage}>
      <button
        type="button"
        onClick={() => {
          void restartPortalLogin(reauth.audience, reauth.returnTo)
        }}
        className={primaryAction}
      >
        {t.signInAgain}
      </button>
      <PortalLink portal={reauth.audience} />
    </ErrorLayout>
  )
}

export function createAppRouter() {
  return createRouter({
    routeTree,
    history: createBrowserHistory(),
    basepath: tenantBasePath() || '/',
    defaultPreload: 'intent',
    // pendingComponent を設定しないことで、loader 解決中は前ページを表示したままにする。
    defaultErrorComponent: ({ error }) => <ErrorScreen error={error} />,
  })
}
