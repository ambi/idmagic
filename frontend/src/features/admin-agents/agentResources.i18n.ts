import { defineDictionary } from '../../lib/i18n'

export const agentResourcesDictionary = defineDictionary(
  {
    title: 'MCP サーバーの割り当て',
    server: 'MCP サーバー',
    help: 'このエージェントが使える MCP サーバーです。ユーザーの代理で使うには、使うユーザーにも同じ MCP サーバーの割り当てが要ります。エージェントのグループを通した割り当てはここに出ません。MCP サーバーの画面で確かめてください。',
    noAccess: 'まだ MCP サーバーを割り当てていません。',
    addHeading: 'MCP サーバーを追加',
    back: 'エージェントの詳細',
    setup: 'MCP サーバーの一覧',
    disabled: '無効',
    connectHeading: '{client} に追加する',
    connectHelp: 'ユーザーが次のコマンドを実行します。サインインと同意の画面が開きます。',
    ceiling:
      'スコープは認証上限です。ここで業務権限を付与する必要はありません。使える MCP サーバーは「MCP サーバーの割り当て」で決めます。',
    ceilingAdvanced: '認証上限を個別に制限する',
  },
  {
    title: 'MCP server assignments',
    server: 'MCP server',
    help: 'The MCP servers this agent can use. When it acts for a user, the user also needs an assignment to the same MCP server. Assignments through agent groups are not listed here; check them on the MCP server page.',
    noAccess: 'No MCP servers are assigned yet.',
    addHeading: 'Add an MCP server',
    back: 'Agent details',
    setup: 'MCP servers',
    disabled: 'Disabled',
    connectHeading: 'Add to {client}',
    connectHelp: 'Each user runs these commands, which open the sign-in and consent screens.',
    ceiling:
      'Scopes are an authentication ceiling. You do not grant business permissions here. Decide the MCP servers it can use under MCP server assignments.',
    ceilingAdvanced: 'Restrict the authentication ceiling',
  },
)
