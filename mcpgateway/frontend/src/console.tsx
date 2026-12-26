// 画面が共有するサーバーの状態と操作である。
import { createContext, type ReactNode, useContext, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import type { Api, Connection, Connector, Session, Settings } from './api'
import { errorMessage } from './lib/errors'
import { type Translate, useLocale } from './lib/i18n'

/** ServerState は、画面を移るたびに読み直すサーバーの状態である。 */
export type ServerState = {
  version: number
  settings: Settings
  connectors: Connector[]
  /** 接続済みアカウントの画面だけが読む。 */
  connections: Connection[]
}

export type Console = ServerState & {
  /** base は管理画面の URL の経路である。 */
  base: string
  api: Api
  session: Session
  t: Translate
  /** navigate は base より後ろの経路の画面を読み込んで示す。読み込みの失敗も画面に示し、投げない。 */
  navigate: (path: string) => Promise<void>
  /** reload は、同じ画面のままサーバーの状態を読み直す。 */
  reload: () => Promise<void>
  notify: (message: string) => void
}

const ConsoleContext = createContext<Console | undefined>(undefined)

export const ConsoleProvider = ConsoleContext.Provider

export function useConsole(): Console {
  const value = useContext(ConsoleContext)
  if (!value) throw new Error('ConsoleProvider is missing')
  return value
}

/** startOfScreen は、替わった画面の先頭を示し、フォーカスを移す。 */
export function startOfScreen() {
  scrollTo(0, 0)
  document.querySelector('main')?.focus({ preventScroll: true })
}

/** Run は操作を一つずつ実行し、始めるときに fail へ undefined を、失敗したらその文言を渡す。 */
export type Run = (
  action: () => Promise<void>,
  fail: (message: string | undefined) => void,
) => Promise<void>

const OperationContext = createContext<{ busy: boolean; run: Run }>({
  busy: false,
  run: async () => {},
})

/** 操作の間は useOperation の busy ですべてのボタンを止め、二重の送信を防ぐ。 */
export function OperationProvider({ children }: { children: ReactNode }) {
  const { t } = useLocale()
  const [busy, setBusy] = useState(false)
  const running = useRef(false)
  const run: Run = async (action, fail) => {
    if (running.current) return
    running.current = true
    const focused = document.activeElement
    setBusy(true)
    fail(undefined)
    try {
      await action()
    } catch (error) {
      fail(errorMessage(error, t))
    } finally {
      running.current = false
      flushSync(() => setBusy(false))
      // 止めたボタンはフォーカスを失う。操作が別の場所へ移していなければ戻す。
      if (focused instanceof HTMLElement && document.activeElement === document.body)
        focused.focus({ preventScroll: true })
    }
  }
  return <OperationContext value={{ busy, run }}>{children}</OperationContext>
}

export const useOperation = () => useContext(OperationContext)
