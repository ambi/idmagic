import { type Dispatch, type SetStateAction, useRef, useState } from 'react'
import { AuthenticationAPIError, discoverUpstreamOAuth } from '../../api'
import type { UpstreamOAuthDiscovery } from '../../types'
import { applyDiscovery, type RelayForm } from './relayForm'

export type UpstreamDiscoveryState =
  | { status: 'checking' }
  | { status: 'done'; result: UpstreamOAuthDiscovery }
  | { status: 'error'; limited: boolean }

export type UpstreamDiscovery = {
  state?: UpstreamDiscoveryState
  // check は url を検出する。直前と同じ url は、again を渡したときだけやり直す。
  check: (url: string, again?: boolean) => void
  // reset は、url が変わったときに前の結果を捨てる。
  reset: () => void
}

// useUpstreamDiscovery は中継先の認証を検出し、結果を入力へ反映する (REQ-UPSTREAMOAUTH-019)。後から始めた検出か
// 破棄が、先に始めた検出の結果を無効にする。
export function useUpstreamDiscovery(
  csrfToken: string,
  setForm: Dispatch<SetStateAction<RelayForm>>,
): UpstreamDiscovery {
  const [state, setState] = useState<UpstreamDiscoveryState>()
  const current = useRef({ url: '', run: 0 })

  async function run(url: string) {
    const id = current.current.run + 1
    current.current = { url, run: id }
    setState({ status: 'checking' })
    try {
      const result = await discoverUpstreamOAuth(csrfToken, url)
      if (current.current.run !== id) return
      setForm((form) => applyDiscovery(form, result))
      setState({ status: 'done', result })
    } catch (cause) {
      if (current.current.run !== id) return
      const limited = cause instanceof AuthenticationAPIError && cause.code === 'rate_limited'
      setState({ status: 'error', limited })
    }
  }

  return {
    state,
    check: (url, again = false) => {
      if (again || current.current.url !== url) void run(url)
    },
    reset: () => {
      if (current.current.url === '') return
      current.current = { url: '', run: current.current.run + 1 }
      setState(undefined)
    },
  }
}
