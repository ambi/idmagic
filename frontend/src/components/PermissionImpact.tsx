import { useDictionary } from '../lib/i18n'
import type { PermissionImpact as Impact } from '../types'
import { permissionImpactDictionary } from './PermissionImpact.i18n'

export function ImpactDisclaimer() {
  const t = useDictionary(permissionImpactDictionary)
  return <p className="text-xs text-slate-600">{t.disclaimer}</p>
}

export function PermissionImpact({ impact }: { impact?: Impact | null }) {
  const t = useDictionary(permissionImpactDictionary)
  const valid =
    impact &&
    ['none', 'reversible', 'irreversible'].includes(impact.changes) &&
    (typeof impact.personal_data === 'boolean' || impact.personal_data === null)
  const attention = !valid || impact.changes === 'irreversible'
  // 段階のスコープと Gateway の申告は変更度だけを持ち、個人データの扱いは不明として示す (REQ-OAUTH2-098)。
  const personal =
    !valid || impact.personal_data === null
      ? t.personalUnknown
      : impact.personal_data
        ? t.personal
        : t.noPersonal
  return (
    <div
      className={`mt-1 rounded-md p-2 text-xs ${attention ? 'border border-amber-300 bg-amber-50 text-amber-950' : 'bg-slate-50 text-slate-700'}`}
    >
      <p>{valid ? t[impact.changes] : t.unknown}</p>
      <p>{personal}</p>
      {attention ? <p>{t.warning}</p> : null}
    </div>
  )
}
