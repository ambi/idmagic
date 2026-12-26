import { defineDictionary } from '../../lib/i18n'

export const adminMcpResourceServerDetailDictionary = defineDictionary(
  {
    pageDescription:
      'この MCP サーバーを使えるユーザーとエージェントを決めます。ユーザーがエージェントを通して使うには、両方の割り当てが要ります。',
    backToList: '一覧へ戻る',
    edit: '登録を編集',
    openInGateway: 'ゲートウェイ コンソールで開く',
    connectionURL: 'URL',
    copyConnectionURL: 'URL をコピー',
    disabledNotice:
      'この MCP サーバーは無効です。トークンは発行されず、新しい割り当ても追加できません。',

    stagesHeading: '段階が含むツール',
    stagesHelp:
      '段階は累積です。広い段階は狭い段階のツールをすべて含みます。段階はトークンの段階のスコープとして載り、ゲートウェイは規則の変更度とスコープでツールを判定します。変更度のないツールは「すべて」にだけ含まれます。',
    stagesSelfHosted:
      '自分で運用するゲートウェイのツールと変更度はゲートウェイの設定の rules にあります。IdMagic はツールの一覧を持ちません。',
    stagesExternal: '利用できるツールは MCP サーバーと現在の権限によって決まります。',
    stageChangesRead: '変更しないツール',
    stageChangesReversible: '変更しないツールと、取り消せる変更のツール',
    stageChangesAll: 'すべてのツール（取り消せない変更と、変更度のないツールを含む）',
    stageNoTools: '含むツールはありません。',
    stageUnclassified: '（変更度が未登録）',

    claudeCodeHeading: 'Claude Code から使う',
    claudeCodeHelp:
      'Claude Code をエージェントとして登録し、「使えるエージェント」に割り当てた後、ユーザーがこのコマンドを実行します。初回の接続でサインインと同意の画面が開きます。',
    copyCommand: 'コマンドをコピー',

    usersHeading: '使えるユーザー',
    usersHelp:
      'エージェントを通してこの MCP サーバーを使えるユーザーとグループです。ユーザーが使うエージェントも「使えるエージェント」に割り当ててください。割り当てと取り消しはすぐに効きます。',
    usersEmpty: 'まだユーザーを割り当てていません。',
    agentsHeading: '使えるエージェント',
    agentsHelp:
      'この MCP サーバーを呼び出せるエージェントです。ユーザーの代理で動くときは、ユーザーとエージェントの両方の割り当てが要り、狭い方の段階が効きます。エージェントが自分の ID で動くときは、エージェントの割り当てだけで使えます。',
    agentsEmpty: 'まだエージェントを割り当てていません。',
    subjectKind: '種類',
    subjectName: '名前',
    kindUser: 'ユーザー',
    kindUserGroup: 'グループ',
    kindAgent: 'エージェント',
    kindAgentGroup: 'エージェントのグループ',
    kindWagPolicy: 'WAG の発行ポリシー',
    wagNoConditions: '条件なし',
    wagUnavailable:
      'WAG の発行ポリシーを取得できなかったため、その選択肢と名前を示せません。ほかの種類の割り当ては操作できます。',
    addUserHeading: 'ユーザーかグループを追加',
    addAgentHeading: 'エージェントを追加',
  },
  {
    pageDescription:
      'Decide which users and agents can use this MCP server. A user going through an agent needs assignments for both.',
    backToList: 'Back to list',
    edit: 'Edit registration',
    openInGateway: 'Open in the gateway console',
    connectionURL: 'URL',
    copyConnectionURL: 'Copy the URL',
    disabledNotice:
      'This MCP server is disabled. No tokens are issued and new assignments cannot be added.',

    stagesHeading: 'Tools in each stage',
    stagesHelp:
      'Stages are cumulative: a wider stage includes every tool of the narrower ones. A stage is carried in tokens as tier scopes, and the gateway decides each tool from its rule\'s change level and those scopes. Tools without a change level are only in "All".',
    stagesSelfHosted:
      'For a self-hosted gateway, tools and their change levels are in the rules of the gateway configuration. IdMagic keeps no list of tools.',
    stagesExternal: 'Available tools depend on the MCP server and current permissions.',
    stageChangesRead: 'Tools that change nothing',
    stageChangesReversible: 'Tools that change nothing or make reversible changes',
    stageChangesAll: 'All tools, including irreversible ones and tools without a change level',
    stageNoTools: 'No tools.',
    stageUnclassified: '(no change level)',

    claudeCodeHeading: 'Use it from Claude Code',
    claudeCodeHelp:
      'Register Claude Code as an agent and assign it under "Agents with access". Each user then runs this command. The first connection opens the sign-in and consent screens.',
    copyCommand: 'Copy the command',

    usersHeading: 'Users with access',
    usersHelp:
      'Users and groups that can use this MCP server through an agent. Also assign the agent they use under "Agents with access". Assignments and revocations take effect immediately.',
    usersEmpty: 'No users are assigned yet.',
    agentsHeading: 'Agents with access',
    agentsHelp:
      'Agents that can call this MCP server. When an agent acts for a user, both the user and the agent need assignments, and the narrower stage applies. An agent acting as itself needs only its own assignment.',
    agentsEmpty: 'No agents are assigned yet.',
    subjectKind: 'Kind',
    subjectName: 'Name',
    kindUser: 'User',
    kindUserGroup: 'Group',
    kindAgent: 'Agent',
    kindAgentGroup: 'Agent group',
    kindWagPolicy: 'WAG issuance policy',
    wagNoConditions: 'No conditions',
    wagUnavailable:
      "Couldn't load WAG issuance policies, so their options and names aren't shown. Other kinds of assignments are still available.",
    addUserHeading: 'Add a user or group',
    addAgentHeading: 'Add an agent',
  },
)
