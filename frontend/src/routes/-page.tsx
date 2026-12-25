import { useEffect, type ReactNode } from 'react'
import { adminNavPageLabels } from '../lib/adminNav'
import { gatewayNavPageLabels } from '../lib/gatewayNav'
import { type Locale, useLocale } from '../lib/i18n'

// markPage は描画したページ種別を <meta name="idmagic:page"> で DOM に表明する。
// SPA dispatcher の分岐を E2E から機械的に検証するための不変条件マーカー。
function markPage(kind: string) {
  let meta = document.head.querySelector<HTMLMetaElement>('meta[name="idmagic:page"]')
  if (!meta) {
    meta = document.createElement('meta')
    meta.name = 'idmagic:page'
    document.head.appendChild(meta)
  }
  meta.content = kind
}

// PAGE_TITLES は各ページ種別 (PageMarker kind) を、現在地が分かるタブタイトルへ
// 対応づける一次情報。ポータル別のブランド接尾辞を付け、利用者がタブだけで
// 管理コンソール / マイページ / システム管理 / ログインのどこにいるか分かるようにする。
// 未定義の kind は素の "IdMagic" にフォールバックする。
const BRAND = 'IdMagic'
const ADMIN = `${BRAND} 管理コンソール`
const ACCOUNT = `${BRAND} マイページ`
const GATEWAY = `${BRAND} ゲートウェイ コンソール`
const SYSTEM = `${BRAND} システム管理`

// メニューから開く管理画面の題名は、メニューの項目名から作る (REQ-FRONTEND-010)。
const navTitles = (labels: Record<string, string>, suffix: string) =>
  Object.fromEntries(Object.entries(labels).map(([kind, label]) => [kind, `${label} | ${suffix}`]))

