import { defineDictionary } from '../../lib/i18n'

// stageAssignmentsDictionary は、MCP サーバーの割当を変える操作の文言である。
// MCP サーバーの画面とエージェントの画面で同じ操作を同じ言葉にする。
export const stageAssignmentsDictionary = defineDictionary(
  {
    stage: '段階',
    stageUseRead: '読み取りだけ',
    stageUseReversible: '取り消せる変更まで',
    stageUseAll: 'すべて',
    truncated:
      '割り当ての取得上限に達したため、ほかの割り当てが存在し得ます。段階の変更と取り消しはできません。',
    change: '変更',
    revoke: '取り消す',
    revokeTitle: 'この割り当てを取り消しますか？',
    revokeDescription: 'すべての段階の割り当てを消します。次の判定から許可しません。',
    revokeConfirm: '割り当てを取り消す',
    revokeFailed: '割り当てを取り消せませんでした。',
    revoked: '{name} の割り当てを取り消しました。',
    add: '割り当てる',
    adding: '割り当て中…',
    assigned: '{name} に「{stage}」を割り当てました。',
    stageChanged: '{name} の段階を「{stage}」にしました。',
    assignFailed: '割り当てられませんでした。選択を確かめてもう一度試してください。',
  },
  {
    stage: 'Stage',
    stageUseRead: 'Read only',
    stageUseReversible: 'Up to reversible changes',
    stageUseAll: 'All',
    truncated:
      'The retrieval limit was reached, so other assignments may exist. Changing stages and revoking are unavailable.',
    change: 'Change',
    revoke: 'Revoke',
    revokeTitle: 'Revoke this assignment?',
    revokeDescription:
      'Deletes the assignment of every stage. The next decision no longer allows it.',
    revokeConfirm: 'Revoke assignment',
    revokeFailed: "Couldn't revoke the assignment.",
    revoked: 'Revoked the assignment of {name}.',
    add: 'Assign',
    adding: 'Assigning…',
    assigned: 'Assigned "{stage}" to {name}.',
    stageChanged: 'Changed the stage of {name} to "{stage}".',
    assignFailed: "Couldn't assign. Check the selection and try again.",
  },
)

export type StageAssignmentsDictionary = (typeof stageAssignmentsDictionary)['ja']
