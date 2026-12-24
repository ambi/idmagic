import { defineDictionary } from '../../lib/i18n'

// agentCreateFlowDictionary はエージェントの登録で認証と MCP リソースサーバーを同時に準備する文言（REQ-IDMANAGEMENT-105）。
export const agentCreateFlowDictionary = defineDictionary(
  {
    authHeading: '認証',
    authHelp: 'エージェントが IdMagic にトークンを要求するときの、本人確認の方法を選びます。',
    authKey: '公開鍵を使う',
    keyDescription:
      '秘密鍵で署名したクライアントアサーション（private_key_jwt）で認証します。IdMagic には公開鍵だけを渡し、秘密鍵はエージェントの側に置きます。',
    keySourceLabel: '公開鍵の渡し方',
    keySourcePaste: '貼り付ける',
    keySourceGenerate: 'ブラウザーで生成する',
    keySourceJwksUri: 'JWKS の URL から取得する',
    generatedPublicKeyLabel: '生成した公開鍵',
    authLater: '後で設定する',
    publicKeyLabel: '公開鍵（PEM、JWK、JWKS）',
    jwksUriLabel: 'JWKS の URL',
    jwksUriHelp:
      'エージェントが公開鍵を公開している https の URL です。鍵を更新しても、管理画面の操作は要りません。',
    connectionsHeading: '利用する接続先',
    connectionsHelp:
      'このエージェントが使う接続先を選びます。登録では割り当てを作りません。登録の後、完了の画面から各接続先の画面へ進んで段階を割り当てます。',
    connectionsEmpty: '有効な接続先はまだありません。',
    summary: '「{name}」を登録し、{auth}。{operations}',
    summaryAuthKey: '公開鍵で認証できるようにします',
    summaryAuthJwksUri: 'JWKS の URL の鍵で認証できるようにします',
    summaryAuthLater: '認証はまだ設定しません',
    summaryOperations: '{operations} を使う準備をします。割り当ては接続先の画面で行います。',
    summaryNoOperations: '接続先はまだ選びません。',
    stageAgent: 'エージェントは登録済みです。',
    stageClient: '認証の設定は追加済みです（クライアント ID：{clientId}）。',
    stageBound: '認証の設定はエージェントに反映済みです。',
    stageBinding: 'ワークロードの主体を関連付けました。',
    stageRetry: '再試行すると、未完了の段階だけを続けます。作り直しはしません。',
    resultHeading: '登録しました',
    resultNoClient:
      '認証はまだ設定していません。エージェントの詳細の「クレデンシャルを管理」から追加します。',
    resultOpenAgent: 'エージェントの詳細を開く',
    resultAssign: '接続先の画面で割り当てる',
  },
  {
    authHeading: 'Authentication',
    authHelp: 'Choose how the agent proves who it is when it requests tokens from IdMagic.',
    authKey: 'Use a public key',
    keyDescription:
      'Authenticates with a client assertion signed by a private key (private_key_jwt). Only the public key is given to IdMagic; the private key stays with the agent.',
    keySourceLabel: 'How to provide the public key',
    keySourcePaste: 'Paste',
    keySourceGenerate: 'Generate in the browser',
    keySourceJwksUri: 'Fetch from a JWKS URL',
    generatedPublicKeyLabel: 'Generated public key',
    authLater: 'Set up later',
    publicKeyLabel: 'Public key (PEM, JWK, or JWKS)',
    jwksUriLabel: 'JWKS URL',
    jwksUriHelp:
      'The https URL where the agent publishes its public keys. Rotating keys needs no change in the console.',
    connectionsHeading: 'Connections to use',
    connectionsHelp:
      'Choose the connections this agent uses. Registering creates no assignment; after registering, open each connection page from the result to assign a stage.',
    connectionsEmpty: 'No active connection yet.',
    summary: 'Register "{name}", {auth}. {operations}',
    summaryAuthKey: 'and let it authenticate with a public key',
    summaryAuthJwksUri: 'and let it authenticate with keys from a JWKS URL',
    summaryAuthLater: 'without authentication for now',
    summaryOperations: 'Prepare to use {operations}. Assign them on the connection pages.',
    summaryNoOperations: 'No connection is chosen yet.',
    stageAgent: 'The agent is registered.',
    stageClient: 'Authentication was added (client ID: {clientId}).',
    stageBound: 'Authentication is set on the agent.',
    stageBinding: 'The workload subject is set.',
    stageRetry: 'Retrying continues only the unfinished steps. Nothing is added again.',
    resultHeading: 'Registered',
    resultNoClient:
      'Authentication is not set up yet. Add it from Manage credentials on the agent.',
    resultOpenAgent: 'Open agent details',
    resultAssign: 'Assign on the connection page',
  },
)