const PAGE_TITLES_JA: Record<string, string> = {
  // 管理コンソール
  ...navTitles(adminNavPageLabels('ja'), ADMIN),
  'admin-user-detail': `ユーザー詳細 | ${ADMIN}`,
  'admin-user-create': `ユーザーを追加 | ${ADMIN}`,
  'admin-user-import': `CSV インポート | ${ADMIN}`,
  'admin-user-export': `CSV エクスポート | ${ADMIN}`,
  'admin-user-edit': `ユーザーを編集 | ${ADMIN}`,
  'admin-agent-detail': `エージェント詳細 | ${ADMIN}`,
  'admin-agent-create': `エージェントを登録 | ${ADMIN}`,
  'admin-agent-edit': `エージェントを編集 | ${ADMIN}`,
  'admin-agent-credentials': `クレデンシャルを管理 | ${ADMIN}`,
  'admin-agent-resources': `MCP サーバーの割り当て | ${ADMIN}`,
  'admin-mcp-resource-server-detail': `MCP サーバー | ${ADMIN}`,
  'admin-agent-inventory': `エージェントの棚卸し | ${ADMIN}`,
  'admin-application-detail': `アプリケーション詳細 | ${ADMIN}`,
  'admin-application-create': `アプリケーションを追加 | ${ADMIN}`,
  'admin-application-template-create': `テンプレートから作成 | ${ADMIN}`,
  'admin-application-edit': `アプリケーション編集 | ${ADMIN}`,
  'admin-application-provisioning': `プロビジョニング | ${ADMIN}`,
  'admin-group-detail': `グループ詳細 | ${ADMIN}`,
  'admin-group-create': `グループを追加 | ${ADMIN}`,
  'admin-group-edit': `グループを編集 | ${ADMIN}`,
  'admin-group-export': `CSV エクスポート | ${ADMIN}`,
  'admin-role-detail': `ロール詳細 | ${ADMIN}`,
  'account-api-tokens': `個人用 API トークン | ${ACCOUNT}`,
  'admin-api-token-create': `API アクセストークンを発行 | ${ADMIN}`,
  'account-api-token-create': `個人用 API トークンを発行 | ${ACCOUNT}`,
  'admin-group-attribute-create': `グループ属性を追加 | ${ADMIN}`,
  'admin-mcp-resource-server-create': `MCP サーバーを追加 | ${ADMIN}`,
  'admin-mcp-resource-server-edit': `MCP サーバーを編集 | ${ADMIN}`,
  'admin-cross-app-access-new-issue': `発行の許可を追加 | ${ADMIN}`,
  'admin-cross-app-access-new-redeem': `受け入れの許可を追加 | ${ADMIN}`,
  'admin-wag-providers': `WAG 発行元 | ${ADMIN}`,
  'admin-wag-provider-create': `WAG 発行元の登録 | ${ADMIN}`,
  'admin-wag-provider-detail': `WAG 発行元の詳細 | ${ADMIN}`,
  'admin-wag-provider-edit': `WAG 発行元の編集 | ${ADMIN}`,
  'admin-workload-identity': `ワークロード ID 発行元 | ${ADMIN}`,
  'admin-workload-trust-bundle-create': `ワークロード ID 発行元を追加 | ${ADMIN}`,
  'admin-workload-trust-bundle-detail': `ワークロード ID 発行元の詳細 | ${ADMIN}`,
  'admin-workload-trust-bundle-edit': `ワークロード ID 発行元を編集 | ${ADMIN}`,
  'admin-directory-connector-create': `Directory Connector を作成 | ${ADMIN}`,
  'admin-directory-connector-detail': `Directory Connector 詳細 | ${ADMIN}`,
  'admin-directory-delegated-authentication': `委譲認証 | ${ADMIN}`,
  'admin-xml-federation-key': `共有 XML 署名鍵の更新 | ${ADMIN}`,
  'admin-saml-idp-profiles': `SAML IdPプロファイル | ${ADMIN}`,
  'admin-saml-idp-profile-detail': `SAML IdPプロファイル詳細 | ${ADMIN}`,
  'admin-saml-idp-profile-create': `SAML IdPプロファイルを作成 | ${ADMIN}`,
  'admin-saml-idp-profile-edit': `SAML IdPプロファイルを編集 | ${ADMIN}`,
  'admin-entra-id-register': `Microsoft Entra ID を登録 | ${ADMIN}`,
  'admin-entra-federation-add': `ドメインを追加 | Microsoft Entra ID | ${ADMIN}`,
  'admin-entra-federation-domain': `ドメインの詳細 | Microsoft Entra ID | ${ADMIN}`,
  'admin-entra-federation-edit': `ドメインを編集 | Microsoft Entra ID | ${ADMIN}`,
  'admin-identity-provider-detail': `外部 ID プロバイダー詳細 | ${ADMIN}`,
  'admin-identity-provider-create': `外部 ID プロバイダーを追加 | ${ADMIN}`,
  'admin-identity-provider-edit': `外部 ID プロバイダーを編集 | ${ADMIN}`,
  'admin-tenant-attribute-create': `ユーザー属性を追加 | ${ADMIN}`,
  // ゲートウェイ コンソール
  ...navTitles(gatewayNavPageLabels('ja'), GATEWAY),
  'gateway-server-create': `MCP サーバーを追加 | ${GATEWAY}`,
  'gateway-server-detail': `MCP サーバー | ${GATEWAY}`,
  'gateway-aggregation-create': `集約を追加 | ${GATEWAY}`,
  'gateway-aggregation-detail': `集約 | ${GATEWAY}`,
  'gateway-self-hosted-create': `ゲートウェイを登録 | ${GATEWAY}`,
  'gateway-self-hosted-detail': `自分で運用するゲートウェイ | ${GATEWAY}`,
  // マイページ
  'account-home': `アカウント情報 | ${ACCOUNT}`,
  'account-profile': `プロフィール | ${ACCOUNT}`,
  'account-profile-edit': `プロフィール編集 | ${ACCOUNT}`,
  'account-emails': `メールアドレス | ${ACCOUNT}`,
  'account-security': `セキュリティ | ${ACCOUNT}`,
  'account-applications': `連携アプリ | ${ACCOUNT}`,
  'account-connections': `外部サービス | ${ACCOUNT}`,
  'account-apps': `連携アプリ | ${ACCOUNT}`,
  'account-activity': `アクティビティ | ${ACCOUNT}`,
  'account-data': `データ | ${ACCOUNT}`,
  'change-password': `パスワード変更 | ${ACCOUNT}`,
  'email-verify': `メールアドレスの確認 | ${ACCOUNT}`,
  // システム管理
  'system-tenants': `テナント | ${SYSTEM}`,
  'system-tenant-create': `テナントの作成 | ${SYSTEM}`,
  'system-tenant-detail': `テナントの詳細 | ${SYSTEM}`,
  'system-tenant-edit': `テナントの変更 | ${SYSTEM}`,
  'system-tenant-quota': `テナントの上限 | ${SYSTEM}`,
  'system-tenant-endpoint-style': `正規ロケーションの切替 | ${SYSTEM}`,
  'system-key-health': `署名鍵の健全性 | ${SYSTEM}`,
  'system-data-key-health': `暗号鍵の健全性 | ${SYSTEM}`,
  // ログイン / 認証フロー
  login: `ログイン | ${BRAND}`,
  totp: `二要素認証 | ${BRAND}`,
  consent: `アクセスの許可 | ${BRAND}`,
  device: `デバイス認証 | ${BRAND}`,
  'forgot-password': `パスワードの再設定 | ${BRAND}`,
  'reset-password': `パスワードの再設定 | ${BRAND}`,
  callback: `サインイン処理中 | ${BRAND}`,
  status: `ステータス | ${BRAND}`,
  home: BRAND,
  error: BRAND,
}

