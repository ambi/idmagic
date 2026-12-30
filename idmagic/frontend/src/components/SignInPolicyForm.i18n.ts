import { defineDictionary } from '../lib/i18n'

// テナントのデフォルトと、それを上書きするサインインポリシーに共通する、編集欄と要約の文言である。
export const signInPolicyFormDictionary = defineDictionary(
  {
    strengthPasswordLabel: 'パスワードのみ',
    strengthMfaLabel: 'MFA 必須',
    noAdditionalRequirementsNotice: '追加要件なし',
    reauthSuffix: '再認証まで {seconds} 秒',
    allowedNetworkPrefix: '許可ネットワーク {cidrs}',
    requiredAuthnStrengthFieldLabel: '要求する認証強度',
    mfaStepUpHelp:
      '「MFA 必須」の場合、単要素セッションはサインイン時に再認証（step-up）へ誘導されます。',
    enforcementStartLabel: 'MFA 強制開始日時',
    gracePeriodLabel: '登録承認を利用できる期間（秒）',
    gracePeriodHelp:
      '強制開始後に、管理者発行の単発登録承認を利用できる期間です。自由登録は許可されません。',
    allowAdminBypassLabel: '管理者が発行した単発の MFA 登録承認を許可する',
    reauthSecondsFieldLabel: '再認証を求めるまでの時間（秒）',
    reauthSecondsPlaceholder: '例：3600',
    reauthSecondsHelp: 'この秒数を超えた認証は再認証（再ログイン）を求めます。空欄なら無期限です。',
    allowedNetworksCidrFieldLabel: '許可するネットワーク（CIDR）',
    allowedNetworksHelp:
      '1 行に 1 つの CIDR を入力します。指定するとリスト外の IP からのサインインは拒否されます。空欄なら制限しません。',
    saving: '保存中…',
    save: '保存',
    cancel: 'キャンセル',
  },
  {
    strengthPasswordLabel: 'Password only',
    strengthMfaLabel: 'MFA required',
    noAdditionalRequirementsNotice: 'No additional requirements',
    reauthSuffix: 'Re-authenticate after {seconds}s',
    allowedNetworkPrefix: 'Allowed network {cidrs}',
    requiredAuthnStrengthFieldLabel: 'Required authentication strength',
    mfaStepUpHelp:
      'When "MFA required" is set, single-factor sessions are prompted to re-authenticate (step-up) at sign-in.',
    enforcementStartLabel: 'MFA enforcement start',
    gracePeriodLabel: 'Enrollment approval window (seconds)',
    gracePeriodHelp:
      'After enforcement starts, this is the period when a one-time administrator approval may be used. Open enrollment is never allowed.',
    allowAdminBypassLabel: 'Allow one-time MFA enrollment approvals issued by administrators',
    reauthSecondsFieldLabel: 'Time before re-authentication is required (seconds)',
    reauthSecondsPlaceholder: 'e.g., 3600',
    reauthSecondsHelp:
      'Authentications older than this many seconds require re-authentication (sign in again). Leave blank for no limit.',
    allowedNetworksCidrFieldLabel: 'Allowed networks (CIDR)',
    allowedNetworksHelp:
      'Enter one CIDR per line. When set, sign-ins from IPs outside the list are denied. Leave blank for no restriction.',
    saving: 'Saving…',
    save: 'Save',
    cancel: 'Cancel',
  },
)

export type SignInPolicyFormDictionary = (typeof signInPolicyFormDictionary)['ja']
