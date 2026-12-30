import { Button } from './ui/button'
import { microsoft365AssignmentsURL } from '../lib/entraNavigation'
import { useDictionary } from '../lib/i18n'
import { unassignedEntraWarningDictionary } from './UnassignedEntraWarning.i18n'

// UnassignedEntraWarning は、割り当てのないアプリのドメインを Entra に適用すると全員が締め出されることを
// 警告し、割り当ての節へ導く。登録では割り当てを求めないので、適用の手順を示す画面がこの危険を示す。
export function UnassignedEntraWarning({ applicationID }: { applicationID: string }) {
  const t = useDictionary(unassignedEntraWarningDictionary)
  return (
    <div
      role="status"
      data-testid="entra-unassigned-warning"
      className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-amber-300 bg-amber-50 p-3.5 text-sm text-amber-950"
    >
      <span className="min-w-0 flex-1">{t.unassignedWarning}</span>
      <Button
        variant="outline"
        nativeButton={false}
        render={<a href={microsoft365AssignmentsURL(applicationID)} />}
      >
        {t.openAssignments}
      </Button>
    </div>
  )
}
