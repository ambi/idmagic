import { useSyncExternalStore } from 'react'
import { tenantBasePath } from '../api/core'

// ConsoleTenant は、サーバーが管理コンソールの要求で解決したテナントである。
export type ConsoleTenant = { realm: string; displayName?: string }

// 画面の読み込みが得た結果を、画面ごとに受け渡さずに共通のヘッダーへ届ける。
let current: { base: string; tenant: ConsoleTenant } | undefined
const listeners = new Set<() => void>()

// setConsoleTenant は、base の入口への要求の結果を記録する。tenant がなければ表示を消す。
// 応答を待つ間に入口が替わっていたら、遅れて届いた前のテナントの結果を捨てる。
export function setConsoleTenant(base: string, tenant: ConsoleTenant | undefined) {
  if (base !== tenantBasePath()) return
  current = tenant && { base, tenant }
  for (const listener of listeners) listener()
}

// dropOtherConsoleTenant は、base の入口への読み込みを始める前に、別の入口の表示を消す。
// 同じ入口の画面の間を移るときは、読み込みのたびに表示が消えないように残す。
export function dropOtherConsoleTenant(base: string) {
  if (current && current.base !== base) setConsoleTenant(base, undefined)
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

// 記録した入口と今の入口が違う間は、前のテナントを見せない。
function snapshot() {
  return current?.base === tenantBasePath() ? current.tenant : undefined
}

export function useConsoleTenant(): ConsoleTenant | undefined {
  return useSyncExternalStore(subscribe, snapshot)
}
