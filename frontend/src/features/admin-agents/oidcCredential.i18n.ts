import { defineDictionary } from '../../lib/i18n'

// oidcCredentialDictionary は OIDC のワークロード ID で認証する資格情報の文言（REQ-IDMANAGEMENT-104、105）。
export const oidcCredentialDictionary = defineDictionary(
  {
    kindLabel: 'OIDC のワークロード ID を使う',
    description:
      'Kubernetes の ServiceAccount トークンや GitHub Actions の ID トークンなど、OIDC の発行者がワークロードに発行した JWT で認証します。鍵もシークレットも登録しません。トークン要求には、追加した client_id と、aud をテナントの発行者識別子だけにした JWT を、client_assertion_type を jwt-bearer にして送ります。',
    providerLabel: 'ワークロード ID 連携先',
    providerPlaceholder: '連携先を選択',
    providerIssuer: '発行者 {issuer} のトークンを検証します。',
    providerRequired: 'ワークロード ID 連携先を選んでください。',
    subjectLabel: '主体（sub）',
    subjectPlaceholder: 'system:serviceaccount:prod:doc-agent',
    subjectHelp:
      'このエージェントとして認証させるワークロードのトークンの sub です。* は「/」で区切った一つの部分の中の任意の文字列に一致します。',
    providersUnregistered:
      '有効な OIDC のワークロード ID 連携先がありません。先に登録してください。',
    registerProvider: 'ワークロード ID 連携先を登録',
    providersLoading: 'ワークロード ID 連携先を読み込んでいます…',
    providersLoadFailed: 'ワークロード ID 連携先を読み込めませんでした。',
    providersRetry: '再読み込み',
    create: '追加して紐付ける',
    stageClient: '認証用クライアントは追加済みです（{clientId}）。',
    stageBound: '認証用クライアントは紐付け済みです。',
    stageRetry: '再試行すると、未完了の段階だけを続けます。作り直しはしません。',
    created: 'OIDC のワークロード ID で認証できるようにしました。',
    summaryAuth: 'OIDC のワークロード ID で認証できるようにします',
  },
  {
    kindLabel: 'Use an OIDC workload identity',
    description:
      'Authenticates with a JWT that an OIDC issuer gives the workload, such as a Kubernetes service account token or a GitHub Actions ID token. No key or secret is registered. Token requests send the added client_id and the JWT, whose aud is only the tenant issuer identifier, with client_assertion_type set to jwt-bearer.',
    providerLabel: 'Workload identity provider',
    providerPlaceholder: 'Select a provider',
    providerIssuer: 'Verifies tokens issued by {issuer}.',
    providerRequired: 'Select a workload identity provider.',
    subjectLabel: 'Subject (sub)',
    subjectPlaceholder: 'system:serviceaccount:prod:doc-agent',
    subjectHelp:
      'The sub of the workload token that signs in as this agent. * matches any text within one "/"-separated part.',
    providersUnregistered: 'No enabled OIDC workload identity provider exists. Register one first.',
    registerProvider: 'Register workload identity provider',
    providersLoading: 'Loading workload identity providers…',
    providersLoadFailed: "Couldn't load workload identity providers.",
    providersRetry: 'Reload',
    create: 'Add and bind',
    stageClient: 'The authentication client is added ({clientId}).',
    stageBound: 'The authentication client is bound.',
    stageRetry: 'Retrying continues only the unfinished steps. Nothing is added again.',
    created: 'The agent can now authenticate with an OIDC workload identity.',
    summaryAuth: 'and let it authenticate with an OIDC workload identity',
  },
)
