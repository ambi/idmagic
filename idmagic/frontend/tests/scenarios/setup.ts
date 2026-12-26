// 実行全体で API を一度だけ起動する。全部のシナリオが一つのサーバーを共有するので、
// 各シナリオは自分が操作する対象を自分で作り、共有の設定を変えたら元へ戻す。
import { afterAll, beforeAll } from 'bun:test'
import { healthURL, startAPIStack, stopAPIStack, waitForUp } from '../support/stack'
import { connectDomPagesTo } from './dom-page'

// 固定のポートを使わないので、E2E や開発サーバーと並べて実行できる。
function freePort(): number {
  const probe = Bun.serve({ port: 0, fetch: () => new Response() })
  const port = probe.port!
  probe.stop(true)
  return port
}

beforeAll(async () => {
  const port = freePort()
  await startAPIStack(port)
  await waitForUp(healthURL(port))
  connectDomPagesTo(`http://localhost:${port}`)
}, 180_000)

afterAll(stopAPIStack, 30_000)
