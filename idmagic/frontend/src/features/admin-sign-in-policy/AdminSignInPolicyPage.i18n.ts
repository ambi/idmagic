import { defineDictionary } from '../../lib/i18n'

export const adminSignInPolicyDictionary = defineDictionary(
  {
    pageTitle: 'サインインポリシー',
    pageDescription:
      '全アプリ共通のデフォルトポリシーと、アプリごとの実効ポリシーを一元的に管理します。',
    defaultPolicyHeading: 'デフォルトサインインポリシー',
    defaultPolicyDescription:
      '独自ポリシーを設定していない全アプリケーションに適用される baseline です。各アプリはこれを上書きできます。',
    edit: '編集',
    requiredAuthnStrengthFieldLabel: '要求する認証強度',
    reauthTimeFieldLabel: '再認証を求めるまでの時間',
    reauthSecondsValue: '{seconds} 秒',
    unlimitedNoReauthNotice: '無期限（再認証を求めない）',
    allowedNetworksFieldLabel: '許可するネットワーク',
    riskRulesFieldLabel: 'リスクへの対応',
    noRestrictionNotice: '制限なし',
    unenrolledWarning:
      'MFA 未登録の有効なユーザーが {count} 人います。強制開始前に登録または管理者承認を準備してください。',
    defaultPolicyUpdateFailedError: 'デフォルトサインインポリシーを更新できませんでした。',
    applicationPolicyHeading: 'アプリケーション別ポリシー',
    applicationPolicyDescription:
      'アプリ独自のポリシーはデフォルトを上書きします。「最終的に適用されるポリシー」で実効値を確認でき、個別設定はアプリ編集画面から変更できます。',
    noAppsNotice: 'サインインポリシーの対象のアプリケーションはありません。',
    tableHeaderApplication: 'アプリケーション',
    tableHeaderOverride: '個別設定',
    tableHeaderEffectivePolicy: '最終的に適用されるポリシー',
    overrideBadge: '上書き',
    weakerThanDefaultBadge: 'デフォルトより弱い',
    defaultAppliedBadge: 'デフォルトを適用',
  },
  {
    pageTitle: 'Sign-in policy',
    pageDescription:
      "Manage the default policy shared by all apps and each app's effective policy in one place.",
    defaultPolicyHeading: 'Default sign-in policy',
    defaultPolicyDescription:
      'The baseline applied to all applications that have not set their own policy. Each app can override this.',
    edit: 'Edit',
    requiredAuthnStrengthFieldLabel: 'Required authentication strength',
    reauthTimeFieldLabel: 'Time before re-authentication',
    reauthSecondsValue: '{seconds}s',
    unlimitedNoReauthNotice: 'Unlimited (no re-authentication required)',
    allowedNetworksFieldLabel: 'Allowed networks',
    riskRulesFieldLabel: 'Response to risk',
    noRestrictionNotice: 'No restriction',
    unenrolledWarning:
      '{count} active users have not enrolled in MFA. Prepare enrollment or administrator approval before enforcement starts.',
    defaultPolicyUpdateFailedError: "Couldn't update the default sign-in policy.",
    applicationPolicyHeading: 'Per-application policy',
    applicationPolicyDescription:
      'An app\'s own policy overrides the default. Check the effective value under "Effective policy," and change individual settings from the app edit screen.',
    noAppsNotice: 'No applications are subject to the sign-in policy.',
    tableHeaderApplication: 'Application',
    tableHeaderOverride: 'Override',
    tableHeaderEffectivePolicy: 'Effective policy',
    overrideBadge: 'Override',
    weakerThanDefaultBadge: 'Weaker than default',
    defaultAppliedBadge: 'Default applied',
  },
)
