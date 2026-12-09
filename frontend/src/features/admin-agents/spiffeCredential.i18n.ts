import { defineDictionary } from '../../lib/i18n'

// spiffeCredentialDictionary は SPIFFE ID で認証する資格情報の文言 (REQ-IDMANAGEMENT-104、105)。
export const spiffeCredentialDictionary = defineDictionary(
  {
    kindLabel: 'SPIFFE ID を使う',
    description:
      'SPIRE などが発行する JWT-SVID で認証します。鍵もシークレットも登録しません。トークン要求には、作成した client_id と、aud をテナントの発行者識別子だけにした JWT-SVID を送ります。',
    spiffeIdLabel: 'SPIFFE ID',
    spiffeIdPlaceholder: 'spiffe://example.org/ns/prod/sa/agent',
    spiffeIdHelp:
      'このエージェントとして認証させるワークロードの SPIFFE ID です。* は「/」で区切った一つの部分の中の任意の文字列に一致します。',
    spiffeIdInvalid: 'spiffe:// で始まり、トラストドメインを含む SPIFFE ID を入力してください。',
    trustDomainMatched:
      'トラストドメイン「{trustDomain}」は、ワークロード ID 連携先「{name}」で検証します。',
    trustDomainUnregistered:
      'トラストドメイン「{trustDomain}」の有効な ワークロード ID 連携先がありません。先に登録してください。',
    registerProvider: 'ワークロード ID 連携先を登録',
    providersLoading: 'ワークロード ID 連携先を読み込んでいます…',
    providersLoadFailed: 'ワークロード ID 連携先を読み込めませんでした。',
    providersRetry: '再読み込み',
    create: '作成して紐付ける',
    stageClient: '認証用クライアントは作成済みです（{clientId}）。',
    stageBound: '認証用クライアントは紐付け済みです。',
    stageBinding: 'SPIFFE ID を関連付けました。',
    stageRetry: '再試行すると、未完了の段階だけを続けます。作り直しはしません。',
    created: 'SPIFFE ID で認証できるようにしました。',
    summaryAuth: 'SPIFFE ID で認証できるようにします',
  },
  {
    kindLabel: 'Use a SPIFFE ID',
    description:
      'Authenticates with a JWT-SVID issued by SPIRE or a similar system. No key or secret is registered. Token requests send the created client_id and a JWT-SVID whose aud is only the tenant issuer identifier.',
    spiffeIdLabel: 'SPIFFE ID',
    spiffeIdPlaceholder: 'spiffe://example.org/ns/prod/sa/agent',
    spiffeIdHelp:
      'The SPIFFE ID of the workload that signs in as this agent. * matches any text within one "/"-separated part.',
    spiffeIdInvalid: 'Enter a SPIFFE ID that starts with spiffe:// and includes a trust domain.',
    trustDomainMatched:
      'Trust domain "{trustDomain}" is verified by workload identity provider "{name}".',
    trustDomainUnregistered:
      'No enabled workload identity provider exists for trust domain "{trustDomain}". Register one first.',
    registerProvider: 'Register workload identity provider',
    providersLoading: 'Loading workload identity providers…',
    providersLoadFailed: 'Could not load workload identity providers.',
    providersRetry: 'Reload',
    create: 'Create and bind',
    stageClient: 'The authentication client is created ({clientId}).',
    stageBound: 'The authentication client is bound.',
    stageBinding: 'The SPIFFE ID is bound.',
    stageRetry: 'Retrying continues only the unfinished steps. Nothing is created again.',
    created: 'The agent can now authenticate with a SPIFFE ID.',
    summaryAuth: 'and let it authenticate with a SPIFFE ID',
  },
)
