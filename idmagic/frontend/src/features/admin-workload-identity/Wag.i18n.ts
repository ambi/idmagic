import { defineDictionary } from '../../lib/i18n'

export const wagDictionary = defineDictionary(
  {
    description:
      '外部の基盤が署名した Workload Authorization Grant（WAG）を信頼し、その基盤で動くエージェントを、登録したエージェントに対応付けます。',
    editTitle: 'WAG 発行元の編集',
    detailTitle: 'WAG 発行元の詳細',
    register: '登録',
    save: '保存',
    saving: '保存中…',
    saved: 'WAG の設定を保存しました。',
    failed: 'WAG の設定を保存できませんでした。',
    back: '一覧に戻る',
    cancel: 'キャンセル',
    edit: '編集',
    name: '名前',
    issuer: '発行元（issuer）',
    kind: '種類',
    genericHelp: 'WAG を発行する基盤を、発行者と署名の検証に使う公開鍵で信頼します。',
    claudeHelp:
      'Claude Managed Agents が発行する WAG を信頼します。個体は agent_id クレームで見分けます。',
    generic: '汎用 WAG',
    claude: 'Claude Managed Agents',
    partitionName: '発行元を区別するクレーム名',
    partitionValue: '発行元を区別するクレーム値',
    audienceTenant: '受け入れ先（aud_tenant）',
    identityClaim: '個体を見分けるクレーム名',
    identityClaimHelp:
      '署名済みの文字列クレームを指定します。省略すると sub を使います。個別の対応付けは、このクレームの値で個体を指します。',
    immutable:
      '発行元（issuer）、種類、区別クレーム、受け入れ先（aud_tenant）、個体を見分けるクレームは、登録後に変更できません。',
    keySource: '公開鍵の取得元',
    keep: '現在の取得元を保持',
    uri: 'JWKS URI を指定',
    inline: '公開 JWKS を貼り付け',
    discover: 'issuer の OIDC Discovery から取得',
    jwksUri: 'JWKS URI',
    jwks: '公開 JWKS（JSON）',
    keyHelp:
      '署名の検証に使う公開鍵だけを指定してください。秘密鍵は貼り付けないでください。Discovery は保存時に取得します。',
    inlineStored: '登録済みの公開 JWKS（内容は API から返りません）',

    acceptance: 'テナント全体の WAG 受け入れ',
    enableAcceptance: 'WAG の受け入れを有効化',
    disableAcceptance: 'WAG の受け入れを無効化',
    acceptanceHelp:
      'WAG の発行元を登録しても、受け入れは有効になりません。受け入れが有効な間、有効な発行元の WAG を、エージェントに対応付けた個体にだけ交換します。',
    enabled: '有効',
    disabled: '無効',
    status: '状態',
    enable: '有効化',
    disable: '無効化',
    confirm: '変更を保存',
    confirmTitle: 'WAG の設定を変更しますか？',
    confirmAcceptance:
      'このテナント全体の WAG 受け入れを「{state}」にします。発行元ごとの設定は保持します。後から元の状態へ変更できます。',
    confirmProvider: '「{name}」を「{state}」にします。後から元の状態へ変更できます。',
    lifetimeHelp:
      '無効化すると、以後のトークンの発行を拒否し、発行済みのトークンはイントロスペクションで無効になります。トークンを直接検証するサーバー（IdMagic のゲートウェイを含む）では、有効期限（最長 60 秒）まで使えます。',
    audit: '監査イベントを確認',
  },
  {
    description:
      'Trust Workload Authorization Grants (WAGs) signed by an external platform, and link the agents running there to registered agents.',
    editTitle: 'Edit WAG provider',
    detailTitle: 'WAG provider details',
    register: 'Register',
    save: 'Save',
    saving: 'Saving…',
    saved: 'The WAG settings have been saved.',
    failed: "Couldn't save the WAG settings.",
    back: 'Back to list',
    cancel: 'Cancel',
    edit: 'Edit',
    name: 'Name',
    issuer: 'Issuer',
    kind: 'Type',
    genericHelp:
      'Trust a platform that issues WAGs, by its issuer and the public keys that verify its signatures.',
    claudeHelp:
      'Trust WAGs issued by Claude Managed Agents. Individuals are told apart by the agent_id claim.',
    generic: 'Generic WAG',
    claude: 'Claude Managed Agents',
    partitionName: 'Issuer partition claim name',
    partitionValue: 'Issuer partition claim value',
    audienceTenant: 'Recipient tenant (aud_tenant)',
    identityClaim: 'Claim that identifies an individual',
    identityClaimHelp:
      'Name a signed string claim. If omitted, sub is used. Individual links refer to an individual by the value of this claim.',
    immutable:
      'Issuer, type, partition claim, aud_tenant and the identity claim cannot be changed after registration.',
    keySource: 'Public key source',
    keep: 'Keep current key source',
    uri: 'Specify JWKS URI',
    inline: 'Paste public JWKS',
    discover: 'Use issuer OIDC Discovery',
    jwksUri: 'JWKS URI',
    jwks: 'Public JWKS (JSON)',
    keyHelp:
      'Supply only public signing keys. Do not paste private keys. Discovery is performed when saving.',
    inlineStored: 'Registered public JWKS (the API does not return its contents)',

    acceptance: 'Tenant-wide WAG acceptance',
    enableAcceptance: 'Enable WAG acceptance',
    disableAcceptance: 'Disable WAG acceptance',
    acceptanceHelp:
      'Registering a WAG provider does not enable acceptance. While acceptance is enabled, WAGs from enabled providers are exchanged only for individuals linked to an agent.',
    enabled: 'Enabled',
    disabled: 'Disabled',
    status: 'Status',
    enable: 'Enable',
    disable: 'Disable',
    confirm: 'Save changes',
    confirmTitle: 'Change WAG settings?',
    confirmAcceptance:
      'Set WAG acceptance for this entire tenant to “{state}”. Provider settings will be kept. You can change it back later.',
    confirmProvider: 'Set “{name}” to “{state}”. You can change it back later.',
    lifetimeHelp:
      'Disabling rejects future token issuance, and tokens already issued become inactive on introspection. Servers that verify tokens directly, including the IdMagic Gateway, accept them until they expire (60 seconds at most).',
    audit: 'View audit events',
  },
)
