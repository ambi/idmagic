import { defineDictionary } from '../../lib/i18n'

export const changePasswordDictionary = defineDictionary(
  {
    backAdmin: '管理コンソールへ戻る',
    backProfile: 'プロフィールへ戻る',
    eyebrow: 'アカウントセキュリティ',
    title: 'パスワードの変更',
    description: '{name} の現在のパスワードと新しいパスワードを入力してください。',
    descriptionAnonymous: '現在のパスワードと新しいパスワードを入力してください。',
    updated: 'パスワードを更新しました',
    updatedDescription: '次回のログインから新しいパスワードを使用してください。',
    failed: '変更できません',
    submit: 'パスワードを変更',
    hint: '直近に使ったパスワードは再利用できません。共有端末では変更後に必ずログアウトしてください。',
  },
  {
    backAdmin: 'Back to admin console',
    backProfile: 'Back to profile',
    eyebrow: 'Account security',
    title: 'Change password',
    description: 'Enter the current and new password for {name}.',
    descriptionAnonymous: 'Enter your current and new password.',
    updated: 'Password updated',
    updatedDescription: 'Use your new password the next time you sign in.',
    failed: "Couldn't change password",
    submit: 'Change password',
    hint: 'Recently used passwords cannot be reused. Always sign out after changing your password on a shared device.',
  },
)
