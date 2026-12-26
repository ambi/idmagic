import { defineDictionary } from '../../lib/i18n'

export const delegatedAuthenticationDictionary = defineDictionary(
  {
    title: '委譲認証',
    description:
      '取り込み元のパスワードで認証する設定と接続の試験を管理します。操作はすぐに反映されます。',
    back: 'Connector の詳細へ戻る',
    enabled: '有効',
    disabled: '無効',
    status: '委譲認証の状態',
    capable: '暗号化能力を登録済み',
    unavailable: 'Connector の常駐を起動して暗号化能力を登録してください。',
    enable: '委譲認証を有効にする',
    disable: '委譲認証を無効にする',
    working: '処理中…',
    settingFailed:
      '委譲認証の設定を変更できませんでした。Connector の状態とローカルパスワードの有無を確認してください。',
    confirm: '設定を変更',
    confirmDescription:
      'この取り込み元のユーザーのパスワード認証に影響します。無効にしてもローカルパスワードは作成されません。この設定は後から変更できます。',
    testTitle: '接続の試験',
    testDescription:
      'この Connector から取り込んだユーザーの ID と AD のパスワードを入力します。試験はログインセッションを発行しません。',
    userID: 'ユーザーの ID',
    scimLinkTitle: 'SCIM ユーザーとの関連付け',
    sourceToken: 'SCIM API トークンの ID',
    upnAttribute: 'AD UPN の保存先',
    adObjectGUID: 'AD の objectGUID（base64）',
    link: '検証して関連付ける',
    unlink: '関連付けを解除する',
    linked: 'AD 認証の関連付けを保存しました。',
    unlinked: 'AD 認証の関連付けを解除しました。',
    linkFailed:
      '関連付けを変更できませんでした。User、取り込み元、不変 ID と Connector の状態を確認してください。',
    unlinkDescription:
      'この User の AD パスワード認証を停止します。SCIM の User は残り、再度検証して関連付けられます。',
    password: 'AD のパスワード',
    test: '照合を試す',
    testing: '照合中…',
    testFailed: '試験を実行できませんでした。権限、入力と試行の制限を確認してください。',
    accepted: 'パスワードの照合に成功しました。',
    invalid_credentials: '資格情報が拒否されました。',
    account_locked: 'AD のアカウントがロックされています。',
    account_disabled: 'AD のアカウントが無効です。',
    account_expired: 'AD のアカウントの期限が切れています。',
    password_expired: 'AD のパスワードの期限が切れています。',
    password_change_required: 'AD でパスワードを変更してください。',
    connector_unavailable:
      'Connector から期限内に応答がありません。常駐プロセスと IdMagic への接続を確認してください。',
    directory_unavailable:
      'ディレクトリへ接続できません。DC の接続、証明書とサービスアカウントを確認してください。',
  },
  {
    title: 'Delegated authentication',
    description:
      'Manage authentication with source directory passwords and test connectivity. Actions take effect immediately.',
    back: 'Back to connector details',
    enabled: 'Enabled',
    disabled: 'Disabled',
    status: 'Delegated authentication status',
    capable: 'Encryption capability registered',
    unavailable: 'Start the connector daemon to register its encryption capability.',
    enable: 'Enable delegated authentication',
    disable: 'Disable delegated authentication',
    working: 'Working…',
    settingFailed:
      "Couldn't change delegated authentication. Check the connector status and whether any local passwords remain.",
    confirm: 'Change setting',
    confirmDescription:
      'This affects password authentication for users from this source. Disabling does not create local passwords. You can change this setting again later.',
    testTitle: 'Connection test',
    testDescription:
      'Enter the ID of a user imported by this connector and their AD password. This test does not issue a login session.',
    userID: 'User ID',
    scimLinkTitle: 'SCIM user association',
    sourceToken: 'SCIM API token ID',
    upnAttribute: 'AD UPN destination',
    adObjectGUID: 'AD objectGUID (base64)',
    link: 'Verify and associate',
    unlink: 'Remove association',
    linked: 'AD authentication association saved.',
    unlinked: 'AD authentication association removed.',
    linkFailed:
      "Couldn't change the association. Check the user, source, immutable ID, and connector status.",
    unlinkDescription:
      'AD password authentication for this user will stop. The SCIM user remains and can be associated again after verification.',
    password: 'AD password',
    test: 'Test credentials',
    testing: 'Testing…',
    testFailed: "Couldn't run the test. Check permissions, input, and attempt limits.",
    accepted: 'Password verification succeeded.',
    invalid_credentials: 'The credentials were refused.',
    account_locked: 'The AD account is locked.',
    account_disabled: 'The AD account is disabled.',
    account_expired: 'The AD account has expired.',
    password_expired: 'The AD password has expired.',
    password_change_required: 'Change the password in AD.',
    connector_unavailable:
      'The connector did not respond before the deadline. Check its daemon and connection to IdMagic.',
    directory_unavailable:
      'The directory is unavailable. Check the DC connection, certificate, and service account.',
  },
)
