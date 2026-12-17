import { Select } from '@/components/ui/select'
import { type FormEvent, useRef, useState } from 'react'
import { searchAdminGroups, searchAdminUserOptions, writeRelationTuples } from '../../api'
import type { WagProvider } from '../../api/wag'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { RemoteSearchSelect, type SearchSelectOption } from '../../components/ui/combobox'
import { Label } from '../../components/ui/label'
import { Toast } from '../../components/ui/toast'
import { useDictionary } from '../../lib/i18n'
import {
  MCP_STAGES,
  type McpStage,
  type McpSubject,
  type StageAssignment,
  WAG_POLICY_SUBJECT_TYPE,
  stageAssignmentChange,
  stageAssignments,
  subjectKey,
} from '../../lib/mcpAccess'
import type {
  AdminAgent,
  AdminGroup,
  AdminUser,
  McpResourceServer,
  RelationTuple,
} from '../../types'
import { adminMcpResourceServerDetailDictionary } from './AdminMcpResourceServerDetailPage.i18n'

type Dictionary = (typeof adminMcpResourceServerDetailDictionary)['ja']

export function stageLabel(t: Dictionary, stage: McpStage): string {
  return stage === 'use_read'
    ? t.stageUseRead
    : stage === 'use_reversible'
      ? t.stageUseReversible
      : t.stageUseAll
}

// wagPolicyOptions は、接続先の resource を宛先とする発行ポリシーを、発行元の名前とクレーム条件で示す。
function wagPolicyOptions(
  providers: WagProvider[],
  resource: string,
  noConditions: string,
): SearchSelectOption[] {
  return providers.flatMap((provider) =>
    provider.policies
      .filter((policy) => policy.id && policy.resource === resource)
      .map((policy) => {
        const conditions = (policy.claims ?? []).map((claim) => `${claim.name}=${claim.value}`)
        return {
          value: `${provider.id}/${policy.id}`,
          label: `${provider.name}: ${conditions.length > 0 ? conditions.join(', ') : noConditions}`,
        }
      }),
  )
}

