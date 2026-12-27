import type { RequiredAction, ScopeDescription } from './contract.gen'
import type { DomainLabelsDictionary } from './lib/i18n/domainLabels.i18n'

export type * from './contract.gen'

// 契約がモデルとして定める型は生成した型を使い、ここには契約にない型だけを置く。

// ScopeDescriptions は、同意の画面に示すスコープの説明である (REQ-OAUTH2-145)。
export type ScopeDescriptions = Record<string, ScopeDescription>

export const REQUIRED_ACTIONS = [
  'update_password',
  'verify_email',
  'configure_totp',
  'update_profile',
  'terms_and_conditions',
] as const satisfies readonly RequiredAction[]

// requiredActionLabel は内部値を利用者向けの表示名(現在locale)へ変換する。未知の値でも
// 内部表現をそのまま見せず、一般的な文言にフォールバックする。t は呼び出し側が
// useDictionary(domainLabelsDictionary) で取得したものを渡す。
export function requiredActionLabel(action: string, t: DomainLabelsDictionary): string {
  const labels: Record<string, string> = {
    update_password: t.requiredActionUpdatePassword,
    verify_email: t.requiredActionVerifyEmail,
    configure_totp: t.requiredActionConfigureTotp,
    update_profile: t.requiredActionUpdateProfile,
    terms_and_conditions: t.requiredActionTermsAndConditions,
  }
  return labels[action] ?? t.requiredActionOther
}

// 次の 3 つは、契約がクエリや経路の文字列としてだけ定める値である。
export type AgentObservationDecision = 'pending' | 'confirmed' | 'excluded'

export type TenantBrandingAssetKind = 'logo' | 'favicon'

export type RelationTupleFilters = {
  resource_type?: string
  resource_id?: string
  relation?: string
  subject_type?: string
  subject_id?: string
}
