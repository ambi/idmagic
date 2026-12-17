import { Select } from '@/components/ui/select'
import { type FormEvent, useState } from 'react'
import { searchAdminUserOptions } from '../../api'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { RemoteSearchSelect, type SearchSelectOption } from '../../components/ui/combobox'
import { Label } from '../../components/ui/label'
import { useDictionary } from '../../lib/i18n'
import { MCP_STAGES, type McpStage } from '../../lib/mcpAccess'
import type { AdminAgent } from '../../types'
import { adminMcpResourceServerDetailDictionary } from './AdminMcpResourceServerDetailPage.i18n'
import { stageLabel } from './McpStageAssignments'
import { type StageConclusion, checkStages } from './mcpStageCheck'

// McpExecutionCheck は、利用者と Agent の組が段階ごとに実行できるかを判定の結論で示す (REQ-OAUTH2-120)。
export function McpExecutionCheck({
  csrfToken,
  serverID,
  agents,
}: {
  csrfToken: string
  serverID: string
  agents: AdminAgent[]
}) {
  const t = useDictionary(adminMcpResourceServerDetailDictionary)
  const [user, setUser] = useState<SearchSelectOption | null>(null)
  const [agentID, setAgentID] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [result, setResult] = useState<Record<McpStage, StageConclusion>>()

  const conclusionLabel: Record<StageConclusion, string> = {
    allowed: t.conclusionAllowed,
    userMissing: t.conclusionUserMissing,
    agentMissing: t.conclusionAgentMissing,
    bothMissing: t.conclusionBothMissing,
    other: t.conclusionOther,
  }

  async function run(event: FormEvent) {
    event.preventDefault()
    if (!user || busy) return
    setBusy(true)
    setError('')
    setResult(undefined)
    try {
      setResult(await checkStages(csrfToken, serverID, user.value, agentID || undefined))
    } catch {
      setError(t.checkFailed)
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="space-y-4" aria-labelledby="execution-check">
      <h2 id="execution-check" className="text-lg font-semibold">
        {t.checkHeading}
      </h2>
      <p className="text-sm text-slate-600">{t.checkHelp}</p>
      <form onSubmit={(event) => void run(event)} className="grid gap-3 sm:grid-cols-3">
        <div className="space-y-1">
          <Label htmlFor="check-user">{t.checkUser}</Label>
          <RemoteSearchSelect
            id="check-user"
            aria-label={t.checkUser}
            value={user?.value ?? ''}
            selectedOption={user ?? undefined}
            disabled={busy}
            onValueChange={(_, option) => {
              setUser(option)
              setResult(undefined)
            }}
            search={(query, limit) => searchAdminUserOptions(query, limit, { activeOnly: true })}
          />
        </div>
        <div className="space-y-1">
          <Label htmlFor="check-agent">{t.checkAgent}</Label>
          <Select
            id="check-agent"
            value={agentID}
            disabled={busy}
            onValueChange={(next) => {
              setAgentID(next)
              setResult(undefined)
            }}
            options={[
              { value: '', label: '—' },
              ...agents.map((agent) => ({ value: agent.id, label: agent.name })),
            ]}
          />
        </div>
        <div className="flex items-end">
          <Button type="submit" disabled={!user || busy}>
            {busy ? t.checkRunning : t.checkRun}
          </Button>
        </div>
      </form>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      {result ? (
        <table className="w-full text-left text-sm">
          <thead>
            <tr>
              <th className="p-2">{t.checkStage}</th>
              <th className="p-2">{t.checkConclusion}</th>
            </tr>
          </thead>
          <tbody>
            {MCP_STAGES.map((stage) => (
              <tr key={stage} className="border-t">
                <td className="p-2">{stageLabel(t, stage)}</td>
                <td className="p-2">{conclusionLabel[result[stage]]}</td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : null}
    </section>
  )
}
