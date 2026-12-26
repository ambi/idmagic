import { defineDictionary } from '../../lib/i18n'

export const adminMcpResourceServerDetailDictionary = defineDictionary(
  {
    pageDescription:
      'ユーザーがエージェントを通してこの MCP サーバーを使うには、ユーザーとエージェントの両方の割り当てが要ります。',
    assignmentsTitle: '使えるユーザーとエージェント',
    backToDetail: 'MCP サーバーの詳細',
    changeAssignments: '割り当てを変更',
    registrationHeading: '登録',
    scopesNone: 'なし',
    listTruncated: '割り当ての取得上限に達したため、ほかの割り当てが存在し得ます。',
    wagNamesUnavailable: 'WAG の発行ポリシーを取得できなかったため、その名前を示せません。',
    backToList: '一覧へ戻る',
    edit: '編集',
    copyConnectionURL: 'URL をコピー',
    disabledNotice:
      'この MCP サーバーは無効です。トークンは発行されず、新しい割り当ても追加できません。',

    connectHeading: '接続の手順',
    connectHelp:
      '使う製品をエージェントとして登録し、「使えるエージェント」に割り当てた後、ユーザーが次のコマンドを実行します。サインインと同意の画面が開きます。ほかの製品には、上の URL を MCP サーバーとして追加します。',

    usersHeading: '使えるユーザー',
    usersHelp:
      'エージェントを通してこの MCP サーバーを使えるユーザーとグループです。ユーザーが使うエージェントも「使えるエージェント」に割り当ててください。割り当てと取り消しは、次に発行するトークンから効きます。',
    usersEmpty: 'まだユーザーを割り当てていません。',
    agentsHeading: '使えるエージェント',
    agentsHelp:
      'この MCP サーバーを呼び出せるエージェントです。ユーザーの代理で動くときは、ユーザーとエージェントの両方の割り当てが要り、両方に含まれるスコープだけを使えます。エージェントが自分の ID で動くときは、エージェントの割り当てだけで使えます。',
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
      'A user can use this MCP server through an agent only when both the user and the agent are assigned.',
    assignmentsTitle: 'Users and agents with access',
    backToDetail: 'MCP server details',
    changeAssignments: 'Change assignments',
    registrationHeading: 'Registration',
    scopesNone: 'None',
    listTruncated: 'The retrieval limit was reached, so other assignments may exist.',
    wagNamesUnavailable: "Couldn't load WAG issuance policies, so their names aren't shown.",
    backToList: 'Back to list',
    edit: 'Edit',
    copyConnectionURL: 'Copy the URL',
    disabledNotice:
      'This MCP server is disabled. No tokens are issued and new assignments cannot be added.',

    connectHeading: 'How to connect',
    connectHelp:
      'Register the product as an agent and assign it under "Agents with access". Each user then runs these commands, which open the sign-in and consent screens. For other products, add the URL above as an MCP server.',

    usersHeading: 'Users with access',
    usersHelp:
      'Users and groups that can use this MCP server through an agent. Also assign the agent they use under "Agents with access". Assignments and revocations take effect with the next issued token.',
    usersEmpty: 'No users are assigned yet.',
    agentsHeading: 'Agents with access',
    agentsHelp:
      'Agents that can call this MCP server. When an agent acts for a user, both the user and the agent need assignments, and only scopes in both apply. An agent acting as itself needs only its own assignment.',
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
