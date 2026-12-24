import { defineDictionary } from '../../lib/i18n'

export const adminMcpResourceServersDictionary = defineDictionary(
  {
    hostingMode: 'ゲートウェイの提供形態',
    directConnectionPublish: '接続先を利用する AI アプリと主体の割り当てを設定します。',
    gatewayInUse:
      'この接続先はゲートウェイが参照しています。先にゲートウェイの上流または集約から外してください。',
    managed: 'マネージド型',
    selfHosted: 'セルフホスト型',
    managedHelp: 'IdMagic 側で実行します。ゲートウェイの別途配置は不要です。',
    selfHostedHelp: 'MCP サーバーの近くや専用ホストへ、ゲートウェイを配置して運用します。',
    upstreamURL: '上流の URL',
    upstreamAuthentication: '上流の認証方式',
    exchangeAuthentication: 'IdMagic のトークン',
    vaultAuthentication: '外部サービスの OAuth',
    exchangeHelp: '同じテナントに登録済みの HTTPS のリソース URL を指定します。',
    vaultHelp: '利用者本人が連携した外部サービスの接続を使います。',
    allowedOrigins: '許可するブラウザーのオリジン',
    allowedOriginsHelp:
      'https://agent.example の形で空白区切りで指定します。空欄では Origin 付きの要求を拒否します。',
    managedResultIntro: 'Agent は次の公開 URL へ接続します。ゲートウェイの起動作業は不要です。',
    publicURL: 'Agent の接続 URL',
    connectionGuide: '接続の準備と配布',
    connectionProtocol:
      'MCP 2026-07-28 の stateless HTTP に対応したクライアントと上流を使います。tools/list と tools/call を提供します。',
    connectionPublish:
      '編集画面のゲートウェイの規則に上流のツール名と変更度を書き、Agent と、本人かその所属する Group に段階を割り当てます。上流のツールの追加や名前の変更も管理者が規則へ反映します。割り当ては次の画面で行います：',
    connectionVault:
      '利用者本人が次の画面で対象の外部サービスを連携します。上流が接続を拒否した場合は再連携か、管理者による接続設定の確認を行います。',
    connectionServices: '本人の外部サービス接続',
    connectionAuthorize:
      '利用者へ接続 URL とこの手順を配ります。クライアントでこの URL を接続先と認可の resource に指定し、必要なスコープでトークンを取得して呼び出します。',
    connectionUnsupported:
      '2025 版、legacy SSE、prompts、resources、MCP Apps には対応していません。任意のデスクトップクライアントでの接続を保証するものではありません。',
    connectionCredentials:
      'ゲートウェイの資格情報は MCP クライアントへ配らないでください。URL の配布だけでは実行権限は付与されません。',
    selfHostedConnectionURL:
      'ゲートウェイをこの URL で公開します。MCP クライアントは、この URL を接続先と認可の resource の両方に使います。',
    selfHostedConnectionModes:
      'MCP 2026-07-28 の stateless HTTP に対応したクライアントを使います。tools/list を現在の割り当てで絞ることと、URL の elicitation を宣言したクライアントを人の承認へ導くことは、proxy のモードでだけ働きます。envoy_ext_authz のモードではどちらも働きません。',
    selfHostedConnectionPublish:
      'ゲートウェイの設定の rules にツールと変更度を書き、Agent と、本人かその所属する Group に段階を割り当てます。割り当ては次の画面で行います：',
    publicKey: 'ゲートウェイの専用公開鍵（JWK）',
    exchangeBypassHelp:
      '上流では、この公開鍵のサムプリント（JKT）に束縛したトークンだけを受け付けてください。',
    vaultBypassHelp:
      '上流の資格情報は IdMagic だけが保持し、Agent が上流を直接呼べないようにしてください。',
    managedResultNext:
      '編集画面のゲートウェイの規則にツールと変更度を書き、接続先の画面で段階を割り当てます。',
    statusActive: '有効',
    statusDisabled: '無効',
    toolCount: 'ゲートウェイの規則のツール',
    selectServer: '{name} の詳細を表示',
    selectServerNotice: '一覧からリソースサーバーを選んでください。',
    emptyHelp: '「リソースサーバーを登録」から登録できます。',
    copy: 'コピー：{label}',
    resultSecretHelp: 'この画面を離れると再表示できません。',
    resultConfigHelp:
      'idmagic-mcp-gateway の設定ファイルとして保存します。upstream を保護する MCP サーバーの URL に置き換え、client_secret_file で指定したファイルにクライアントシークレットを書きます。',
    resultNext:
      'ゲートウェイは、設定の rules に書いたツールを変更度とトークンの段階のスコープで判定します。rules にないツールは実行されません。次に接続先の画面で段階を割り当てます。',
    updatedNotice: '{resource} を更新しました。',
    registeredNotice: '{resource} を登録しました。',
    saveFailedError: '保存できませんでした。',
    deletedNotice: '{resource} を削除しました。',
    deleteFailedError: '削除できませんでした。',
    pageTitle: 'MCP リソースサーバー',
    pageDescription:
      'MCP ツールやデータソースのリソース URL と、アクセストークンで許可するスコープを管理します。',
    registerResourceServer: 'リソースサーバーを登録',
    registerResourceServerTitle: 'リソースサーバーの登録',
    resourceLabel: 'リソース URL',
    resourcePlaceholder: 'https://mcp.example.com',
    nameLabel: '表示名',
    scopesLabel: 'サーバーが検査するスコープ',
    scopesPlaceholder: 'files:read, files:write',
    scopesHelp:
      'ゲートウェイで守る構成では入力は不要です。トークンには割り当てた段階が段階のスコープ（mcp.read、mcp.write、mcp.destructive）として載ります。MCP サーバー自身がトークンを検査する構成だけ、サーバーが定めたスコープ名を空白かカンマで区切って入力します。',
    scopesTierReserved:
      '段階のスコープ（mcp.read、mcp.write、mcp.destructive）は入力できません。割り当てた段階から載ります。',
    downstreamAdvanced: 'ゲートウェイが上流へ別のトークンで転送する構成（トークン交換）',
    downstreamHelp:
      '上流が IdMagic の別の宛先のトークンを求めるときに設定します。ゲートウェイは許可した呼び出しごとに、この宛先のトークンへ交換して転送します。ゲートウェイの設定の downstream.resource と同じ値にしてください。',
    downstreamResource: '上流の宛先（resource）',
    downstreamScopes: '上流へのトークンのスコープ',
    downstreamScopesHelp:
      '空白区切りで指定します。交換したトークンはこのスコープを持ち、更新トークンは発行されません。',
    downstreamScopesReserved: 'offline_access と account:* のスコープは指定できません。',
    operationsHeading: 'ツール以外の操作の規則',
    toolName: 'MCP ツール名',
    toolNameDuplicate: '同じ名前のツールが規則にあります。',
    toolImpact: '変更度',
    toolImpactNone: '変更しない（読み取りだけ）',
    toolImpactReversible: '取り消せる変更',
    toolImpactIrreversible: '取り消せない変更',
    toolImpactUnset: '未設定',
    toolImpactUnsetHelp:
      '変更度のないツールは「すべて」の段階にだけ含まれ、mcp.destructive を要ります。',
    toolArgument: '対象 ID を渡す引数',
    assignments: '利用するエージェント',
    assignmentEdit: '割り当てを編集',
    selectAgent: 'エージェントを選択',
    noAssignments: '利用の割り当てはまだありません。',
    assignmentsTruncated: '取得上限に達しています。一覧は完全ではありません。',
    accessTitle: 'AI アプリと割り当て',
    principalAssignments: '利用する利用者と Group',
    principalAssignmentsHelp:
      'Agent が本人の代わりに操作するとき、本人かその所属する Group と、Agent の両方に割り当てが必要です。利用者や Group の割り当てだけでは Agent は実行できないため、Agent にも割り当てが必要です。割り当てと取り消しはすぐに反映されます。',
    principalAssignmentsTruncated:
      '取得上限に達しているため、ほかの割り当てが存在する可能性があります。取り消しはできません。',
    noPrincipalAssignments:
      '利用者と Group への割り当てはまだありません。下のフォームから追加します。',
    principalOperation: '操作',
    principalKind: '種類',
    principalUser: '利用者',
    principalGroup: 'Group',
    principalWagPolicy: 'WAG 発行ポリシー',
    principalWagNoConditions: '条件なし',
    principalWagPolicyHelp:
      'WAG 発行ポリシーへの割り当ては、ポリシーの条件に一致する外部ワークロードが Agent の割り当てなしに操作を実行できるようにします。',
    principalWagPoliciesUnavailable:
      'WAG 発行ポリシーを取得できないため、発行ポリシーの選択肢と名前を表示できません。利用者と Group の割り当ては操作できます。',
    principalName: '割り当てる相手',
    principalTarget: '対象の範囲',
    principalTargetService: '対象を限らない操作',
    principalTargetAny: 'すべての対象',
    principalTargetSpecific: '指定した対象だけ',
    principalTargetNone: '範囲を選んでいません。どの対象も許可しません。',
    principalTargetIDs: '対象 ID',
    principalTargetIDsHelp: '一行に一つ書きます。「:」と「#」は使えません。',
    principalInvalidTargets: '使えない対象 ID があります：{targets}',
    principalAssign: '割り当てる',
    principalAssigning: '割り当て中…',
    principalAssigned: '{name} に「{operation}」を割り当てました。',
    principalAssignFailed: '割り当てられませんでした。選択を確かめて、もう一度試してください。',
    principalAddHeading: '割り当ての追加',
    principalServerDisabled: '接続先が無効のため、新しい割り当ては追加できません。',
    principalRevoke: '取り消す',
    principalRevokeTitle: '割り当てを取り消しますか？',
    principalRevokeDescription:
      'この相手のこの操作の割り当てと、対象の範囲をすべて削除します。次の判定から実行できなくなります。',
    principalRevokeConfirm: '割り当てを取り消す',
    principalRevoked: '{name} の「{operation}」の割り当てを取り消しました。',
    principalRevokeFailed: '取り消せませんでした。もう一度試してください。',
    ruleResourceType: '対象の種類（リソース型）',
    ruleRelation: '必要な関係',
    ruleScopes: '必要なスコープ',
    ruleScopesEmpty: '先に許可スコープを入力します。',
    ruleAdd: 'ツールを追加',
    relationRuleAdd: '関係の規則を追加',
    ruleRemove: '削除',
    gatewayRules: 'ゲートウェイの規則',
    gatewayRulesHelp:
      'ツールと変更度はここで決めます。変更度は、ツールを含む段階と、呼び出しに要る段階のスコープを決めます。規則にないツールは実行されません。',
    gatewayRulesEmpty:
      '規則にツールはまだありません。ツール名を入れるか、MCP サーバーからの取得の候補から加えます。',
    gatewayRulesVersion: '保存済みのバージョン',
    ruleConstraints: '条件、承認と上限',
    ruleConstraintsUnreadable:
      'この規則の制約は入力欄で表せない形です。下の「条件や上限を JSON で編集する」で直してください。',
    ruleApproval: '実行のたびに人の承認を求める',
    ruleDetailTypeHelp:
      'トークンに求める authorization_details の type です。人の承認を求めるときは必須です。',
    ruleCondition: '条件（CEL の式）',
    ruleConditionHelp:
      '式はツール名（tool）、引数（arguments）、現在時刻（now）を読み、真偽値を返します。',
    ruleDenyWhen: '真なら拒否する',
    ruleRequireApprovalWhen: '真なら人の承認を求める',
    ruleApprovalDetailType: '承認に求める明細の種類',
    ruleLimits: '実行回数の上限',
    ruleLimitsHelp: '単位を選ばないと、この操作の実行の全体で数えます。',
    ruleLimitMaxRequests: '最大回数',
    ruleLimitWindowSeconds: '期間（秒）',
    ruleLimitBy: '数える単位',
    ruleLimitByAgent: 'エージェントごと',
    ruleLimitByUser: '利用者ごと',
    ruleLimitByResource: '対象ごと',
    ruleLimitAdd: '上限を追加',
    ruleLimitRemove: '上限を削除',
    accessRulesRowsInvalid: 'ツールの行に直す箇所があります。',
    approvalConditionConflict:
      '「実行のたびに人の承認を求める」と承認の条件は併用できません。どちらかを外してください。',
    approvalDetailTypeRequired:
      '承認の条件を使うときは、承認に求める明細の種類を入力してください。',
    approvalDetailTypeUnused: '明細の種類は、承認の条件があるときだけ使います。',
    conditionEmpty: '条件を使うときは、拒否か承認の式を入力してください。',
    conditionTooLong: '式は 1024 文字以内で入力してください。',
    limitsTooMany: '上限は 8 件までです。',
    limitRequestsRange: '最大回数は 1 から 1000000000 の整数で入力してください。',
    limitWindowRange: '期間は 1 から 2592000 秒（30 日）の整数で入力してください。',
    limitDuplicate: '同じ単位と期間の上限がほかにあります。',
    accessRulesHelp:
      'ツール以外の操作を関係で判定するときに使います。ツールの規則はゲートウェイの規則に書きます。',
    ruleNameInvalid: '英小文字で始め、英小文字、数字、「_」の 64 文字以内で入力してください。',
    ruleNameReserved: 'この種類は IdMagic が使うため、指定できません。',
    ruleDuplicate: '同じ対象の種類と関係の規則がほかにあります。',
    ruleScopesRequired: '必要なスコープを一つ以上選んでください。',
    ruleScopeUnregistered: '接続先に登録していないスコープを外してください。',
    stateLabel: '状態',
    accessTokenTTLLabel: 'アクセストークンの有効期間（秒）',
    dpopRequiredLabel: 'DPoP の束縛',
    dpopRequired: '必須',
    dpopNotRequired: '不要（Bearer）',
    dpopRequiredHelp:
      'DPoP を検証できないゲートウェイでは「不要」を選びます。DPoP によるアクセストークンの束縛を行わず、Bearer で発行します。mTLS の束縛とクライアント側の必須設定は維持します。必須の場合も mTLS の束縛で条件を満たします。',
    accessTokenTTLHelp:
      '60〜600 秒。トークンの期限で検証する接続先では、割り当ての縮小と停止が反映されるまでの遅れの上限になります。変更は次のトークン発行から適用されます。',
    update: '更新',
    register: '登録',
    cancel: 'キャンセル',
    emptyNotice: 'MCP リソースサーバーはまだありません。',
    edit: '編集',
    delete: '削除',
    backToList: '一覧に戻る',
    editResource: '{resource} の編集',
    resourceHelp:
      'AI アプリが接続する MCP サーバーの URL です。発行するトークンの宛先になり、登録後は変えられません。',
    selfHostedResourceHelp:
      'AI アプリが接続する、ゲートウェイの公開 URL です。発行するトークンの宛先になり、登録後は変えられません。',
    connectionMethod: '接続方法',
    connectionDirect: '直接接続',
    connectionRelay: 'IdMagic 経由で中継',
    connectionDirectHelp:
      'AI アプリが MCP サーバーへ直接接続します。MCP サーバーが IdMagic のトークンを検証します。',
    connectionRelayHelp:
      'AI アプリは IdMagic の公開 URL へ接続します。IdMagic が規則と割り当てを確かめ、上流へ転送します。',
    publicPath: '公開パス',
    publicPathHelp: '接続 URL：',
    publicPathInvalid:
      '英小文字、数字、「-」の 63 文字以内で入力してください。先頭と末尾に「-」は使えません。',
    exchangeRelayHelp:
      '上流の MCP サーバーが IdMagic のトークンを検証します。上流の URL が未登録の場合は、その宛先も登録します。',
    connectorLabel: '外部サービス',
    connectorUnselected: '選択してください',
    connectorEmpty: '外部サービスの OAuth 設定はまだありません。',
    connectorRegister: '外部サービスを登録',
    connectorLoadFailed: '外部サービスの一覧を取得できませんでした。',
    upstreamType: '上流の種類',
    upstreamTypeMcp: 'MCP サーバー',
    restIncomplete: '公開する操作を一つ以上選び、ツール名、説明、変更度を入力してください。',
    advancedSettings: '詳細設定',
    gatewayName: 'ゲートウェイ',
    selfHostedSetup: '自分で運用するゲートウェイで守る場合は、ゲートウェイの画面で登録します。',
    selfHostedSetupLink: 'ゲートウェイを開く',
    gatewayClientLabel: 'ゲートウェイの資格情報',
    gatewayClientNew: '新しく追加する',
    gatewayClientHelp:
      'ゲートウェイが IdMagic に実行の許可を問い合わせるときと、上流へのトークンを得るときに使います。新しく追加すると、保存と同時に追加して紐付けます。既存のサービスは名前で選びます。エージェントの資格情報ではありません。',
    createdClientPending:
      'ゲートウェイの資格情報は追加済みです（{clientId}）。ゲートウェイの登録だけが未完了です。再試行しても資格情報を追加し直しません。',
    resultHeading: '登録しました',
    resultIntro:
      'ゲートウェイの配置先へ次の値を渡します。クライアントシークレットはこの画面でだけ表示します。',
    resultClientID: 'ゲートウェイのクライアント ID',
    resultSecret: 'クライアントシークレット',
    resultConfig: 'ゲートウェイの設定ファイル（YAML）',
    resultEdit: '次の設定へ進む',
    configRulesComment:
      'ツールごとに変更度（impact）を書きます。none は mcp.read、reversible は mcp.write、\n' +
      'irreversible と変更度のないツールは mcp.destructive を要ります。割り当てた段階がトークンのスコープを決めます。',
    discoverHeading: 'MCP サーバーからの取得',
    discoverHelp:
      'MCP サーバーの Protected Resource Metadata を読み、IdMagic を認可サーバーとして宣言していれば、一覧取得専用のトークンで tools/list を取得します。取得したツールは保存せず、登録と規則も変えません。',
    discoverFetch: 'MCP サーバーから取得',
    discoverRunning: '取得中…',
    discoverFailed: 'MCP サーバーから取得できませんでした。',
    discoverRateLimited: '取得の回数が上限に達しました。しばらく待ってから再度お試しください。',
    discoverMetadataFound: 'Protected Resource Metadata を読み込みました。',
    discoverMetadataNotFound:
      'Protected Resource Metadata が見つかりません（/.well-known/oauth-protected-resource）。',
    discoverMetadataInvalid: 'Protected Resource Metadata の形が正しくありません。',
    discoverMetadataResourceMismatch:
      'Protected Resource Metadata の resource が、この登録の resource と一致しません。',
    discoverMetadataUnreachable: 'MCP サーバーへ接続できませんでした。',
    discoverIssuerNotTrusted:
      'MCP サーバーは IdMagic を認可サーバーとして宣言していないため、トークンを送っていません。',
    discoverAuthorizationServers: '宣言された認可サーバー：{servers}',
    discoverScopeSource: '出所：MCP サーバーの Protected Resource Metadata',
    discoverAddScope: 'スコープに追加',
    discoverToolsFetched: '{count} 件のツールを取得しました。',
    discoverToolsIncomplete:
      '一覧は一部です。上限で打ち切ったか、途中のページを取得できませんでした。',
    discoverToolsManagedHelp:
      '変更度の候補は MCP サーバーの注釈から提案したもので、サーバーの自己申告です。規則へ加えてから確かめ、保存します。',
    discoverToolsSelfHostedHelp:
      '変更度の候補は MCP サーバーの注釈から提案したもので、サーバーの自己申告です。確かめてゲートウェイの設定の rules に書きます。',
    discoverSuggestedImpact: '変更度の候補：{impact}',
    discoverToolInRules: '規則にあります',
    discoverAddTool: '規則に加える',
    discoverToolsSkipped: 'ツールの一覧は取得していません。',
    discoverToolsUnauthorized: 'MCP サーバーが一覧取得用のトークンを受け付けませんでした（401）。',
    discoverToolsForbidden: 'MCP サーバーが一覧の取得を許可しませんでした（403）。',
    discoverToolsUnreachable: 'tools/list の要求が MCP サーバーへ届きませんでした。',
    discoverToolsInvalid: 'tools/list の応答を一覧として読めませんでした。',
    discoverClientIDHint: 'MCP サーバーの運用者は、次の client_id の一覧取得を許可してください：',
  },
  {
    hostingMode: 'Gateway hosting',
    directConnectionPublish:
      'Configure the AI applications and principals that can use this connection.',
    gatewayInUse:
      'This connection is used by a gateway. Remove it from the upstreams or aggregations first.',
    managed: 'Managed',
    selfHosted: 'Self-hosted',
    managedHelp: 'Runs with IdMagic. No separate gateway deployment is needed.',
    selfHostedHelp: 'Deploy and operate the gateway near the MCP server or on a dedicated host.',
    upstreamURL: 'Upstream URL',
    upstreamAuthentication: 'Upstream authentication',
    exchangeAuthentication: 'IdMagic tokens',
    vaultAuthentication: 'OAuth of an external service',
    exchangeHelp: 'Use an HTTPS resource URL already registered in this tenant.',
    vaultHelp: 'Uses the external service connection that the user linked.',
    allowedOrigins: 'Allowed browser origins',
    allowedOriginsHelp:
      'Enter space-separated origins such as https://agent.example. Leave empty to reject requests with an Origin header.',
    managedResultIntro: 'Connect your agent to this public URL. No gateway startup is needed.',
    publicURL: 'Agent connection URL',
    connectionGuide: 'Prepare and distribute the connection',
    connectionProtocol:
      'Use a client and upstream supporting MCP 2026-07-28 stateless HTTP. The gateway provides tools/list and tools/call.',
    connectionPublish:
      'Write the upstream tool names and change levels in the gateway rules on the edit page, then assign a stage to the agent and to the user or a group they belong to. Administrators also reflect added or renamed upstream tools in the rules. Make assignments on this page:',
    connectionVault:
      'Each user links the upstream service on the page below. If the upstream rejects its credentials, link again or ask an administrator to check the connection settings.',
    connectionServices: 'Your external service connections',
    connectionAuthorize:
      'Distribute the connection URL and these instructions. Configure this URL as the client endpoint and authorization resource, obtain a token with the required scopes, then call the gateway.',
    connectionUnsupported:
      '2025 versions, legacy SSE, prompts, resources, and MCP Apps are not supported. Connectivity with arbitrary desktop clients is not guaranteed.',
    connectionCredentials:
      'Do not distribute the gateway credentials to MCP clients. Sharing the URL does not grant execution permissions.',
    selfHostedConnectionURL:
      'Publish your gateway at this URL. MCP clients use it as both the endpoint and the authorization resource.',
    selfHostedConnectionModes:
      'Use a client supporting MCP 2026-07-28 stateless HTTP. Only in proxy mode does the gateway narrow tools/list to current assignments and lead clients that declare URL elicitation to human approval. Neither works in envoy_ext_authz mode.',
    selfHostedConnectionPublish:
      'Write the tools and change levels in the rules of the gateway configuration, then assign a stage to the agent and to the user or a group they belong to. Make assignments on this page:',
    publicKey: 'Dedicated gateway public key (JWK)',
    exchangeBypassHelp:
      'Configure the upstream to accept only tokens bound to this public key’s thumbprint (JKT).',
    vaultBypassHelp:
      'Keep upstream credentials only in IdMagic so agents cannot call the upstream directly.',
    managedResultNext:
      'Write the tools and change levels in the gateway rules on the edit page, then assign stages on the connection page.',
    statusActive: 'Active',
    statusDisabled: 'Disabled',
    toolCount: 'Tools in gateway rules',
    selectServer: 'Show details for {name}',
    selectServerNotice: 'Choose a resource server from the list.',
    emptyHelp: 'Register one with Register resource server.',
    copy: 'Copy {label}',
    resultSecretHelp: 'You cannot view it again after leaving this screen.',
    resultConfigHelp:
      'Save this as the idmagic-mcp-gateway configuration file. Replace upstream with the URL of the MCP server to protect, and write the client secret to the file specified by client_secret_file.',
    resultNext:
      'The gateway decides the tools in its rules from their change levels and the tier scopes in tokens. Tools missing from the rules never run. Next, assign stages on the connection page.',
    updatedNotice: '{resource} has been updated.',
    registeredNotice: '{resource} has been registered.',
    saveFailedError: "Couldn't save.",
    deletedNotice: '{resource} has been deleted.',
    deleteFailedError: "Couldn't delete.",
    pageTitle: 'MCP resource servers',
    pageDescription:
      'Manage resource URLs for MCP tools and data sources and the scopes allowed in access tokens.',
    registerResourceServer: 'Register resource server',
    registerResourceServerTitle: 'Register resource server',
    resourceLabel: 'Resource URL',
    resourcePlaceholder: 'https://mcp.example.com',
    nameLabel: 'Display name',
    scopesLabel: 'Scopes checked by the server',
    scopesPlaceholder: 'files:read, files:write',
    scopesHelp:
      'Leave this empty when a gateway protects the server: tokens carry the assigned stage as tier scopes (mcp.read, mcp.write, mcp.destructive). Only when the MCP server checks tokens itself, enter the scope names it defines, separated by spaces or commas.',
    scopesTierReserved:
      'The tier scopes (mcp.read, mcp.write, mcp.destructive) cannot be entered. They come from the assigned stage.',
    downstreamAdvanced: 'The gateway forwards with a different token (token exchange)',
    downstreamHelp:
      'Set this when the upstream requires a token for another IdMagic destination. For each allowed call, the gateway exchanges for a token for this destination and forwards it. Use the same value as downstream.resource in the gateway configuration.',
    downstreamResource: 'Upstream destination (resource)',
    downstreamScopes: 'Scopes of the upstream token',
    downstreamScopesHelp:
      'Separate with spaces. The exchanged token carries these scopes, and no refresh token is issued.',
    downstreamScopesReserved: 'offline_access and scopes starting with account: are not allowed.',
    operationsHeading: 'Rules for operations other than tools',
    toolName: 'MCP tool name',
    toolNameDuplicate: 'The rules already have a tool with this name.',
    toolImpact: 'Change level',
    toolImpactNone: 'No changes (read only)',
    toolImpactReversible: 'Reversible changes',
    toolImpactIrreversible: 'Irreversible changes',
    toolImpactUnset: 'Not set',
    toolImpactUnsetHelp:
      'A tool without a change level is only in the "All" stage and requires mcp.destructive.',
    toolArgument: 'Argument that carries the target ID',
    assignments: 'Assigned agents',
    assignmentEdit: 'Edit assignment',
    selectAgent: 'Select an agent',
    noAssignments: 'No assignments yet.',
    assignmentsTruncated: 'The retrieval limit was reached. This list may be incomplete.',
    accessTitle: 'AI apps and assignments',
    principalAssignments: 'Assigned users and groups',
    principalAssignmentsHelp:
      'When an agent acts for a person, both the person (directly or through a group) and the agent need an assignment. A user or group assignment alone does not let an agent run the operation, so the agent needs one too. Assignments and revocations take effect immediately.',
    principalAssignmentsTruncated:
      'The retrieval limit was reached, so other assignments may exist. Revocation is unavailable.',
    noPrincipalAssignments: 'No user or group assignments yet. Add one with the form below.',
    principalOperation: 'Operation',
    principalKind: 'Kind',
    principalUser: 'User',
    principalGroup: 'Group',
    principalWagPolicy: 'WAG issuance policy',
    principalWagNoConditions: 'No conditions',
    principalWagPolicyHelp:
      'Assigning to a WAG issuance policy lets the external workloads that match its conditions run the operation without an Agent assignment.',
    principalWagPoliciesUnavailable:
      "Couldn't load WAG issuance policies, so their options and names aren't shown. User and Group assignments are still available.",
    principalName: 'Assign to',
    principalTarget: 'Target range',
    principalTargetService: 'Not limited to targets',
    principalTargetAny: 'All targets',
    principalTargetSpecific: 'Only these targets',
    principalTargetNone: 'No range selected. No target is allowed.',
    principalTargetIDs: 'Target IDs',
    principalTargetIDsHelp: 'One per line. ":" and "#" are not allowed.',
    principalInvalidTargets: 'Some target IDs cannot be used: {targets}',
    principalAssign: 'Assign',
    principalAssigning: 'Assigning…',
    principalAssigned: '"{operation}" has been assigned to {name}.',
    principalAssignFailed: 'The assignment failed. Check the selection and try again.',
    principalAddHeading: 'Add an assignment',
    principalServerDisabled: 'The connection is disabled, so new assignments cannot be added.',
    principalRevoke: 'Revoke',
    principalRevokeTitle: 'Revoke this assignment?',
    principalRevokeDescription:
      'Deletes this assignment of the operation and all of its target ranges. The next decision no longer allows it.',
    principalRevokeConfirm: 'Revoke assignment',
    principalRevoked: '"{operation}" has been revoked from {name}.',
    principalRevokeFailed: 'The revocation failed. Try again.',
    ruleResourceType: 'Kind of target (resource type)',
    ruleRelation: 'Required relation',
    ruleScopes: 'Required scopes',
    ruleScopesEmpty: 'Enter the allowed scopes first.',
    ruleAdd: 'Add tool',
    relationRuleAdd: 'Add relationship rule',
    ruleRemove: 'Remove',
    gatewayRules: 'Gateway rules',
    gatewayRulesHelp:
      'Tools and their change levels are defined here. A change level decides which stages include the tool and which tier scope a call needs. Tools missing from the rules never run.',
    gatewayRulesEmpty:
      'The rules have no tools yet. Enter a tool name, or add one of the tools fetched from the MCP server.',
    gatewayRulesVersion: 'Saved version',
    ruleConstraints: 'Conditions, approval, and limits',
    ruleConstraintsUnreadable:
      'These constraints cannot be shown as fields. Fix them in "Edit conditions and limits as JSON" below.',
    ruleApproval: 'Require human approval for each call',
    ruleDetailTypeHelp:
      'The authorization_details type the token must carry. Required when human approval is required.',
    ruleCondition: 'Condition (CEL expressions)',
    ruleConditionHelp:
      'Expressions read token, now, operation, and attributes and return a boolean. Errors in an expression are shown when you save.',
    ruleDenyWhen: 'Deny when true',
    ruleRequireApprovalWhen: 'Require human approval when true',
    ruleApprovalDetailType: 'Detail type requested for approval',
    ruleLimits: 'Call limits',
    ruleLimitsHelp: 'Without a unit, all calls of this operation share one count.',
    ruleLimitMaxRequests: 'Maximum calls',
    ruleLimitWindowSeconds: 'Window (seconds)',
    ruleLimitBy: 'Count per',
    ruleLimitByAgent: 'Agent',
    ruleLimitByUser: 'User',
    ruleLimitByResource: 'Target',
    ruleLimitAdd: 'Add limit',
    ruleLimitRemove: 'Remove limit',
    accessRulesRowsInvalid: 'Some tool rows need corrections.',
    approvalConditionConflict:
      'Requiring approval for each call cannot be combined with an approval condition. Remove one of them.',
    approvalDetailTypeRequired:
      'Enter the detail type requested for approval when using an approval condition.',
    approvalDetailTypeUnused: 'The detail type is used only with an approval condition.',
    conditionEmpty: 'Enter a deny or approval expression to use a condition.',
    conditionTooLong: 'Enter an expression of 1024 characters or fewer.',
    limitsTooMany: 'Up to 8 limits are allowed.',
    limitRequestsRange: 'Enter a whole number of calls from 1 to 1000000000.',
    limitWindowRange: 'Enter a whole number of seconds from 1 to 2592000 (30 days).',
    limitDuplicate: 'Another limit has the same units and window.',
    accessRulesHelp:
      'Use these to decide operations other than tools by relationships. Write tool rules in the gateway rules.',
    ruleNameInvalid:
      'Start with a lowercase letter and use up to 64 lowercase letters, digits, and underscores.',
    ruleNameReserved: 'IdMagic uses this kind, so it cannot be specified.',
    ruleDuplicate: 'Another rule has the same kind of target and relation.',
    ruleScopesRequired: 'Select at least one required scope.',
    ruleScopeUnregistered: 'Clear the scopes that this connection does not register.',
    stateLabel: 'State',
    accessTokenTTLLabel: 'Access token lifetime (seconds)',
    dpopRequiredLabel: 'DPoP binding',
    dpopRequired: 'Required',
    dpopNotRequired: 'Not required (Bearer)',
    dpopRequiredHelp:
      'Select Not required for gateways that cannot verify DPoP. DPoP proofs then result in Bearer access tokens. mTLS binding and client-required constraints remain enforced. mTLS binding also satisfies Required.',
    accessTokenTTLHelp:
      '60–600 seconds. For resources that enforce token expiration, this bounds the delay before reduced access or suspension takes effect. Changes apply to newly issued tokens.',
    update: 'Update',
    register: 'Register',
    cancel: 'Cancel',
    emptyNotice: 'No MCP resource servers yet.',
    edit: 'Edit',
    delete: 'Delete',
    backToList: 'Back to list',
    editResource: 'Edit {resource}',
    resourceHelp:
      'The URL of the MCP server that AI apps connect to. Issued tokens are bound to it, and it cannot change after registration.',
    selfHostedResourceHelp:
      'The public URL of the gateway that AI apps connect to. Issued tokens are bound to it, and it cannot change after registration.',
    connectionMethod: 'Connection method',
    connectionDirect: 'Direct connection',
    connectionRelay: 'Relay through IdMagic',
    connectionDirectHelp:
      'AI apps connect directly to the MCP server, which verifies IdMagic tokens itself.',
    connectionRelayHelp:
      'AI apps connect to an IdMagic public URL. IdMagic checks rules and assignments, then forwards calls to the upstream.',
    publicPath: 'Public path',
    publicPathHelp: 'Connection URL:',
    publicPathInvalid:
      'Use up to 63 lowercase letters, digits, and hyphens. It cannot start or end with a hyphen.',
    exchangeRelayHelp:
      'The upstream MCP server verifies IdMagic tokens. If the upstream URL is not registered yet, that destination is registered too.',
    connectorLabel: 'External service',
    connectorUnselected: 'Select a service',
    connectorEmpty: 'No external service OAuth settings yet.',
    connectorRegister: 'Register external service',
    connectorLoadFailed: "Couldn't load the external services.",
    upstreamType: 'Upstream type',
    upstreamTypeMcp: 'MCP server',
    restIncomplete:
      'Select at least one operation and enter a tool name, description, and change level for each.',
    advancedSettings: 'Advanced settings',
    gatewayName: 'Gateway',
    selfHostedSetup:
      'To protect the server with a gateway you operate, register it under Gateways.',
    selfHostedSetupLink: 'Open gateways',
    gatewayClientLabel: 'Gateway credentials',
    gatewayClientNew: 'Add new credentials',
    gatewayClientHelp:
      'The gateway uses these to ask IdMagic whether to allow a call and to obtain upstream tokens. New credentials are added and bound when you save. Choose an existing service by name. These are not the credentials of an agent.',
    createdClientPending:
      'The gateway credentials were added ({clientId}), but the gateway is not registered yet. Retrying does not add them again.',
    resultHeading: 'Registered',
    resultIntro:
      'Give these values to where the gateway runs. The client secret is shown only on this screen.',
    resultClientID: 'Gateway client ID',
    resultSecret: 'Client secret',
    resultConfig: 'Gateway configuration file (YAML)',
    resultEdit: 'Continue setup',
    configRulesComment:
      'Write a change level (impact) for each tool. none requires mcp.read, reversible requires mcp.write,\n' +
      'and irreversible or no impact requires mcp.destructive. The assigned stage decides the scopes in tokens.',
    discoverHeading: 'Fetch from the MCP server',
    discoverHelp:
      "Reads the MCP server's Protected Resource Metadata and, if it names IdMagic as an authorization server, fetches tools/list with a token used only for listing. Fetched tools are not stored, and the registration and rules do not change.",
    discoverFetch: 'Fetch from MCP server',
    discoverRunning: 'Fetching…',
    discoverFailed: "Couldn't fetch from the MCP server.",
    discoverRateLimited: 'Too many fetches. Wait a moment and try again.',
    discoverMetadataFound: 'Read the Protected Resource Metadata.',
    discoverMetadataNotFound:
      'No Protected Resource Metadata was found (/.well-known/oauth-protected-resource).',
    discoverMetadataInvalid: 'The Protected Resource Metadata is malformed.',
    discoverMetadataResourceMismatch:
      'The resource in the Protected Resource Metadata does not match this registration.',
    discoverMetadataUnreachable: "Couldn't connect to the MCP server.",
    discoverIssuerNotTrusted:
      'The MCP server does not name IdMagic as an authorization server, so no token was sent.',
    discoverAuthorizationServers: 'Declared authorization servers: {servers}',
    discoverScopeSource: "Source: the MCP server's Protected Resource Metadata",
    discoverAddScope: 'Add to scopes',
    discoverToolsFetched: '{count} tools have been fetched.',
    discoverToolsIncomplete: 'The list is partial: it reached the limit or a later page failed.',
    discoverToolsManagedHelp:
      "Suggested change levels come from the MCP server's annotations, which the server declares itself. Add a tool to the rules, check it, then save.",
    discoverToolsSelfHostedHelp:
      "Suggested change levels come from the MCP server's annotations, which the server declares itself. Check them and write them in the rules of the gateway configuration.",
    discoverSuggestedImpact: 'Suggested change level: {impact}',
    discoverToolInRules: 'In the rules',
    discoverAddTool: 'Add to rules',
    discoverToolsSkipped: 'The tool list was not fetched.',
    discoverToolsUnauthorized: 'The MCP server rejected the listing token (401).',
    discoverToolsForbidden: 'The MCP server did not allow listing tools (403).',
    discoverToolsUnreachable: 'The tools/list request did not reach the MCP server.',
    discoverToolsInvalid: "The tools/list response couldn't be read as a tool list.",
    discoverClientIDHint: 'Ask the MCP server operator to allow listing for this client_id:',
  },
)
