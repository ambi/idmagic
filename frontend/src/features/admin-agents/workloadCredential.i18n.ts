import { defineDictionary } from '../../lib/i18n'

// workloadCredentialDictionary はワークロードの証明で認証する資格情報の文言 (REQ-IDMANAGEMENT-104、105)。
export const workloadCredentialDictionary = defineDictionary(
  {
    kindLabel: 'ワークロードの証明（SPIFFE の JWT-SVID）',
    heading: 'ワークロードの証明で認証する',
    description:
      'SPIRE などが発行する JWT-SVID だけで認証します。鍵もシークレットも登録しません。信頼する発行者（SPIFFE のトラストドメイン）と、このエージェントに当たる SPIFFE ID のパターンを指定します。',
    requirements:
      'トークン要求には、作成した client_id と、aud をテナントの発行者識別子だけにした JWT-SVID を送ります。JWT-SVID は持ち主の証明を伴わないため、信頼設定の最大 TTL を短く保ち、DPoP の併用を推奨します。',
    sourceLabel: '信頼する発行者',
    sourceExisting: '登録済みの発行者から選ぶ',
    sourceNew: '新しく登録する',
    sourceNoneEnabled: '有効な SPIFFE の発行者はまだありません。新しく登録します。',
    bundleLabel: '登録済みの発行者',
    bundleSelect: '選択してください',
    bundlesLoading: '登録済みの発行者を読み込んでいます…',
    bundlesLoadFailed:
      '登録済みの発行者を読み込めませんでした。新しく登録するか、再読み込みしてください。',
    bundlesRetry: '再読み込み',
    newBundleHelp:
      '登録した発行者は、ほかのエージェントからも選べます。後から「ワークロードの発行者」で編集できます。',
    patternLabel: 'このエージェントに当たる SPIFFE ID のパターン',
    patternHelp:
      '* は区切りの「/」を除く任意の文字列に一致します。同じ発行者のほかのパターンと重なると、一致した主体は拒否されます。',
    create: '作成して紐付ける',
    stageTrustBundle: '発行者は登録済みです。',
    stageClient: '認証用クライアントは作成済みです（{clientId}）。',
    stageBound: '認証用クライアントは紐付け済みです。',
    stageBinding: 'SPIFFE ID のパターンを関連付けました。',
    stageRetry: '再試行すると、未完了の段階だけを続けます。作り直しはしません。',
    created: 'ワークロードの証明で認証できるようにしました。',
    summaryAuth: 'ワークロードの証明（SPIFFE の JWT-SVID）で認証できるようにします',
  },
  {
    kindLabel: 'Workload attestation (SPIFFE JWT-SVID)',
    heading: 'Authenticate with a workload attestation',
    description:
      'Authenticates with only a JWT-SVID issued by SPIRE or a similar system. No key or secret is registered. Specify the trusted issuer (a SPIFFE trust domain) and the SPIFFE ID pattern that identifies this agent.',
    requirements:
      'Send the created client_id and a JWT-SVID whose aud is only the tenant issuer identifier. A JWT-SVID carries no proof of possession, so keep the maximum TTL of the trust configuration short and use DPoP as well.',
    sourceLabel: 'Trusted issuer',
    sourceExisting: 'Choose a registered issuer',
    sourceNew: 'Register a new issuer',
    sourceNoneEnabled: 'No enabled SPIFFE issuer is registered yet. Register a new one.',
    bundleLabel: 'Registered issuer',
    bundleSelect: 'Select an issuer',
    bundlesLoading: 'Loading registered issuers…',
    bundlesLoadFailed: 'Could not load registered issuers. Register a new one or reload.',
    bundlesRetry: 'Reload',
    newBundleHelp:
      'Other agents can also choose the issuer you register. You can edit it later in Workload issuers.',
    patternLabel: 'SPIFFE ID pattern for this agent',
    patternHelp:
      '* matches any text except the "/" separator. If it overlaps another pattern of the same issuer, matching subjects are rejected.',
    create: 'Create and bind',
    stageTrustBundle: 'The issuer is registered.',
    stageClient: 'The authentication client is created ({clientId}).',
    stageBound: 'The authentication client is bound.',
    stageBinding: 'The SPIFFE ID pattern is bound.',
    stageRetry: 'Retrying continues only the unfinished steps. Nothing is created again.',
    created: 'The agent can now authenticate with a workload attestation.',
    summaryAuth: 'and let it authenticate with a workload attestation (SPIFFE JWT-SVID)',
  },
)
