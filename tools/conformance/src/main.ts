// mise run test-conformance が起動する、適合試験スイートのためのブラウザーの駆動。
// 引数のファイルが現れるまで、スイートが訪問を求める URL を訪問し続ける。

import { dirname } from 'node:path'
import { runBrowserDriver } from './browser-driver'

const [stopFile] = Bun.argv.slice(2)
if (stopFile === undefined) {
  console.error('usage: bun run tools/conformance/src/main.ts <stop-file>')
  process.exit(2)
}

const password = process.env.CONFORMANCE_USER_PASSWORD
if (password === undefined || password === '') {
  console.error('CONFORMANCE_USER_PASSWORD is required')
  process.exit(2)
}

const clientSecret = process.env.CONFORMANCE_CLIENT_SECRET
if (clientSecret === undefined || clientSecret === '') {
  console.error('CONFORMANCE_CLIENT_SECRET is required')
  process.exit(2)
}

await runBrowserDriver({
  // スタックの公開名とポートは infra/conformance/docker-compose.yaml が定める。
  suiteBaseUrl: 'https://localhost.emobix.co.uk:8443/',
  username: 'alice',
  password,
  clientSecret,
  resultsDir: dirname(stopFile),
  // コンテナの外の Chrome から、スタックの公開名をホストへ公開したポートへ向ける。
  hostResolverRules: 'MAP idmagic.test 127.0.0.1, MAP localhost.emobix.co.uk 127.0.0.1',
  shouldStop: () => Bun.file(stopFile).exists(),
  log: (line) => console.log(`[browser] ${line}`),
})
