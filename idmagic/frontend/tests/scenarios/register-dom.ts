// 画面を描く DOM をグローバルへ登録する。画面のコードは window と document を読み込みの時点で
// 参照しうるので、ほかのモジュールより先に評価される preload に分けて置く。
import { GlobalRegistrator } from '@happy-dom/global-registrator'
import { uiOrigin } from '../support/stack'

// 通信はテストのプロセスが実際の API へ行う。Happy DOM の通信はブラウザーの同一オリジンの規則を
// 模擬し、`Bun.serve` も Happy DOM の Response を受け取れないので、Bun の実装を戻す。
const platform = {
  fetch: globalThis.fetch,
  Request: globalThis.Request,
  Response: globalThis.Response,
  Headers: globalThis.Headers,
}

GlobalRegistrator.register({ url: `${uiOrigin}/`, width: 1280, height: 1800 })
Object.assign(globalThis, platform)