const PAGE_TITLES_EN: Record<string, string> = {
  ...Object.fromEntries(Object.keys(PAGE_TITLES_JA).map((kind) => [kind, `${kind} | ${BRAND}`])),
  ...navTitles(adminNavPageLabels('en'), `${BRAND} Admin Console`),
  ...navTitles(gatewayNavPageLabels('en'), `${BRAND} Gateway Console`),
  'gateway-server-create': `Add MCP server | ${BRAND} Gateway Console`,
  'gateway-server-detail': `MCP server | ${BRAND} Gateway Console`,
  'gateway-aggregation-create': `Add aggregation | ${BRAND} Gateway Console`,
  'gateway-aggregation-detail': `Aggregation | ${BRAND} Gateway Console`,
  'gateway-self-hosted-create': `Register gateway | ${BRAND} Gateway Console`,
  'gateway-self-hosted-detail': `Self-hosted gateway | ${BRAND} Gateway Console`,
  'admin-wag-providers': `WAG providers | ${BRAND} Admin Console`,
  'admin-wag-provider-create': `Register WAG provider | ${BRAND} Admin Console`,
  'admin-wag-provider-detail': `WAG provider details | ${BRAND} Admin Console`,
  'admin-wag-provider-edit': `Edit WAG provider | ${BRAND} Admin Console`,
  'admin-directory-delegated-authentication': `Delegated authentication | ${BRAND} Admin Console`,
  'admin-entra-id-register': `Register Microsoft Entra ID | ${BRAND} Admin Console`,
  'admin-application-template-create': `Create from template | ${BRAND} Admin Console`,
  'admin-entra-federation-add': `Add domain | Microsoft Entra ID | ${BRAND} Admin Console`,
  'admin-entra-federation-domain': `Domain details | Microsoft Entra ID | ${BRAND} Admin Console`,
  'admin-entra-federation-edit': `Edit domain | Microsoft Entra ID | ${BRAND} Admin Console`,
  'admin-saml-idp-profiles': `SAML IdP profiles | ${BRAND} Admin Console`,
  'admin-agent-credentials': `Manage credentials | ${BRAND} Admin Console`,
  'admin-agent-resources': `Resource connections | ${BRAND} Admin Console`,
  'admin-mcp-resource-server-detail': `MCP server | ${BRAND} Admin Console`,
  'admin-saml-idp-profile-detail': `SAML IdP profile details | ${BRAND} Admin Console`,
  'admin-saml-idp-profile-create': `Create SAML IdP profile | ${BRAND} Admin Console`,
  'admin-saml-idp-profile-edit': `Edit SAML IdP profile | ${BRAND} Admin Console`,
  home: BRAND,
  error: BRAND,
}

export function pageTitle(kind: string, locale: Locale): string {
  return (locale === 'ja' ? PAGE_TITLES_JA : PAGE_TITLES_EN)[kind] ?? BRAND
}

function markTitle(kind: string, locale: Locale) {
  document.title = pageTitle(kind, locale)
}

export function PageMarker({ kind, children }: { kind: string; children: ReactNode }) {
  const { locale } = useLocale()
  useEffect(() => {
    markPage(kind)
    markTitle(kind, locale)
  }, [kind, locale])
  return children
}

export function markErrorPage() {
  markPage('error')
  document.title = BRAND
}
