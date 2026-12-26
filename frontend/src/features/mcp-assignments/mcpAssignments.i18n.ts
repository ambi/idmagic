import { defineDictionary } from '../../lib/i18n'

// mcpAssignmentsDictionary は、MCP サーバーの割当を示し、変える操作の文言である。
// MCP サーバーの画面とエージェントの画面で同じ操作を同じ言葉にする。
export const mcpAssignmentsDictionary = defineDictionary(
  {
    scopes: '使えるスコープ',
    scopeRequired: 'スコープを一つ以上選んでください。',
    includesLaterScopes: '後で登録するスコープも使えます。',
    noScopes: 'スコープのない MCP サーバーです。',
    unregistered: '登録にないスコープ（トークンに載りません）：{scopes}',
    truncated:
      '割り当ての取得上限に達したため、ほかの割り当てが存在し得ます。スコープの変更と取り消しはできません。',
    change: '変更',
    revoke: '取り消す',
    revokeTitle: 'この割り当てを取り消しますか？',
    revokeDescription: '次に発行するトークンから使えなくなります。',
    revokeConfirm: '割り当てを取り消す',
    revokeFailed: '割り当てを取り消せませんでした。',
    revoked: '{name} の割り当てを取り消しました。',
    add: '割り当てる',
    adding: '割り当て中…',
    assigned: '{name} を割り当てました。',
    changed: '{name} が使えるスコープを変えました。',
    assignFailed: '割り当てられませんでした。選択を確かめてもう一度試してください。',
    copyCommand: '{client} に {server} を追加するコマンドをコピー',
  },
  {
    scopes: 'Allowed scopes',
    scopeRequired: 'Select at least one scope.',
    includesLaterScopes: 'Scopes registered later are also allowed.',
    noScopes: 'This MCP server has no scopes.',
    unregistered: 'Scopes not registered (never in tokens): {scopes}',
    truncated:
      'The retrieval limit was reached, so other assignments may exist. Changing scopes and revoking are unavailable.',
    change: 'Change',
    revoke: 'Revoke',
    revokeTitle: 'Revoke this assignment?',
    revokeDescription: 'Access ends with the next issued token.',
    revokeConfirm: 'Revoke assignment',
    revokeFailed: "Couldn't revoke the assignment.",
    revoked: 'Revoked the assignment of {name}.',
    add: 'Assign',
    adding: 'Assigning…',
    assigned: 'Assigned {name}.',
    changed: 'Changed the allowed scopes of {name}.',
    assignFailed: "Couldn't assign. Check the selection and try again.",
    copyCommand: 'Copy the command that adds {server} to {client}',
  },
)
