import { defineDictionary } from './dictionary'

// domainLabels.i18n は internal 値（enum 等）の、複数 feature が共有する表示名の辞書。
// 値の変換ロジックは lib/utils.ts / types.ts と各画面に残し、ここは文言の正だけを持つ（責務分離）。
export const domainLabelsDictionary = defineDictionary(
  {
    attributeGroupProfile: 'OIDC 標準クレーム',
    attributeGroupOrganization: '組織情報',
    attributeGroupCustom: 'カスタム属性',
    requiredActionUpdatePassword: 'パスワードの変更',
    requiredActionVerifyEmail: 'メールアドレスの確認',
    requiredActionConfigureTotp: '二要素認証の設定',
    requiredActionUpdateProfile: 'プロフィールの更新',
    requiredActionTermsAndConditions: '利用規約への同意',
    requiredActionOther: 'その他の必須対応',
    provisioningStatusActive: '有効',
    provisioningStatusDisabled: '無効',
    provisioningHealthOk: '正常',
    provisioningHealthDegraded: '劣化',
    provisioningHealthQuarantined: '隔離中',
  },
  {
    attributeGroupProfile: 'OIDC standard claims',
    attributeGroupOrganization: 'Organization info',
    attributeGroupCustom: 'Custom attributes',
    requiredActionUpdatePassword: 'Change password',
    requiredActionVerifyEmail: 'Verify email address',
    requiredActionConfigureTotp: 'Set up two-factor authentication',
    requiredActionUpdateProfile: 'Update profile',
    requiredActionTermsAndConditions: 'Accept terms and conditions',
    requiredActionOther: 'Other required action',
    provisioningStatusActive: 'Active',
    provisioningStatusDisabled: 'Disabled',
    provisioningHealthOk: 'OK',
    provisioningHealthDegraded: 'Degraded',
    provisioningHealthQuarantined: 'Quarantined',
  },
)

export type DomainLabelsDictionary = (typeof domainLabelsDictionary)['ja']
