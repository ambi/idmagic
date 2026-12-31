import { defineDictionary } from '../../lib/i18n'

// reason* の鍵は spec/idmagic/modules/workloadidentity/models.tsp の WorkloadAttestationRejected.reason が
// 列挙する 13 個の理由コードと 1 対 1 で対応する。仕様が理由を増やしたらここも増やす。
export const adminWorkloadIdentityDictionary = defineDictionary(
  {
    pageTitle: 'ワークロード ID 発行元',
    pageDescription:
      'エージェントが動く環境（GitHub Actions、Kubernetes、SPIRE など）が発行した ID を信頼して、鍵を配らずにエージェントを認証します（ワークロード ID フェデレーション）。発行元ごとに、発行者かトラストドメインと、署名の検証に使う鍵の取得元を登録します。どのエージェントとして扱うかは、各エージェントの資格情報か、WAG の発行元の詳細で決めます。',
    registerTrustBundle: '発行元を追加',
    registerTrustBundleTitle: 'ワークロード ID 発行元の追加',
    templateLabel: 'テンプレート',
    templateHelp:
      '選ぶと、発行元に合わせた値を下の欄に入れます。選び直すと、欄の入力を置き換えます。',
    templateNone: '使わない',
    emptyNotice: '発行元はまだありません。',
    backToList: '一覧に戻る',
    reloadAriaLabel: '再読み込み',

    tableHeaderName: '名前',
    tableHeaderProfile: '種類',
    tableHeaderTrustDomain: 'トラストドメイン',
    tableHeaderIssuer: '発行者',
    tableHeaderStatus: '状態',
    tableHeaderJwksCachedAt: 'JWKS 最終取得',

    statusEnabled: '有効',
    statusDisabled: '無効',

    detail: '詳細',
    edit: '編集',
    delete: '削除',
    disable: '無効化',
    enable: '再有効化',
    refreshJwks: 'JWKS を再取得',
    cancel: 'キャンセル',
    register: '登録',
    update: '更新',
    create: '追加',

    nameLabel: '名前',
    nameHelp: 'テナント内で一意な管理用の表示名です。',
    trustDomainLabel: 'トラストドメイン',
    trustDomainPlaceholder: 'example.org',
    trustDomainHelp: '運用者が定める発行者グループのラベルです。登録後は変更できません。',
    trustDomainSpiffeHelp:
      'SPIFFE のトラストドメインです。小文字の英字、数字、「.」「-」「_」だけを使えます。テナントの SPIFFE の発行元の間で一意で、登録後は変更できません。',
    issuerLabel: '発行者',
    issuerPlaceholder: 'https://issuer.example',
    issuerHelp:
      'アテステーショントークンの iss クレームと完全に一致する必要があります。登録後は変更できません。',
    issuerSpiffeHelp:
      '省略すると iss クレームを確かめず、主体の SPIFFE ID のトラストドメインで発行元を探します。SPIRE で jwt_issuer を設定した場合だけ入力します。登録後は変更できません。',
    profileLabel: '種類',
    profileOidc: 'OIDC（Kubernetes など）',
    profileSpiffe: 'SPIFFE',
    profileOidcHelp:
      'Kubernetes の ServiceAccount トークンなど、発行者の iss で識別する JWT を検証します。登録後は変更できません。',
    profileSpiffeHelp:
      '主体が SPIFFE ID であること、そのトラストドメインが一致すること、kid と typ を SPIFFE の規則で検証します。登録後は変更できません。',
    keySourceLabel: '署名の検証に使う鍵',
    keySourceUri: 'JWKS の URL から取得する',
    keySourcePaste: 'JWKS を貼り付ける',
    spiffeKeySourceUri: 'バンドルの URL から取得する',
    spiffeKeySourcePaste: 'バンドルを貼り付ける',
    jwksKeepHelp: '空のままなら、登録済みの鍵を保ちます。',
    jwksRequiredError: 'JSON を貼り付けてください。',
    jwksUriLabel: 'JWKS の URL',
    jwksUriPlaceholder: 'https://issuer.example/keys',
    jwksUriHelp: 'https のみを受け付けます。',
    jwksLabel: 'JWKS',
    advancedSettings: '詳細設定',
    spiffeBundleJsonLabel: 'バンドル（JSON）',
    spiffeBundleJsonHelp:
      'SPIFFE バンドルか JWKS の JSON をそのまま貼り付けます。鍵を替えるときは、貼り付け直します。',
    acceptedAudiencesSpiffeHelp:
      'Token Exchange で JWT-SVID を提示するときに受け付ける aud です。SPIFFE ID によるクライアント認証では使いません（aud はテナントの発行者識別子だけを受け付けます）。空白またはカンマで区切ります。',
    spiffeBundleUrlLabel: 'バンドルの URL',
    spiffeBundleUrlPlaceholder: 'https://spire.example/bundle',
    spiffeBundleUrlHelp:
      'SPIFFE のバンドルエンドポイント（https_web）の URL です。SPIRE の OIDC Discovery Provider の JWKS の URL も指定できます。',
    jwksPlaceholder: '{"keys": []}',
    jwksHelp: '発行者の JWKS の JSON をそのまま貼り付けます。鍵を替えるときは、貼り付け直します。',
    jwksInvalidError: 'JSON として読み取れません。',
    trustDomainInvalidError:
      'SPIFFE のトラストドメインには、小文字の英字、数字、.、-、_ だけを使ってください。',
    issuerHttpsError: '発行者は https:// で始まる URL で入力してください。',
    acceptedAudiencesLabel: '受理する Audience',
    acceptedAudiencesPlaceholder: 'idmagic, https://idmagic.example',
    acceptedAudiencesHelp:
      'Token Exchange でトークンを提示するときに受け付ける aud です。OIDC のワークロード ID によるクライアント認証では使いません（aud はテナントの発行者識別子だけを受け付けます）。空白またはカンマで区切って入力します。1 つ以上必要です。',
    maxTtlLabel: 'アテステーションの最大有効期間（秒）',
    maxTtlHelp: 'トークン自身の exp - iat がこの値を超えると拒否します。',
    includeSubjectLabel: '検証した主体をトークンに載せる',
    includeSubjectHelp:
      'ワークロードの主体（sub）と確認できた発行者（iss）を、発行するアクセストークンとイントロスペクションの workload に載せます。名前空間やリポジトリ名などの内部の構成が、トークンを受け取るリソースサーバーに見えます。監査ログには、この設定によらず記録します。',
    includeSubjectDetailLabel: 'トークンへの主体の記載',
    includeSubjectOn: '載せる',
    includeSubjectOff: '載せない',

    jwksSourceLabel: 'JWKS',
    jwksSourceInline: 'インライン JWKS',
    jwksSourceNone: '未設定',
    jwksCachedAtLabel: 'JWKS 最終取得',
    createdAtLabel: '作成',
    updatedAtLabel: '更新',
    profileDetailLabel: '種類',
    trustDomainDetailLabel: 'トラストドメイン',
    issuerDetailLabel: '発行者',
    issuerNotChecked: '未登録（iss を確かめない）',
    acceptedAudiencesDetailLabel: '受理する Audience',
    maxTtlDetailLabel: '最大有効期間',
    seconds: '秒',

    bindingsTitle: '関連付け',
    bindingsDescription:
      '外部の主体を表す glob パターンを、同じテナントのエージェントへ対応付けます。パターンに一致しない主体と、複数の関連付けに一致して対象を一意に決められない主体は拒否されます。',
    bindingsEmptyNotice: '関連付けはまだありません。',
    tableHeaderSubjectPattern: '主体パターン',
    tableHeaderAgent: 'エージェント',
    agentLabel: 'エージェント',
    unboundAgent: '認証が未設定',
    fetchIssuerMetadata: '発行者情報を読み込む',
    fetchingIssuerMetadata: '発行者情報を取得中…',
    applyIssuerMetadata: 'この JWKS URI を適用',
    issuerMetadataFailed:
      '発行者情報を取得できませんでした。URL を確認するか、手動で入力してください。',
    multipleCredentialsWarning:
      'このエージェントはクレデンシャルの紐付けを複数持ちます。交換に使われるのはそのうち 1 つだけです。',
    noAgentsNotice: '対応付けられるエージェントがありません。先にエージェントを登録してください。',

    rejectionsTitle: 'アテステーションの拒否',
    rejectionsDescription: '直近の拒否を理由とともに表示します。設定の誤りはここに現れます。',
    rejectionsEmptyNotice: '直近の拒否はありません。',
    rejectionsTruncatedEmptyNotice:
      '取得した直近の範囲には、この発行元に対する拒否はありませんでした。それより古い拒否は監査イベントから探してください。',
    tableHeaderOccurredAt: '発生時刻',
    tableHeaderReason: '理由',
    rejectionsLoadFailedError: '拒否の履歴を読み込めませんでした。',
    rejectionsUnknownBundle: 'どの発行元にも属さない',

    reasonUnregisteredIssuer: '未登録の発行者',
    reasonTrustBundleDisabled: '発行元が無効',
    reasonJwksUnavailable: 'JWKS を取得できない',
    reasonInvalidSignature: '署名が不正',
    reasonExpired: '有効期限切れ',
    reasonAudienceMismatch: 'Audience が一致しない',
    reasonTtlExceeded: '有効期間の上限を超過',
    reasonNoBindingMatch: '一致する関連付けが無い',
    reasonAmbiguousMatch: '複数の関連付けに一致',
    reasonAgentNotActive: '対応先エージェントが有効でない',
    reasonAgentUnbound: '対応先エージェントにクレデンシャルが無い',
    reasonInvalidSpiffeId: '主体が SPIFFE ID でない',
    reasonTrustDomainMismatch: 'トラストドメインが一致しない',
    reasonClientNotBound: '要求のクライアントが対応先エージェントに紐付いていない',
    reasonReplayed: '同じ jti の JWT-SVID を再び受けた',

    deleteBundleTitle: '発行元を削除',
    deleteBundleMessage:
      '「{name}」を削除します。配下の関連付け {count} 件も同時に削除され、この発行者からのトークン交換はすべて拒否されるようになります。この操作は取り消せません。',
    deleteBundleMessageNoBindings:
      '「{name}」を削除します。この発行者からのトークン交換はすべて拒否されるようになります。この操作は取り消せません。',
    disableBundleTitle: '発行元を無効化',
    enableBundleAriaLabel: '発行元を再有効化',
    disableBundleMessage:
      '「{name}」を無効化します。配下の関連付け {count} 件は、再有効化するまでトークン交換に使えなくなります。',
    disableBundleMessageNoBindings:
      '「{name}」を無効化します。再有効化するまで、この発行者からのトークン交換は拒否されます。',

    registeredNotice: '{name} を登録しました。',
    updatedNotice: '{name} を更新しました。',
    deletedNotice: '{name} を削除しました。',
    disabledNotice: '{name} を無効化しました。',
    enabledNotice: '{name} を再有効化しました。',
    jwksRefreshedNotice: 'JWKS を取得しました。鍵は {count} 個です。',
    spiffeBundleRefreshedNotice:
      'バンドルを取得しました。JWT-SVID の検証に使う鍵は {count} 個です。',
    jwksUnreachableError: 'JWKS を取得できませんでした。取得元の設定を確認してください。',
    saveFailedError: '保存できませんでした。',
    genericActionError: '操作を完了できませんでした。',
  },
  {
    pageTitle: 'Workload ID issuers',
    pageDescription:
      'Authenticate agents without distributing keys by trusting the IDs that their environments issue, such as GitHub Actions, Kubernetes, and SPIRE (workload identity federation). For each issuer, register its issuer URL or trust domain and where to get the keys that verify signatures. Which agent a workload signs in as is set in the credentials of each agent, or in the details of a WAG issuer.',
    registerTrustBundle: 'Add issuer',
    registerTrustBundleTitle: 'Add a workload ID issuer',
    templateLabel: 'Template',
    templateHelp:
      'Choosing one fills the fields below for that issuer. Choosing another replaces what you entered.',
    templateNone: 'None',
    emptyNotice: 'No issuers yet.',
    backToList: 'Back to list',
    reloadAriaLabel: 'Reload',

    tableHeaderName: 'Name',
    tableHeaderProfile: 'Profile',
    tableHeaderTrustDomain: 'Trust domain',
    tableHeaderIssuer: 'Issuer',
    tableHeaderStatus: 'Status',
    tableHeaderJwksCachedAt: 'JWKS fetched',

    statusEnabled: 'Enabled',
    statusDisabled: 'Disabled',

    detail: 'Details',
    edit: 'Edit',
    delete: 'Delete',
    disable: 'Disable',
    enable: 'Enable',
    refreshJwks: 'Refresh JWKS',
    cancel: 'Cancel',
    register: 'Register',
    update: 'Update',
    create: 'Add',

    nameLabel: 'Name',
    nameHelp: 'A display name that is unique within the tenant.',
    trustDomainLabel: 'Trust domain',
    trustDomainPlaceholder: 'example.org',
    trustDomainHelp:
      'A label your operators use for a group of issuers. It cannot be changed after registration.',
    trustDomainSpiffeHelp:
      'The SPIFFE trust domain. Use only lowercase letters, digits, ".", "-", and "_". It must be unique among the SPIFFE issuers of the tenant and cannot be changed after registration.',
    issuerLabel: 'Issuer',
    issuerPlaceholder: 'https://issuer.example',
    issuerHelp:
      'Must match the iss claim of the attestation token exactly. It cannot be changed after registration.',
    issuerSpiffeHelp:
      'When omitted, the iss claim is not checked and the workload ID issuer is found by the trust domain of the SPIFFE ID in the subject. Enter it only if SPIRE sets jwt_issuer. It cannot be changed after registration.',
    profileLabel: 'Type',
    profileOidc: 'OIDC (Kubernetes and others)',
    profileSpiffe: 'SPIFFE',
    profileOidcHelp:
      'Verifies JWTs identified by their issuer, such as Kubernetes service account tokens. It cannot be changed after registration.',
    profileSpiffeHelp:
      'Also checks that the subject is a SPIFFE ID in this trust domain, and checks kid and typ by the SPIFFE rules. It cannot be changed after registration.',
    keySourceLabel: 'Keys that verify signatures',
    keySourceUri: 'Fetch from a JWKS URL',
    keySourcePaste: 'Paste a JWKS',
    spiffeKeySourceUri: 'Fetch from the bundle URL',
    spiffeKeySourcePaste: 'Paste the bundle',
    jwksKeepHelp: 'Leave it empty to keep the registered keys.',
    jwksRequiredError: 'Paste the JSON.',
    jwksUriLabel: 'JWKS URL',
    jwksUriPlaceholder: 'https://issuer.example/keys',
    jwksUriHelp: 'Only https is accepted.',
    jwksLabel: 'JWKS',
    advancedSettings: 'Advanced settings',
    spiffeBundleJsonLabel: 'Bundle (JSON)',
    spiffeBundleJsonHelp:
      'Paste a SPIFFE bundle or JWKS as JSON. Paste it again to replace the keys.',
    acceptedAudiencesSpiffeHelp:
      'The aud accepted when a JWT-SVID is presented through Token Exchange. Client authentication with a SPIFFE ID does not use it (its aud must be only the tenant issuer identifier). Separate values with spaces or commas.',
    spiffeBundleUrlLabel: 'Bundle URL',
    spiffeBundleUrlPlaceholder: 'https://spire.example/bundle',
    spiffeBundleUrlHelp:
      'The URL of the SPIFFE bundle endpoint (https_web). The JWKS URL of the SPIRE OIDC Discovery Provider also works.',
    jwksPlaceholder: '{"keys": []}',
    jwksHelp: 'Paste the JWKS JSON of the issuer as is. Paste it again to replace the keys.',
    jwksInvalidError: 'Not readable as JSON.',
    trustDomainInvalidError:
      'Use only lowercase letters, digits, ., -, and _ in a SPIFFE trust domain.',
    issuerHttpsError: 'Enter an issuer URL that starts with https://.',
    acceptedAudiencesLabel: 'Accepted audiences',
    acceptedAudiencesPlaceholder: 'idmagic, https://idmagic.example',
    acceptedAudiencesHelp:
      'The aud accepted when a token is presented through Token Exchange. Client authentication with an OIDC workload identity does not use it (only the tenant issuer identifier is accepted as aud). Separate values with spaces or commas. At least one is required.',
    maxTtlLabel: 'Maximum attestation lifetime (seconds)',
    maxTtlHelp: 'Tokens whose own exp - iat exceeds this value are rejected.',
    includeSubjectLabel: 'Include the verified subject in tokens',
    includeSubjectHelp:
      'Adds the workload subject (sub) and the confirmed issuer (iss) to workload in issued access tokens and introspection responses. Resource servers that receive the token can see internal details such as namespaces and repository names. The audit log records them regardless of this setting.',
    includeSubjectDetailLabel: 'Subject in tokens',
    includeSubjectOn: 'Included',
    includeSubjectOff: 'Not included',

    jwksSourceLabel: 'JWKS',
    jwksSourceInline: 'Inline JWKS',
    jwksSourceNone: 'Not configured',
    jwksCachedAtLabel: 'JWKS fetched',
    createdAtLabel: 'Created',
    updatedAtLabel: 'Updated',
    profileDetailLabel: 'Type',
    trustDomainDetailLabel: 'Trust domain',
    issuerDetailLabel: 'Issuer',
    issuerNotChecked: 'Not registered (iss is not checked)',
    acceptedAudiencesDetailLabel: 'Accepted audiences',
    maxTtlDetailLabel: 'Maximum lifetime',
    seconds: 'seconds',

    bindingsTitle: 'Bindings',
    bindingsDescription:
      'Map glob patterns over external subjects to agents in the same tenant. Subjects that match no pattern, and subjects that match several bindings so no single agent can be chosen, are rejected.',
    bindingsEmptyNotice: 'No bindings yet.',
    tableHeaderSubjectPattern: 'Subject pattern',
    tableHeaderAgent: 'Agent',
    agentLabel: 'Agent',
    unboundAgent: 'No authentication',
    fetchIssuerMetadata: 'Fetch issuer metadata',
    fetchingIssuerMetadata: 'Fetching issuer metadata…',
    applyIssuerMetadata: 'Apply this JWKS URI',
    issuerMetadataFailed:
      "Couldn't fetch issuer metadata. Check the URL or enter the settings manually.",
    multipleCredentialsWarning:
      'This agent has several credential bindings. Only one of them is used for the exchange.',
    noAgentsNotice: 'No agents to bind to. Register an agent first.',

    rejectionsTitle: 'Rejected attestations',
    rejectionsDescription:
      'The most recent rejections with their reason. Misconfiguration shows up here.',
    rejectionsEmptyNotice: 'No recent rejections.',
    rejectionsTruncatedEmptyNotice:
      'The most recent window held no rejection for this issuer. Look in the audit events for older ones.',
    tableHeaderOccurredAt: 'Occurred',
    tableHeaderReason: 'Reason',
    rejectionsLoadFailedError: "Couldn't load the rejection history.",
    rejectionsUnknownBundle: 'Not attributed to a bundle',

    reasonUnregisteredIssuer: 'Unregistered issuer',
    reasonTrustBundleDisabled: 'Issuer disabled',
    reasonJwksUnavailable: 'JWKS unavailable',
    reasonInvalidSignature: 'Invalid signature',
    reasonExpired: 'Expired',
    reasonAudienceMismatch: 'Audience mismatch',
    reasonTtlExceeded: 'Token lifetime exceeded',
    reasonNoBindingMatch: 'No matching binding',
    reasonAmbiguousMatch: 'Several bindings matched',
    reasonAgentNotActive: 'Bound agent is not active',
    reasonAgentUnbound: 'Bound agent has no credential',
    reasonInvalidSpiffeId: 'Subject is not a SPIFFE ID',
    reasonTrustDomainMismatch: 'Trust domain does not match',
    reasonClientNotBound: 'Requesting client is not bound to the agent',
    reasonReplayed: 'JWT-SVID with the same jti was reused',

    deleteBundleTitle: 'Delete issuer',
    deleteBundleMessage:
      'Delete "{name}". Its {count} binding(s) are deleted with it, and every token exchange from this issuer will be rejected. This cannot be undone.',
    deleteBundleMessageNoBindings:
      'Delete "{name}". Every token exchange from this issuer will be rejected. This cannot be undone.',
    disableBundleTitle: 'Disable issuer',
    enableBundleAriaLabel: 'Enable issuer',
    disableBundleMessage:
      'Disable "{name}". Its {count} binding(s) cannot be used for token exchange until it is enabled again.',
    disableBundleMessageNoBindings:
      'Disable "{name}". Token exchange from this issuer is rejected until it is enabled again.',

    registeredNotice: '{name} has been registered.',
    updatedNotice: '{name} has been updated.',
    deletedNotice: '{name} has been deleted.',
    disabledNotice: '{name} has been disabled.',
    enabledNotice: '{name} has been enabled.',
    jwksRefreshedNotice: 'The JWKS has been fetched. It has {count} key(s).',
    spiffeBundleRefreshedNotice:
      'The bundle has been fetched. It has {count} key(s) that verify JWT-SVIDs.',
    jwksUnreachableError: "Couldn't fetch the JWKS. Check the JWKS URI configuration.",
    saveFailedError: "Couldn't save.",
    genericActionError: 'The operation failed.',
  },
)
