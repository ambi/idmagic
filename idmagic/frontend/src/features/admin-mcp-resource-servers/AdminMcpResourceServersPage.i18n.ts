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
    emptyHelp: '「MCP サーバーを登録」から登録できます。',
    nameLabel: '名前',
    resourceLabel: 'URL',
    resourcePlaceholder: 'https://mcp.example.com',
    resourceHelp:
      'エージェントが接続する URL です。MCP Gateway を通す場合は、MCP Gateway の管理画面で、MCP サーバーの詳細に示される URL を入力します。登録した後は変えられません。',
    stateLabel: '状態',
    statusActive: '有効',
    statusDisabled: '無効',
    scopesLabel: 'スコープ',
    scopesHelp:
      'MCP サーバーの権限の名前を空白で区切って入力します。ユーザーとエージェントに使わせるスコープを、ここから選びます。使わなければ空のままにします。',
    discoverScopes: 'MCP サーバーから取得',
    discoveringScopes: '取得中…',
    scopesDiscovered: 'MCP サーバーが公開しているスコープを加えました。',
    scopesNotDeclared: 'MCP サーバーはスコープを公開していません。必要なら手で入力してください。',
    scopesDiscoveryFailed:
      'MCP サーバーのメタデータを読めませんでした。URL が正しいことと、IdMagic から届くサーバーが動いていることを確かめるか、スコープを手で入力してください。',
    scopeDescriptions: 'スコープの説明',
    scopeDescriptionsHelp:
      'ユーザーがエージェントのアクセスを許可する画面に出ます。何ができるようになるかを書きます。空なら、スコープの名前だけが出ます。',
    scopeDescriptionJa: '日本語の説明',
    scopeDescriptionEn: '英語の説明',
    exchangeSettings: 'MCP Gateway との連携',
    exchangeHelp:
      'MCP Gateway は、MCP サーバーの手前でツールの呼び出しを判定する中継です。その MCP Gateway が、呼び出しごとの人の承認か、中継先に渡すトークンへの交換を行うときだけ入力します。',
    exchangeClientLabel: 'MCP Gateway のクライアント ID',
    exchangeClientHelp:
      'MCP Gateway が IdMagic への認証に使うクライアントです。複数の MCP サーバーで共有できます。',
    downstreamResourceLabel: '交換先の URL',
    downstreamScopesLabel: '交換先のスコープ',
    downstreamHelp:
      '交換で得るトークンの宛先と、載せるスコープです。スコープは空白で区切ります。交換を使わなければ、両方を空のままにします。',
    register: '登録',
    update: '更新',
    cancel: 'キャンセル',
    delete: '削除',
    backToList: '一覧に戻る',
    backToDetail: 'MCP サーバーの詳細',
    editResource: '{resource} の編集',
    deletedNotice: '{resource} を削除しました。',
    saveFailedError: '保存できませんでした。',
    deleteFailedError: '削除できませんでした。',
  },
  {
    pageTitle: 'MCP servers',
    pageDescription:
      'Manage the MCP servers that agents use, and the users and agents that can use them.',
    registerResourceServer: 'Register MCP server',
    selectServer: 'Show details for {name}',
    selectServerNotice: 'Select an MCP server from the list.',
    emptyNotice: 'No MCP servers yet.',
    emptyHelp: 'Choose Register MCP server.',
    nameLabel: 'Name',
    resourceLabel: 'URL',
    resourcePlaceholder: 'https://mcp.example.com',
    resourceHelp:
      'The URL that agents connect to. If calls go through an MCP Gateway, enter the MCP server URL shown for the MCP server on its administration screen. It cannot change after registration.',
    stateLabel: 'Status',
    statusActive: 'Active',
    statusDisabled: 'Disabled',
    scopesLabel: 'Scopes',
    scopesHelp:
      'Names of the permissions of the MCP server, separated by spaces. You choose from these when you assign users and agents. Leave it empty if the server has none.',
    discoverScopes: 'Get from the MCP server',
    discoveringScopes: 'Getting…',
    scopesDiscovered: 'Added the scopes that the MCP server publishes.',
    scopesNotDeclared: 'The MCP server does not publish any scopes. Enter them if you need them.',
    scopesDiscoveryFailed:
      "Couldn't read the metadata of the MCP server. Check that the URL is correct and that the server is running where IdMagic can reach it, or enter the scopes yourself.",
    scopeDescriptions: 'Scope descriptions',
    scopeDescriptionsHelp:
      'Shown when a user is asked to allow an agent. Say what the scope lets the agent do. If empty, only the scope name is shown.',
    scopeDescriptionJa: 'Japanese description',
    scopeDescriptionEn: 'English description',
    exchangeSettings: 'MCP Gateway integration',
    exchangeHelp:
      'An MCP Gateway sits in front of an MCP server and decides on each tool call. Fill these in only when your gateway asks a person to approve calls or exchanges tokens for the server behind it.',
    exchangeClientLabel: 'MCP Gateway client ID',
    exchangeClientHelp:
      'The client that the MCP Gateway authenticates to IdMagic with. Several MCP servers can share it.',
    downstreamResourceLabel: 'Exchange destination URL',
    downstreamScopesLabel: 'Exchange destination scopes',
    downstreamHelp:
      'The destination and the scopes of exchanged tokens. Separate scopes with spaces. Leave both empty if you do not use token exchange.',
    register: 'Register',
    update: 'Update',
    cancel: 'Cancel',
    delete: 'Delete',
    backToList: 'Back to list',
    backToDetail: 'MCP server details',
    editResource: 'Edit {resource}',
    deletedNotice: '{resource} has been deleted.',
    saveFailedError: "Couldn't save.",
    deleteFailedError: "Couldn't delete.",
  },
)
