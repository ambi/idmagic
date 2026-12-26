import { defineDictionary } from '../../lib/i18n'

export const userRiskDictionary = defineDictionary(
  {
    heading: 'ユーザーのリスク',
    levelNone: 'リスクなし',
    levelLow: '低',
    levelMedium: '中',
    levelHigh: '高',
    reasonLeakedCredentials: '漏洩したパスワードでのサインイン',
    reasonAdminConfirmedCompromised: '管理者による侵害の確認',
    updatedAt: '更新日時',
    remediationHelp:
      '第二要素の後のパスワードの変更か、メールでの再設定で解消します。サインインへの影響は、サインインポリシーの規則で決まります。',
    clear: 'リスクを解除',
    clearDescription:
      'パスワードが漏洩しておらず、アカウントが侵害されていないことを確認できたときだけ解除してください。解除すると、このリスクを理由にしたブロックやパスワードの変更の要求がなくなります。パスワードは変わりません。',
    cleared: 'ユーザーのリスクを解除しました。',
    clearFailed: 'ユーザーのリスクを解除できませんでした。',
  },
  {
    heading: 'User risk',
    levelNone: 'No risk',
    levelLow: 'Low',
    levelMedium: 'Medium',
    levelHigh: 'High',
    reasonLeakedCredentials: 'Sign-in with a leaked password',
    reasonAdminConfirmedCompromised: 'Compromise confirmed by an administrator',
    updatedAt: 'Updated',
    remediationHelp:
      'Changing the password after a second factor or resetting it by email clears the risk. The sign-in policy rules decide how it affects sign-ins.',
    clear: 'Clear risk',
    clearDescription:
      'Clear the risk only after you have verified that the password has not leaked and the account is not compromised. The user is then no longer blocked or asked to change the password because of this risk. The password does not change.',
    cleared: 'The user risk has been cleared.',
    clearFailed: "Couldn't clear the user risk.",
  },
)
