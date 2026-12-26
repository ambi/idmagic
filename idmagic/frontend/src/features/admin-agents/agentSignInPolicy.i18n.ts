import { defineDictionary } from '../../lib/i18n'

// agentSignInPolicyDictionary は Agent のサインインポリシーの上書きの文言である（REQ-IDMANAGEMENT-121）。
export const agentSignInPolicyDictionary = defineDictionary(
  {
    heading: 'サインインポリシー',
    help: 'ユーザーがこのエージェントを使うためにサインインするときの条件です。',
    effective: '適用される条件',
    sourceDefault: 'テナントのデフォルトを使っています。',
    sourceOverride: 'このエージェントの上書きを使っています。',
    tenantDefault: 'テナントのデフォルト',
    weaker: 'この上書きは、テナントのデフォルトより弱い条件です。',
    override: '上書きする',
    edit: '上書きを編集',
    reset: 'テナントのデフォルトに戻す',
    resetTitle: 'テナントのデフォルトに戻しますか？',
    resetDescription:
      'このエージェントの上書きを消します。次のサインインからテナントのデフォルトを使います。',
    saved: 'サインインポリシーを保存しました。',
    saveFailed: 'サインインポリシーを保存できませんでした。',
  },
  {
    heading: 'Sign-in policy',
    help: 'What users must satisfy when they sign in to use this agent.',
    effective: 'Requirements in effect',
    sourceDefault: 'This agent uses the tenant default.',
    sourceOverride: 'This agent uses its own override.',
    tenantDefault: 'Tenant default',
    weaker: 'This override is weaker than the tenant default.',
    override: 'Override',
    edit: 'Edit override',
    reset: 'Use the tenant default',
    resetTitle: 'Go back to the tenant default?',
    resetDescription:
      'Deletes the override of this agent. The tenant default applies from the next sign-in.',
    saved: 'Saved the sign-in policy.',
    saveFailed: "Couldn't save the sign-in policy.",
  },
)
