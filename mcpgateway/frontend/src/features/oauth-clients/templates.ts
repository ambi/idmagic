import type { ConnectorDefinition } from '../../api'

export type ConnectorTemplate = Omit<ConnectorDefinition, 'client_secret'>

// 外部サービスの登録の初期値。スコープは、読み取りの一つの用途だけを許す最小の値にする (REQ-UPSTREAMOAUTH-019)。
const template = (
  name: string,
  authorization_endpoint: string,
  token_endpoint: string,
  revocation_endpoint: string,
  ...allowed_scopes: string[]
): ConnectorTemplate => ({
  name,
  status: 'active',
  authorization_endpoint,
  token_endpoint,
  revocation_endpoint,
  client_id: '',
  token_endpoint_auth_method: 'client_secret_post',
  allowed_scopes,
})

export const templates: ConnectorTemplate[] = [
  // access_type=offline がなければ更新トークンを返さず、prompt=consent がなければ再連携で返さない。
  template(
    'Google Workspace',
    'https://accounts.google.com/o/oauth2/v2/auth?access_type=offline&prompt=consent',
    'https://oauth2.googleapis.com/token',
    'https://oauth2.googleapis.com/revoke',
    'https://www.googleapis.com/auth/calendar.readonly',
  ),
  // offline_access は更新トークンを得るために要り、応答の scope には現れない。
  template(
    'Microsoft 365',
    'https://login.microsoftonline.com/organizations/oauth2/v2.0/authorize',
    'https://login.microsoftonline.com/organizations/oauth2/v2.0/token',
    '',
    'offline_access',
    'User.Read',
  ),
  // 利用者のトークンを最上位の access_token で返す、利用者専用の流れを使う。
  template(
    'Slack',
    'https://slack.com/oauth/v2_user/authorize',
    'https://slack.com/api/oauth.v2.user.access',
    '',
    'search:read.public',
  ),
  template(
    'GitHub',
    'https://github.com/login/oauth/authorize',
    'https://github.com/login/oauth/access_token',
    '',
    'read:user',
  ),
  template(
    'Box',
    'https://account.box.com/api/oauth2/authorize',
    'https://api.box.com/oauth2/token',
    'https://api.box.com/oauth2/revoke',
    'root_readonly',
  ),
]

export const customTemplate: ConnectorTemplate = {
  ...template('', '', '', ''),
  token_endpoint_auth_method: 'client_secret_basic',
}
