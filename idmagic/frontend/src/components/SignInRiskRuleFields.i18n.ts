import { defineDictionary } from '../lib/i18n'

export const signInRiskRuleDictionary = defineDictionary(
  {
    actionLabel: 'リスクの高いサインインへの対応',
    actionOff: '何もしない',
    actionMfa: '第二要素を求める',
    actionPasswordChange: '第二要素の後にパスワードの変更を求める',
    actionBlock: 'ブロックする',
    minimumLabel: '対象にするサインインのリスク',
    levelLow: '低以上',
    levelMedium: '中以上',
    levelHigh: '高のみ',
    help: '見慣れない端末やネットワーク、直前のパスワードの失敗の多発からリスクを判定します。第二要素を求める場合、信頼済みデバイスでは代えられず、第二要素を登録していないユーザーは拒否されます。',
    userActionLabel: 'リスクの高いユーザーへの対応',
    userMinimumLabel: '対象にするユーザーのリスク',
    userHelp:
      '漏洩したパスワードでのサインインと、管理者による侵害の確認で、ユーザーのリスクが高になります。リスクは、第二要素の後のパスワードの変更、メールでの再設定、管理者の解除のいずれかまで残ります。パスワードの変更を求める場合、第二要素を登録していないユーザーは拒否され、メールで再設定する必要があります。',
    preservedNotice:
      'この画面で編集できない規則が {count} 件あります。保存しても、その規則は変わりません。',
    summary: '{conditions}：{action}',
    summaryAnd: 'かつ',
    summarySignInRisk: 'サインインのリスク {level}',
    summaryUserRisk: 'ユーザーのリスク {level}',
  },
  {
    actionLabel: 'Response to risky sign-ins',
    actionOff: 'Do nothing',
    actionMfa: 'Require a second factor',
    actionPasswordChange: 'Require a password change after a second factor',
    actionBlock: 'Block',
    minimumLabel: 'Sign-in risk to act on',
    levelLow: 'Low and above',
    levelMedium: 'Medium and above',
    levelHigh: 'High only',
    help: 'Risk is judged from unfamiliar devices and networks and from bursts of recent password failures. When a second factor is required, a trusted device does not count, and users without a second factor are refused.',
    userActionLabel: 'Response to risky users',
    userMinimumLabel: 'User risk to act on',
    userHelp:
      'A user becomes high risk after signing in with a leaked password or when an administrator confirms a compromise. The risk stays until the user changes the password after a second factor, resets it by email, or an administrator clears it. When a password change is required, users without a second factor are refused and must reset the password by email.',
    preservedNotice:
      'This form cannot edit {count} of the rules. Saving keeps those rules unchanged.',
    summary: '{conditions}: {action}',
    summaryAnd: ' and ',
    summarySignInRisk: 'Sign-in risk {level}',
    summaryUserRisk: 'User risk {level}',
  },
)

export type SignInRiskRuleDictionary = (typeof signInRiskRuleDictionary)['ja']
