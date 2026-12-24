import type { UpstreamOAuthConnector, UpstreamOAuthExecutionRule } from '../../types'

export type ServiceTemplate = {
  key: 'google' | 'microsoft' | 'slack' | 'github' | 'box'
  name: string
  authorization_endpoint: string
  token_endpoint: string
  revocation_endpoint: string
  token_endpoint_auth_method: UpstreamOAuthConnector['token_endpoint_auth_method']
  allowed_scopes: string
  rules: UpstreamOAuthExecutionRule[]
}

/**
 * 外部サービスの登録の初期値 (REQ-UPSTREAMOAUTH-019)。エンドポイントは各サービスの公式文書と
 * 公開しているメタデータから取り、スコープと規則は読み取りの一つの用途だけを許す最小の値にする。
 */
export const serviceTemplates: ServiceTemplate[] = [
  {
    key: 'google',
    name: 'Google Workspace',
    // access_type=offline がなければ更新トークンを返さず、prompt=consent がなければ再連携で返さない。
    authorization_endpoint:
      'https://accounts.google.com/o/oauth2/v2/auth?access_type=offline&prompt=consent',
    token_endpoint: 'https://oauth2.googleapis.com/token',
    revocation_endpoint: 'https://oauth2.googleapis.com/revoke',
    token_endpoint_auth_method: 'client_secret_post',
    allowed_scopes: 'https://www.googleapis.com/auth/calendar.readonly',
    rules: [
      {
        id: 'calendar-read',
        method: 'GET',
        origin: 'https://www.googleapis.com',
        path_prefix: '/calendar/v3',
        required_scopes: ['https://www.googleapis.com/auth/calendar.readonly'],
      },
    ],
  },
  {
    key: 'microsoft',
    name: 'Microsoft 365',
    authorization_endpoint: 'https://login.microsoftonline.com/organizations/oauth2/v2.0/authorize',
    token_endpoint: 'https://login.microsoftonline.com/organizations/oauth2/v2.0/token',
    revocation_endpoint: '',
    token_endpoint_auth_method: 'client_secret_post',
    // offline_access は更新トークンを得るために要り、応答の scope には現れない。
    allowed_scopes: 'offline_access User.Read',
    rules: [
      {
        id: 'profile-read',
        method: 'GET',
        origin: 'https://graph.microsoft.com',
        path_prefix: '/v1.0/me',
        required_scopes: ['User.Read'],
      },
    ],
  },
  {
    key: 'slack',
    name: 'Slack',
    // 利用者のトークンを最上位の access_token で返す、利用者専用の流れを使う。
    authorization_endpoint: 'https://slack.com/oauth/v2_user/authorize',
    token_endpoint: 'https://slack.com/api/oauth.v2.user.access',
    revocation_endpoint: '',
    token_endpoint_auth_method: 'client_secret_post',
    allowed_scopes: 'search:read.public',
    rules: [
      {
        id: 'mcp',
        method: 'POST',
        origin: 'https://mcp.slack.com',
        path_prefix: '/mcp',
        required_scopes: ['search:read.public'],
      },
    ],
  },
  {
    key: 'github',
    name: 'GitHub',
    authorization_endpoint: 'https://github.com/login/oauth/authorize',
    token_endpoint: 'https://github.com/login/oauth/access_token',
    revocation_endpoint: '',
    token_endpoint_auth_method: 'client_secret_post',
    allowed_scopes: 'read:user',
    rules: [
      {
        id: 'profile-read',
        method: 'GET',
        origin: 'https://api.github.com',
        path_prefix: '/user',
        required_scopes: ['read:user'],
      },
    ],
  },
  {
    key: 'box',
    name: 'Box',
    authorization_endpoint: 'https://account.box.com/api/oauth2/authorize',
    token_endpoint: 'https://api.box.com/oauth2/token',
    revocation_endpoint: 'https://api.box.com/oauth2/revoke',
    token_endpoint_auth_method: 'client_secret_post',
    allowed_scopes: 'root_readonly',
    rules: [
      {
        id: 'files-read',
        method: 'GET',
        origin: 'https://api.box.com',
        path_prefix: '/2.0',
        required_scopes: ['root_readonly'],
      },
    ],
  },
]
