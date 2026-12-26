import { defineDictionary } from '../../lib/i18n'

export const requiredPasswordChangePageDictionary = defineDictionary(
  {
    eyebrow: 'アカウントセキュリティ',
    title: 'パスワードを変更してください',
    description: 'サインインを続けるには、新しいパスワードを設定する必要があります。',
    submit: '変更して続ける',
    failed: 'パスワードを変更できませんでした。',
    forgot: '現在のパスワードがわからない場合',
    hint: '直近に使ったパスワードは再利用できません。',
  },
  {
    eyebrow: 'Account security',
    title: 'Change your password',
    description: 'You need to set a new password before you can continue signing in.',
    submit: 'Change and continue',
    failed: "Couldn't change the password.",
    forgot: "Don't know your current password?",
    hint: 'Recently used passwords cannot be reused.',
  },
)
