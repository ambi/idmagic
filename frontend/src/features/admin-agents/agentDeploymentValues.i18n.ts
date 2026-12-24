import { defineDictionary } from '../../lib/i18n'

export const agentDeploymentValuesDictionary = defineDictionary(
  {
    heading: 'このエージェントを動かす環境に設定する値',
    help: 'エージェントは、これらの値を使って IdMagic にトークンを要求します。スコープは省略できます。IdMagic が接続先の割り当てから決めます。',
    clientId: 'クライアント ID（client_id）',
    tokenEndpoint: 'トークンエンドポイント',
    authMethod: '認証方式（token_endpoint_auth_method）',
    resources: '接続先のリソース（resource）',
    copy: '{label} をコピー',
  },
  {
    heading: 'Values to set where this agent runs',
    help: 'The agent uses these values to request tokens from IdMagic. The scope can be omitted; IdMagic decides it from the connection assignments.',
    clientId: 'Client ID (client_id)',
    tokenEndpoint: 'Token endpoint',
    authMethod: 'Authentication method (token_endpoint_auth_method)',
    resources: 'Connection resources (resource)',
    copy: 'Copy {label}',
  },
)
