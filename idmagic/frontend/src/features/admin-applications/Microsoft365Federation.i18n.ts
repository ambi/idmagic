import { defineDictionary } from '../../lib/i18n'

// Microsoft Entra ID のアプリの詳細と編集が示す、Entra の連携の文言である。
export const microsoft365FederationDictionary = defineDictionary(
  {
    microsoft365Heading: 'Microsoft Entra ID の連携',
    microsoft365Description:
      'この Entra のテナントで、Entra へのサインイン（Microsoft 365 などを含む）に IdMagic を使うドメインです。割り当てとサインインポリシーは、すべてのドメインに適用されます。',
    signingKeyLabel: '署名鍵',
    signingKeyHint: 'すべてのドメインに共通です。',
    protocolReasonNotice:
      'Entra とは WS-Federation と WS-Trust で連携します。Entra の SAML 2.0 の連携は、使えるクライアントがブラウザーなどに限られ、SHA-1 の署名を求めるため提供しません。',
    addDomainFederation: 'ドメインを追加',
    rolloverSigningKey: '署名鍵を更新',
    noFederationsNotice:
      '連携したドメインはまだありません。「ドメインを追加」から、Microsoft Entra 管理センターで確認済みのドメインを追加してください。',
    activeSignInPolicyHint: '追加認証が必要な場合、WS-Trust ではサインインできません。',
    entraTenantIdLabel: 'Entra のテナント ID',
    viewDomainDetail: '{domain} の詳細',
  },
  {
    microsoft365Heading: 'Microsoft Entra ID integration',
    microsoft365Description:
      'Domains of this Entra tenant whose Entra sign-in, including Microsoft 365, uses IdMagic. The assignments and sign-in policy apply to all of them.',
    signingKeyLabel: 'Signing key',
    signingKeyHint: 'Shared by all domains.',
    protocolReasonNotice:
      'IdMagic federates with Entra over WS-Federation and WS-Trust. SAML 2.0 federation is not offered because Entra limits it mostly to browser clients and requires SHA-1 signatures.',
    addDomainFederation: 'Add domain',
    rolloverSigningKey: 'Update the signing key',
    noFederationsNotice:
      'No domains are federated yet. Use "Add domain" to add a domain verified in the Microsoft Entra admin center.',
    activeSignInPolicyHint:
      'WS-Trust sign-in is denied when the policy requires another authentication factor.',
    entraTenantIdLabel: 'Entra tenant ID',
    viewDomainDetail: 'Details of {domain}',
  },
)