// McpStageAssignments は、接続先の段階を利用者、Group、Agent、WAG の発行ポリシーへ割り当てる (REQ-OAUTH2-119)。
// 追加、段階の変更、取消は、それぞれ主体の旧い段階の削除と新しい段階の追加を一つの差分として即時に書く。
// wagProviders が null なら発行ポリシーを取得できなかった。
export function McpStageAssignments({
  csrfToken,
  server,
  tuples,
  truncated,
  users,
  groups,
  agents,
  wagProviders = [],
}: {
  csrfToken: string
  server: McpResourceServer
  tuples: RelationTuple[]
  truncated: boolean
  users: AdminUser[]
  groups: AdminGroup[]
  agents: AdminAgent[]
  wagProviders?: WagProvider[] | null
}) {
  const t = useDictionary(adminMcpResourceServerDetailDictionary)
  const [saved, setSaved] = useState(tuples)
  const [kind, setKind] = useState<McpSubject['type']>('user')
  const [subjectOption, setSubjectOption] = useState<SearchSelectOption | null>(null)
  const [stage, setStage] = useState<McpStage>('use_read')
  // 名前を引く一覧は先頭のページだけなので、この画面で割り当てた主体は選んだ名前で表示する。
  const [chosenNames, setChosenNames] = useState<Map<string, string>>(new Map())
  const [groupKinds, setGroupKinds] = useState<Map<string, AdminGroup['member_type']>>(
    new Map(groups.map((group) => [group.id, group.member_type])),
  )
  const [pendingStages, setPendingStages] = useState<Map<string, McpStage>>(new Map())
  const [busy, setBusy] = useState(false)
  const running = useRef(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [revoking, setRevoking] = useState<StageAssignment>()
  const [revokeError, setRevokeError] = useState('')

  const wagOptions = wagPolicyOptions(wagProviders ?? [], server.resource, t.wagNoConditions)
  const names: Record<string, Map<string, string>> = {
    user: new Map(users.map((user) => [user.id, user.preferred_username])),
    group: new Map(groups.map((group) => [group.id, group.name])),
    agent: new Map(agents.map((agent) => [agent.id, agent.name])),
    [WAG_POLICY_SUBJECT_TYPE]: new Map(wagOptions.map((option) => [option.value, option.label])),
  }
  const nameOf = (subject: McpSubject) =>
    chosenNames.get(subjectKey(subject)) ?? names[subject.type]?.get(subject.id) ?? subject.id
  const kindLabel = (subject: McpSubject) => {
    switch (subject.type) {
      case 'user':
        return t.kindUser
      case 'agent':
        return t.kindAgent
      case 'group':
        return `${t.kindGroup}（${groupKinds.get(subject.id) === 'agent' ? t.groupAgent : t.groupHuman}）`
      default:
        return t.kindWagPolicy
    }
  }

  const assignments = stageAssignments(saved, server.id)
  const assignedKeys = new Set(assignments.map((item) => subjectKey(item.subject)))
  const unassigned = (type: McpSubject['type']) => (option: SearchSelectOption) =>
    !assignedKeys.has(subjectKey({ type, id: option.value }))

  // 候補はテナント全体から検索し、この接続先に割り当て済みの主体を除く。利用者は有効な人だけ、
  // Agent は active だけにする (REQ-OAUTH2-119)。
  const searchSubjects = async (query: string, limit: number) => {
    const needle = query.trim().toLowerCase()
    switch (kind) {
      case 'user':
        return (await searchAdminUserOptions(query, limit, { activeOnly: true })).filter(
          unassigned('user'),
        )
      case 'group': {
        const found = await searchAdminGroups(query, limit)
        setGroupKinds((current) => {
          const next = new Map(current)
          for (const group of found) next.set(group.id, group.member_type)
          return next
        })
        return found
          .map((group) => ({
            value: group.id,
            label: `${group.name}（${group.member_type === 'agent' ? t.groupAgent : t.groupHuman}）`,
          }))
          .filter(unassigned('group'))
      }
      case 'agent':
        return agents
          .filter((agent) => agent.status === 'active' && agent.name.toLowerCase().includes(needle))
          .map((agent) => ({ value: agent.id, label: agent.name }))
          .filter(unassigned('agent'))
          .slice(0, limit)
      default:
        return wagOptions
          .filter((option) => option.label.toLowerCase().includes(needle))
          .filter(unassigned(WAG_POLICY_SUBJECT_TYPE))
          .slice(0, limit)
    }
  }

  async function apply(subject: McpSubject, next: McpStage | null, subjectName: string) {
    const change = stageAssignmentChange(saved, server.id, subject, next)
    running.current = true
    setBusy(true)
    try {
      await writeRelationTuples(csrfToken, change)
      setSaved((current) => [
        ...current.filter((tuple) => !change.deletes.includes(tuple)),
        ...change.writes,
      ])
      setChosenNames((current) => new Map(current).set(subjectKey(subject), subjectName))
      return true
    } catch {
      return false
    } finally {
      running.current = false
      setBusy(false)
    }
  }

  async function assign(event: FormEvent) {
    event.preventDefault()
    if (!subjectOption || running.current || server.state !== 'active') return
    const subject: McpSubject = { type: kind, id: subjectOption.value }
    setError('')
    if (await apply(subject, stage, subjectOption.label)) {
      setNotice(
        t.assigned.replace('{name}', subjectOption.label).replace('{stage}', stageLabel(t, stage)),
      )
      setSubjectOption(null)
    } else {
      setError(t.assignFailed)
    }
  }

  async function changeStage(item: StageAssignment) {
    const next = pendingStages.get(subjectKey(item.subject))
    if (!next || next === item.stage || truncated || running.current) return
    setError('')
    if (await apply(item.subject, next, nameOf(item.subject))) {
      setNotice(
        t.stageChanged
          .replace('{name}', nameOf(item.subject))
          .replace('{stage}', stageLabel(t, next)),
      )
    } else {
      setError(t.assignFailed)
    }
  }

  async function revoke() {
    if (!revoking || truncated || running.current) return
    setRevokeError('')
    if (await apply(revoking.subject, null, nameOf(revoking.subject))) {
      setNotice(t.revoked.replace('{name}', nameOf(revoking.subject)))
      setRevoking(undefined)
    } else {
      setRevokeError(t.revokeFailed)
    }
  }

  const stageOptions = MCP_STAGES.map((value) => ({ value, label: stageLabel(t, value) }))

  return (
    <section className="space-y-4" aria-labelledby="stage-assignments">
      <h2 id="stage-assignments" className="text-lg font-semibold">
        {t.assignmentsHeading}
      </h2>
      <p className="text-sm text-slate-600">{t.assignmentsHelp}</p>
      {wagProviders === null ? <Alert variant="destructive">{t.wagUnavailable}</Alert> : null}
      {truncated ? <Alert variant="destructive">{t.assignmentsTruncated}</Alert> : null}
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      {assignments.length === 0 ? (
        <p className="text-sm">{t.assignmentsEmpty}</p>
      ) : (
        <table className="w-full text-left text-sm">
          <thead>
            <tr>
              {[t.subjectKind, t.subjectName, t.subjectStage].map((label) => (
                <th key={label} className="p-2">
                  {label}
                </th>
              ))}
              <th />
            </tr>
          </thead>
          <tbody>
            {assignments.map((item) => {
              const key = subjectKey(item.subject)
              const pending = pendingStages.get(key) ?? item.stage
              return (
                <tr key={key} className="border-t">
                  <td className="p-2">{kindLabel(item.subject)}</td>
                  <td className="p-2">{nameOf(item.subject)}</td>
                  <td className="p-2">
                    <Select
                      aria-label={`${t.subjectStage}: ${nameOf(item.subject)}`}
                      value={pending}
                      disabled={truncated || busy}
                      onValueChange={(next) =>
                        setPendingStages((current) => new Map(current).set(key, next as McpStage))
                      }
                      options={stageOptions}
                    />
                  </td>
                  <td className="space-x-2 p-2 text-right">
                    <Button
                      type="button"
                      variant="outline"
                      disabled={truncated || busy || pending === item.stage}
                      onClick={() => void changeStage(item)}
                    >
                      {t.changeStage}
                    </Button>
                    <Button
                      type="button"
                      variant="outline"
                      disabled={truncated || busy}
                      onClick={() => {
                        setRevokeError('')
                        setRevoking(item)
                      }}
                    >
                      {t.revoke}
                    </Button>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      )}
      <form
        onSubmit={(event) => void assign(event)}
        className="space-y-3 rounded-md border p-4"
        aria-labelledby="stage-add"
      >
        <h3 id="stage-add" className="font-semibold">
          {t.addHeading}
        </h3>
        <div className="grid gap-3 sm:grid-cols-3">
          <div className="space-y-1">
            <Label htmlFor="stage-kind">{t.subjectKind}</Label>
            <Select
              id="stage-kind"
              value={kind}
              disabled={busy}
              onValueChange={(next) => {
                setKind(next as McpSubject['type'])
                setSubjectOption(null)
              }}
              options={[
                { value: 'user', label: t.kindUser },
                { value: 'group', label: t.kindGroup },
                { value: 'agent', label: t.kindAgent },
                ...(wagProviders === null
                  ? []
                  : [{ value: WAG_POLICY_SUBJECT_TYPE, label: t.kindWagPolicy }]),
              ]}
            />
          </div>
          <div className="space-y-1">
            <Label htmlFor="stage-subject">{t.subjectName}</Label>
            <RemoteSearchSelect
              key={kind}
              id="stage-subject"
              aria-label={t.subjectName}
              value={subjectOption?.value ?? ''}
              selectedOption={subjectOption ?? undefined}
              disabled={busy}
              onValueChange={(_, option) => setSubjectOption(option)}
              search={searchSubjects}
            />
          </div>
          <div className="space-y-1">
            <Label htmlFor="stage-stage">{t.subjectStage}</Label>
            <Select
              id="stage-stage"
              value={stage}
              disabled={busy}
              onValueChange={(next) => setStage(next as McpStage)}
              options={stageOptions}
            />
          </div>
        </div>
        <div className="flex justify-end">
          <Button type="submit" disabled={server.state !== 'active' || !subjectOption || busy}>
            {busy ? t.adding : t.add}
          </Button>
        </div>
      </form>
      {revoking ? (
        <ConfirmActionDialog
          title={t.revokeTitle}
          target={nameOf(revoking.subject)}
          description={t.revokeDescription}
          confirmLabel={t.revokeConfirm}
          busy={busy}
          error={revokeError}
          onClose={() => setRevoking(undefined)}
          onConfirm={() => void revoke()}
        />
      ) : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />
    </section>
  )
}
