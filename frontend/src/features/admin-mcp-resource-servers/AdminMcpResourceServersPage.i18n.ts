import { defineDictionary } from '../../lib/i18n'

export const adminMcpResourceServersDictionary = defineDictionary(
  {
    pageTitle: 'MCP サーバー',
    pageDescription:
      'エージェントが使う MCP サーバーと、それを使えるユーザーとエージェントを管理します。',
    registerResourceServer: 'MCP サーバーを登録',
    selectServer: '{name} の詳細を表示',
    selectServerNotice: '一覧から MCP サーバーを選んでください。',
    emptyNotice: 'MCP サーバーはまだありません。',
    emptyHelp: '「MCP サーバーを登録」から、名前と URL だけで登録できます。',
    gatewayConsoleHelp:
      'IdMagic に MCP サーバーへの呼び出しを中継させる場合だけ使います。ほかのゲートウェイ製品を使う場合は不要です。',
    gatewayConsoleLink: 'ゲートウェイ コンソールを開く',
    nameLabel: '名前',
    resourceLabel: 'URL',
    resourcePlaceholder: 'https://mcp.example.com',
    resourceHelp:
      'エージェントが接続する URL です。ゲートウェイを通す場合は、ゲートウェイの公開 URL を入力します。登録した後は変えられません。',
    stateLabel: '状態',
    statusActive: '有効',
    statusDisabled: '無効',
    advancedSettings: '詳細設定',
    scopesLabel: 'MCP サーバー自身が検査するスコープ',
    scopesHelp: 'MCP サーバーが独自のスコープをトークンに求める場合だけ、空白区切りで入力します。',
    scopesTierReserved:
      'mcp.read、mcp.write、mcp.destructive は割り当てから自動で付くため、入力できません。',
    relayedEditHelp:
      'この MCP サーバーは IdMagic が中継しています。名前と中継の設定は、ゲートウェイ コンソールで変えます。',
    register: '登録',
    update: '更新',
    cancel: 'キャンセル',
    edit: '編集',
    delete: '削除',
    backToList: '一覧に戻る',
    editResource: '{resource} の編集',
    deletedNotice: '{resource} を削除しました。',
    saveFailedError: '保存できませんでした。',
    deleteFailedError: '削除できませんでした。',
    gatewayInUse: 'ゲートウェイで使っているため、先にゲートウェイ コンソールで外してください。',
    accessTitle: '使えるユーザーとエージェント',
    copy: 'コピー：{label}',
    connectionGuide: '使い始めるまで',
    publicURL: 'エージェントが接続する URL',
    connectionPublish: '使えるユーザーとエージェントを割り当てます：',
    connectionAggregation:
      'この集約と、集約に含めた MCP サーバーの両方に、使えるユーザーとエージェントを割り当てます：',
    connectionTools: 'ゲートウェイの規則に、公開するツールと変更度を書きます。',
    connectionVault: 'ユーザー本人が、外部サービスのアカウントを連携します：',
    connectionServices: '外部サービスとの接続',
    connectionAuthorize: 'ユーザーがエージェントにこの URL を追加し、サインインして許可します。',
    connectionConditions: '対応する機能と制限',
    connectorLabel: '外部サービスの ID',
    connectionProtocol:
      'MCP 2026-07-28 の stateless HTTP に対応した エージェントで使えます。提供する操作は tools/list と tools/call です。',
    connectionUnsupported:
      '2025 版の MCP、legacy SSE、prompts、resources、MCP Apps には対応していません。',
    connectionCredentials: 'ゲートウェイの資格情報は エージェントへ配らないでください。',
    selfHostedConnectionURL: 'ゲートウェイをこの URL で公開します。',
    selfHostedConnectionModes:
      'MCP 2026-07-28 の stateless HTTP に対応した エージェントで使えます。使えるツールだけを一覧に出すことと、人の承認の画面へ導くことは、proxy のモードでだけ働きます。envoy_ext_authz のモードではどちらも働きません。',
    openInGateway: 'ゲートウェイ コンソールで開く',
  },
  {
    pageTitle: 'MCP servers',
    pageDescription:
      'Manage the MCP servers that agents use, and the users and agents that can use them.',
    registerResourceServer: 'Register MCP server',
    selectServer: 'Show details for {name}',
    selectServerNotice: 'Select an MCP server from the list.',
    emptyNotice: 'No MCP servers yet.',
    emptyHelp: 'Choose Register MCP server. You only need a name and a URL.',
    gatewayConsoleHelp:
      'Use it only when IdMagic relays calls to your MCP servers. You do not need it with another gateway product.',
    gatewayConsoleLink: 'Open the gateway console',
    nameLabel: 'Name',
    resourceLabel: 'URL',
    resourcePlaceholder: 'https://mcp.example.com',
    resourceHelp:
      'The URL that agents connect to. If calls go through a gateway, enter the public URL of the gateway. It cannot change after registration.',
    stateLabel: 'Status',
    statusActive: 'Active',
    statusDisabled: 'Disabled',
    advancedSettings: 'Advanced settings',
    scopesLabel: 'Scopes that the MCP server checks itself',
    scopesHelp:
      'Enter space-separated scopes only if the MCP server requires its own scopes in tokens.',
    scopesTierReserved:
      'mcp.read, mcp.write, and mcp.destructive are added from assignments and cannot be entered.',
    relayedEditHelp:
      'IdMagic relays this MCP server. Change its name and relay settings in the gateway console.',
    register: 'Register',
    update: 'Update',
    cancel: 'Cancel',
    edit: 'Edit',
    delete: 'Delete',
    backToList: 'Back to list',
    editResource: 'Edit {resource}',
    deletedNotice: '{resource} has been deleted.',
    saveFailedError: "Couldn't save.",
    deleteFailedError: "Couldn't delete.",
    gatewayInUse: 'A gateway uses this server. Remove it in the gateway console first.',
    accessTitle: 'Users and agents with access',
    copy: 'Copy: {label}',
    connectionGuide: 'Getting started',
    publicURL: 'URL that agents connect to',
    connectionPublish: 'Assign the users and agents that can use this server:',
    connectionAggregation:
      'Assign the users and agents that can use it, both for this aggregation and for each MCP server in it:',
    connectionTools: 'List the tools to publish and their change levels in the gateway rules.',
    connectionVault: 'Each user links their own account at the external service:',
    connectionServices: 'External service connections',
    connectionAuthorize: 'Users add this URL to their agent, sign in, and allow access.',
    connectionConditions: 'Supported features and limits',
    connectorLabel: 'External service ID',
    connectionProtocol:
      'Works with agents that support stateless HTTP of MCP 2026-07-28. It provides tools/list and tools/call.',
    connectionUnsupported:
      'MCP 2025 versions, legacy SSE, prompts, resources, and MCP Apps are not supported.',
    connectionCredentials: 'Do not distribute the gateway credentials to agents.',
    selfHostedConnectionURL: 'Publish the gateway at this URL.',
    selfHostedConnectionModes:
      'Works with agents that support stateless HTTP of MCP 2026-07-28. Listing only the tools a user can use and leading users to human approval work only in proxy mode, not in envoy_ext_authz mode.',
    openInGateway: 'Open in the gateway console',
  },
)
