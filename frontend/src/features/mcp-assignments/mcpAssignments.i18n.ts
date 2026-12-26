import { defineDictionary } from '../../lib/i18n'

// mcpAssignmentsDictionary は、MCP サーバーの割当を変える操作の文言である。
// MCP サーバーの画面とエージェントの画面で同じ操作を同じ言葉にする。
export const mcpAssignmentsDictionary = defineDictionary(
  {
    range: '範囲',
    rangeAll: 'すべて',
    rangeSelected: '選んだスコープ',
    rangeRequired: 'スコープを一つ以上選んでください。',
    unregistered: '登録にないスコープ（トークンに載りません）：{scopes}',
    truncated:
      '割り当ての取得上限に達したため、ほかの割り当てが存在し得ます。範囲の変更と取り消しはできません。',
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
    changed: '{name} の範囲を変えました。',
    assignFailed: '割り当てられませんでした。選択を確かめてもう一度試してください。',
  },
  {
    range: 'Access',
    rangeAll: 'All',
    rangeSelected: 'Selected scopes',
    rangeRequired: 'Select at least one scope.',
    unregistered: 'Scopes not registered (never in tokens): {scopes}',
    truncated:
      'The retrieval limit was reached, so other assignments may exist. Changing access and revoking are unavailable.',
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
    changed: 'Changed the access of {name}.',
    assignFailed: "Couldn't assign. Check the selection and try again.",
  },
)
