import { tenantURL } from '../api'

// tenantIssuer はテナントの発行者識別子である。トークンエンドポイントと同じく、管理画面を開いた
// origin とテナントのパスから求める。
export function tenantIssuer(): string {
  return new URL(tenantURL('') || '/', window.location.origin).toString().replace(/\/$/, '')
}

export function tenantTokenEndpoint(): string {
  return `${tenantIssuer()}/token`
}
