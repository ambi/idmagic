// 画面の枠と、URL から画面を選ぶ処理である。
import { type ReactNode, useEffect, useEffectEvent, useMemo, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import { createApi, type Session } from './api'
import { ErrorArea } from './components/alert'
import { Page } from './components/page'
import { Button, buttonVariants } from './components/ui/button'
import {
  type Console,
  ConsoleProvider,
  OperationProvider,
  type ServerState,
  startOfScreen,
  useOperation,
} from './console'
import { ConnectedAccounts } from './features/connected-accounts/screens'
import { OAuthClientCreate } from './features/oauth-clients/create'
import { OAuthClientEdit } from './features/oauth-clients/form'
import { OAuthClientDetail, OAuthClientList } from './features/oauth-clients/screens'
import { ServerForm } from './features/servers/form'
import { ServerDetail, ServerList } from './features/servers/screens'
import { VirtualServerForm } from './features/virtual-servers/form'
import { VirtualServerDetail, VirtualServerList } from './features/virtual-servers/screens'
import { errorMessage } from './lib/errors'
import { type Translate, useLocale } from './lib/i18n'
import { cn } from './lib/utils'
import { parseRoute, type Route, type Section, sections } from './routes'
import { Link } from './components/link'

const toastDuration = 6000

/** App は、base の下の管理画面である。最初にセッションを読み、画面を移るたびに設定を読み直す。 */
export function App({ base }: { base: string }) {
  const { t } = useLocale()
  const [session, setSession] = useState<Session>()
  const [failure, setFailure] = useState<unknown>()
  useEffect(() => {
    createApi(base).session().then(setSession, setFailure)
  }, [base])
  if (session)
    return (
      <OperationProvider>
        <SignedIn base={base} session={session} />
      </OperationProvider>
    )
  if (failure === undefined) return null
  return (
    <Frame>
      <Page title="MCP Gateway">
        <ErrorArea message={errorMessage(failure, t)} />
      </Page>
    </Frame>
  )
}

/** Shown は、読み込みを終えて示している画面である。visit は、画面を移るたびに入力を捨てるための識別子になる。 */
type Shown = { visit: number } & (
  | { route: Route; data: ServerState }
  | { route?: undefined; failure: unknown }
)

function SignedIn({ base, session }: { base: string; session: Session }) {
  const { t, japanese, switchLocale } = useLocale()
  const { run } = useOperation()
  const api = useMemo(() => createApi(base, session.csrf), [base, session.csrf])
  const [active, setActive] = useState<Section>()
  const [shown, setShown] = useState<Shown>()
  const [toast, setToast] = useState<{ message: string }>()
  const [signedOut, setSignedOut] = useState(false)
  const latest = useRef(0)

  const load = async (section: Section): Promise<ServerState> => {
    const [saved, connectors, connections] = await Promise.all([
      api.settings(),
      api.connectors(),
      section === 'connected-accounts' ? api.connections() : [],
    ])
    return { ...saved, connectors, connections }
  }
  /** show は、今の URL の画面を読み込んで示す。先に始めた読み込みが後から終わっても、画面を戻さない。 */
  const show = async (keepScreen = false) => {
    const route = parseRoute(location.pathname.slice(base.length + 1))
    latest.current += 1
    const current = latest.current
    setActive(route.section)
    const next = await load(route.section).then(
      (data) => ({ route, data }),
      (failure: unknown) => ({ failure }),
    )
    if (current !== latest.current) return
    // 呼び出し元が、描き終えた画面へフォーカスを移せるようにする。
    flushSync(() =>
      setShown((before) => ({ ...next, visit: keepScreen && before ? before.visit : current })),
    )
  }
  const navigate = async (path: string) => {
    // 前の画面の通知を、次の画面の操作に重ねない。
    setToast(undefined)
    history.pushState(null, '', path ? `${base}/${path}` : base)
    await show()
    startOfScreen()
  }

  const showCurrent = useEffectEvent(() => void show())
  useEffect(() => {
    const onPopState = () => showCurrent()
    onPopState()
    addEventListener('popstate', onPopState)
    return () => removeEventListener('popstate', onPopState)
  }, [])
  useEffect(() => {
    if (!toast) return
    const timer = setTimeout(() => setToast(undefined), toastDuration)
    return () => clearTimeout(timer)
  }, [toast])

  if (signedOut) return <SignedOut base={base} t={t} />
  const data = shown?.route ? shown.data : emptyState
  const console: Console = {
    ...data,
    base,
    api,
    session,
    t,
    navigate,
    reload: () => show(true),
    notify: (message) => setToast({ message }),
  }
  const signOut = () =>
    run(
      async () => {
        await api.logout()
        setSignedOut(true)
      },
      (message) => message && setToast({ message }),
    )
  return (
    <ConsoleProvider value={console}>
      <Frame
        header={
          <>
            <Link to="" className="text-base font-semibold text-inherit no-underline">
              MCP Gateway
            </Link>
            <span className="border-l border-border pl-4 text-muted-foreground">
              {t(`Tenant: ${session.tenant}`, `テナント：${session.tenant}`)}
            </span>
            <div className="ml-auto flex items-center gap-2">
              <Button onClick={switchLocale}>{japanese ? 'English' : '日本語'}</Button>
              <Button onClick={signOut}>{t('Sign out', 'ログアウト')}</Button>
            </div>
          </>
        }
        navigation={
          <nav
            aria-label={t('Administration', '管理メニュー')}
            className="flex gap-1.5 overflow-x-auto border-b border-border px-4 py-2 min-[900px]:flex-col min-[900px]:border-r min-[900px]:border-b-0 min-[900px]:py-4"
          >
            {sections.map((section) => (
              <Link
                key={section}
                to={section}
                aria-current={section === active ? 'page' : undefined}
                className={cn(
                  'rounded-md px-3 py-2 font-medium whitespace-nowrap no-underline',
                  section === active
                    ? 'bg-accent font-semibold text-accent-foreground shadow-[inset_0_-3px] min-[900px]:shadow-[inset_3px_0]'
                    : 'text-muted-foreground hover:bg-muted',
                )}
              >
                {sectionLabel(section, t)}
              </Link>
            ))}
          </nav>
        }
      >
        {shown?.route && <Screen key={shown.visit} route={shown.route} />}
        {shown && !shown.route && (
          <Page title={t('The screen could not be shown', '画面を表示できませんでした')}>
            <ErrorArea message={errorMessage(shown.failure, t)} />
            <div>
              <Button onClick={() => void show()}>{t('Try again', '再試行')}</Button>
            </div>
          </Page>
        )}
      </Frame>
      <p
        role="status"
        aria-live="polite"
        className="fixed right-6 bottom-6 z-50 max-w-[26rem] rounded-md bg-primary px-4 py-3 wrap-anywhere text-primary-foreground shadow-lg empty:hidden"
      >
        {toast?.message}
      </p>
    </ConsoleProvider>
  )
}

const emptyState: ServerState = {
  version: 0,
  settings: { upstreams: [], aggregations: [] },
  connectors: [],
  connections: [],
}

function sectionLabel(section: Section, t: Translate): string {
  switch (section) {
    case 'servers':
      return t('MCP servers', 'MCP サーバー')
    case 'virtual-servers':
      return t('Virtual MCP servers', '仮想 MCP サーバー')
    case 'oauth-clients':
      return t('OAuth clients', 'OAuth クライアント')
    case 'connected-accounts':
      return t('Connected accounts', '接続済みアカウント')
  }
}

function Screen({ route }: { route: Route }) {
  const id = 'id' in route ? route.id : ''
  switch (route.section) {
    case 'servers':
      return {
        list: <ServerList />,
        create: <ServerForm />,
        detail: <ServerDetail path={id} />,
        edit: <ServerForm path={id} />,
      }[route.screen]
    case 'virtual-servers':
      return {
        list: <VirtualServerList />,
        create: <VirtualServerForm />,
        detail: <VirtualServerDetail path={id} />,
        edit: <VirtualServerForm path={id} />,
      }[route.screen]
    case 'oauth-clients':
      return {
        list: <OAuthClientList />,
        create: <OAuthClientCreate />,
        detail: <OAuthClientDetail id={id} />,
        edit: <OAuthClientEdit id={id} />,
      }[route.screen]
    case 'connected-accounts':
      return <ConnectedAccounts />
  }
}

const productName = <span className="text-base font-semibold">MCP Gateway</span>

function Frame({
  header = productName,
  navigation = <div />,
  children,
}: {
  header?: ReactNode
  navigation?: ReactNode
  children: ReactNode
}) {
  return (
    <>
      <header className="sticky top-0 z-10 flex min-h-16 flex-wrap items-center gap-4 border-b border-border bg-background px-4 py-2 min-[900px]:px-7">
        {header}
      </header>
      <div className="min-h-[calc(100vh-4rem)] min-[900px]:grid min-[900px]:grid-cols-[264px_minmax(0,1fr)]">
        {navigation}
        <main tabIndex={-1} className="min-w-0 p-5 outline-none min-[900px]:p-8">
          {children}
        </main>
      </div>
    </>
  )
}

function SignedOut({ base, t }: { base: string; t: Translate }) {
  return (
    <Frame>
      <Page title={t('You have signed out', 'ログアウトしました')}>
        <div>
          <a href={`${base}/login`} className={buttonVariants({ variant: 'default' })}>
            {t('Sign in', 'ログイン')}
          </a>
        </div>
      </Page>
    </Frame>
  )
}
