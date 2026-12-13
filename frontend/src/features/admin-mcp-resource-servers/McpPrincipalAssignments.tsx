import { Select } from '@/components/ui/select'
import { type FormEvent, useRef, useState } from 'react'
import { searchAdminGroupOptions, searchAdminUserOptions, writeRelationTuples } from '../../api'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { RemoteSearchSelect, type SearchSelectOption } from '../../components/ui/combobox'
import { Label } from '../../components/ui/label'
import { Toast } from '../../components/ui/toast'
import { useDictionary } from '../../lib/i18n'
import type { WagProvider } from '../../api/wag'
import {
  MCP_OPERATION_TYPE,
  type McpSubject,
  WAG_POLICY_SUBJECT_TYPE,
  isSubjectTuple,
  subjectFields,
  subjectOfTuple,
} from '../../lib/mcpAccess'
import {
  invalidTargets,
  isTargetScoped,
  rangeTuples,
  savedRange,
  type TargetRange,
} from '../../lib/mcpTargetRange'
import type {
  AdminGroup,
  AdminUser,
  McpResourceServer,
  RelationTuple,
  ResourceAccessRule,
} from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'

type Assignment = { rule: ResourceAccessRule; operationID: string; subject: McpSubject }
type PrincipalKind = 'user' | 'group' | typeof WAG_POLICY_SUBJECT_TYPE

const NO_RANGE: TargetRange = { mode: 'none', targets: '' }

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

// McpPrincipalAssignments は接続先の操作を利用者、Group と WAG 発行ポリシーへ割り当てる (REQ-AUTHORIZATION-019)。
// 追加と取消はそれぞれ一つの差分として即時に確定する。Group は group#member として書き、
// 成員は判定のたびに現在の所属で決まる。wagProviders が null なら発行ポリシーを取得できなかった。
export function McpPrincipalAssignments({
  csrfToken,
  server,
  tuples,
  truncated,
  users,
  groups,
  wagProviders = [],
}: {
  csrfToken: string
  server: McpResourceServer
  tuples: RelationTuple[]
  truncated: boolean
  users: AdminUser[]
  groups: AdminGroup[]
  wagProviders?: WagProvider[] | null
}) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  const rules = (server.access_rules ?? []).filter(
    (rule) => rule.tool?.assignment_resource_id && rule.resource_type === MCP_OPERATION_TYPE,
  )
  const [saved, setSaved] = useState(tuples)
  const [operationID, setOperationID] = useState(rules[0]?.tool?.assignment_resource_id ?? '')
  const [kind, setKind] = useState<PrincipalKind>('user')
  const [subjectOption, setSubjectOption] = useState<SearchSelectOption | null>(null)
  const subjectID = subjectOption?.value ?? ''
  // 名前を引く一覧は先頭のページだけなので、この画面で割り当てた主体は選んだ名前で表示する。
  const [chosenNames, setChosenNames] = useState<Map<string, string>>(new Map())
  const [range, setRange] = useState<TargetRange>(NO_RANGE)
  const [busy, setBusy] = useState(false)
  const running = useRef(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [revoking, setRevoking] = useState<Assignment>()
  const [revokeError, setRevokeError] = useState('')

  const wagOptions = wagPolicyOptions(
    wagProviders ?? [],
    server.resource,
    t.principalWagNoConditions,
  )
  const names: Record<string, Map<string, string>> = {
    user: new Map(users.map((user) => [user.id, user.preferred_username])),
    group: new Map(groups.map((group) => [group.id, group.name])),
    [WAG_POLICY_SUBJECT_TYPE]: new Map(wagOptions.map((option) => [option.value, option.label])),
  }
  const nameOf = (subject: McpSubject) =>
    chosenNames.get(`${subject.type}:${subject.id}`) ??
    names[subject.type]?.get(subject.id) ??
    subject.id
  const kindLabel = (type: McpSubject['type']) =>
    type === 'user' ? t.principalUser : type === 'group' ? t.principalGroup : t.principalWagPolicy

  const assignments: Assignment[] = rules.flatMap((rule) => {
    const id = rule.tool!.assignment_resource_id!
    return saved
      .filter(
        (tuple) =>
          tuple.resource_type === MCP_OPERATION_TYPE &&
          tuple.relation === 'invoke' &&
          tuple.resource_id === id,
      )
      .flatMap((tuple) => {
        const subject = subjectOfTuple(tuple)
        return subject ? [{ rule, operationID: id, subject }] : []
      })
  })

  const selectedRule = rules.find((rule) => rule.tool!.assignment_resource_id === operationID)
  const scoped = selectedRule ? isTargetScoped(selectedRule) : false
  const assignedHere = new Set(
    assignments
      .filter((item) => item.operationID === operationID && item.subject.type === kind)
      .map((item) => item.subject.id),
  )
  // 候補はテナント全体から検索し、この操作に割り当て済みの主体を除く。ユーザーは有効な人だけにする (REQ-FRONTEND-007)。
  const searchSubjects = async (query: string, limit: number) => {
    const needle = query.trim().toLowerCase()
    const found =
      kind === 'user'
        ? await searchAdminUserOptions(query, limit, { activeOnly: true })
        : kind === 'group'
          ? await searchAdminGroupOptions(query, limit)
          : wagOptions
              .filter((option) => option.label.toLowerCase().includes(needle))
              .slice(0, limit)
    return found.filter((option) => !assignedHere.has(option.value))
  }
  const showsWagHelp =
    kind === WAG_POLICY_SUBJECT_TYPE ||
    assignments.some((item) => item.subject.type === WAG_POLICY_SUBJECT_TYPE)
  const canAssign =
    server.state === 'active' &&
    Boolean(selectedRule && subjectID) &&
    (!scoped || range.mode !== 'none') &&
    !busy

  function rangeLabel(item: Assignment) {
    if (!isTargetScoped(item.rule)) return t.principalTargetService
    const current = savedRange(saved, item.operationID, item.subject)
    if (current.mode === 'any') return t.principalTargetAny
    if (current.mode === 'specific') return current.targets.split('\n').join(', ')
    return t.principalTargetNone
  }

  async function assign(event: FormEvent) {
    event.preventDefault()
    if (!canAssign || running.current) return
    const subject: McpSubject = { type: kind, id: subjectID }
    const subjectName = subjectOption?.label ?? nameOf(subject)
    if (scoped && range.mode === 'specific') {
      const invalid = invalidTargets(range.targets)
      if (invalid.length > 0) {
        setError(t.principalInvalidTargets.replace('{targets}', invalid.join(', ')))
        return
      }
    }
    const writes: RelationTuple[] = [
      {
        resource_type: MCP_OPERATION_TYPE,
        resource_id: operationID,
        relation: 'invoke',
        ...subjectFields(subject),
      },
      ...(scoped ? rangeTuples(operationID, subject, range) : []),
    ]
    running.current = true
    setBusy(true)
    setError('')
    try {
      await writeRelationTuples(csrfToken, { writes })
      setSaved((current) => [...current, ...writes])
      setNotice(
        t.principalAssigned
          .replace('{name}', subjectName)
          .replace('{operation}', selectedRule!.tool!.display_name),
      )
      setChosenNames((current) =>
        new Map(current).set(`${subject.type}:${subject.id}`, subjectName),
      )
      setSubjectOption(null)
      setRange(NO_RANGE)
    } catch {
      setError(t.principalAssignFailed)
    } finally {
      running.current = false
      setBusy(false)
    }
  }

  // 取消は、その主体のその操作に付いた割当と範囲をすべて消す。範囲だけを残すと、
  // 後で同じ操作を割り当てたときに意図しない対象が戻るためである。
  async function revoke() {
    if (!revoking || truncated || running.current) return
    const { operationID: id, subject } = revoking
    const deletes = saved.filter(
      (tuple) =>
        tuple.resource_type === MCP_OPERATION_TYPE &&
        isSubjectTuple(tuple, subject) &&
        (tuple.resource_id === id || tuple.resource_id.startsWith(`${id}/`)),
    )
    running.current = true
    setBusy(true)
    setRevokeError('')
    try {
      await writeRelationTuples(csrfToken, { deletes })
      setSaved((current) => current.filter((tuple) => !deletes.includes(tuple)))
      setNotice(
        t.principalRevoked
          .replace('{name}', nameOf(subject))
          .replace('{operation}', revoking.rule.tool!.display_name),
      )
      setRevoking(undefined)
    } catch {
      setRevokeError(t.principalRevokeFailed)
    } finally {
      running.current = false
      setBusy(false)
    }
  }

  return (
    <section className="space-y-4" aria-labelledby="principal-assignments">
      <h2 id="principal-assignments" className="text-lg font-semibold">
        {t.principalAssignments}
      </h2>
      <p className="text-sm text-slate-600">{t.principalAssignmentsHelp}</p>
      {showsWagHelp ? <p className="text-sm text-slate-600">{t.principalWagPolicyHelp}</p> : null}
      {wagProviders === null ? (
        <Alert variant="destructive">{t.principalWagPoliciesUnavailable}</Alert>
      ) : null}
      {truncated ? <Alert variant="destructive">{t.principalAssignmentsTruncated}</Alert> : null}
      {assignments.length === 0 ? (
        <p className="text-sm">{t.noPrincipalAssignments}</p>
      ) : (
        <table className="w-full text-left text-sm">
          <thead>
            <tr>
              {[t.principalOperation, t.principalKind, t.principalName, t.principalTarget].map(
                (label) => (
                  <th key={label} className="p-2">
                    {label}
                  </th>
                ),
              )}
              <th />
            </tr>
          </thead>
          <tbody>
            {assignments.map((item) => (
              <tr
                key={`${item.operationID}:${item.subject.type}:${item.subject.id}`}
                className="border-t"
              >
                <td className="p-2">{item.rule.tool!.display_name}</td>
                <td className="p-2">{kindLabel(item.subject.type)}</td>
                <td className="p-2">{nameOf(item.subject)}</td>
                <td className="p-2">{rangeLabel(item)}</td>
                <td className="p-2 text-right">
                  <Button
                    type="button"
                    variant="outline"
                    disabled={truncated || busy}
                    onClick={() => {
                      setRevokeError('')
                      setRevoking(item)
                    }}
                  >
                    {t.principalRevoke}
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <form
        onSubmit={(event) => void assign(event)}
        className="space-y-3 rounded-md border p-4"
        aria-labelledby="principal-add"
      >
        <h3 id="principal-add" className="font-semibold">
          {t.principalAddHeading}
        </h3>
        {server.state !== 'active' ? <p className="text-sm">{t.principalServerDisabled}</p> : null}
        {error ? <Alert variant="destructive">{error}</Alert> : null}
        <div className="grid gap-3 sm:grid-cols-3">
          <div className="space-y-1">
            <Label htmlFor="principal-operation">{t.principalOperation}</Label>
            <Select
              id="principal-operation"
              value={operationID}
              disabled={busy}
              onValueChange={(next) => {
                setOperationID(next)
                setSubjectOption(null)
                setRange(NO_RANGE)
              }}
              options={rules.map((rule) => ({
                value: rule.tool!.assignment_resource_id!,
                label: rule.tool!.display_name,
              }))}
            />
          </div>
          <div className="space-y-1">
            <Label htmlFor="principal-kind">{t.principalKind}</Label>
            <Select
              id="principal-kind"
              value={kind}
              disabled={busy}
              onValueChange={(next) => {
                setKind(next as PrincipalKind)
                setSubjectOption(null)
              }}
              options={[
                { value: 'user', label: t.principalUser },
                { value: 'group', label: t.principalGroup },
                ...(wagProviders === null
                  ? []
                  : [{ value: WAG_POLICY_SUBJECT_TYPE, label: t.principalWagPolicy }]),
              ]}
            />
          </div>
          <div className="space-y-1">
            <Label htmlFor="principal-subject">{t.principalName}</Label>
            <RemoteSearchSelect
              key={`${kind}:${operationID}`}
              id="principal-subject"
              value={subjectID}
              selectedOption={subjectOption ?? undefined}
              disabled={busy}
              onValueChange={(_, option) => setSubjectOption(option)}
              search={searchSubjects}
            />
          </div>
        </div>
        {scoped ? (
          <fieldset className="space-y-2 text-sm">
            <legend className="font-medium">{t.principalTarget}</legend>
            {range.mode === 'none' ? (
              <p className="text-xs text-amber-800">{t.principalTargetNone}</p>
            ) : null}
            {(
              [
                ['specific', t.principalTargetSpecific],
                ['any', t.principalTargetAny],
              ] as const
            ).map(([mode, label]) => (
              <label key={mode} className="flex items-center gap-2">
                <input
                  type="radio"
                  name="principal-range"
                  checked={range.mode === mode}
                  disabled={busy}
                  onChange={() => setRange((current) => ({ ...current, mode }))}
                />
                {label}
              </label>
            ))}
            {range.mode === 'specific' ? (
              <div className="space-y-1">
                <Label htmlFor="principal-targets">{t.principalTargetIDs}</Label>
                <textarea
                  id="principal-targets"
                  rows={3}
                  value={range.targets}
                  disabled={busy}
                  onChange={(event) => setRange({ mode: 'specific', targets: event.target.value })}
                  className="w-full rounded-md border p-2 font-mono text-xs"
                />
                <p className="text-xs text-slate-600">{t.principalTargetIDsHelp}</p>
              </div>
            ) : null}
          </fieldset>
        ) : null}
        <div className="flex justify-end">
          <Button type="submit" disabled={!canAssign}>
            {busy ? t.principalAssigning : t.principalAssign}
          </Button>
        </div>
      </form>
      {revoking ? (
        <ConfirmActionDialog
          title={t.principalRevokeTitle}
          target={`${nameOf(revoking.subject)} / ${revoking.rule.tool!.display_name}`}
          description={t.principalRevokeDescription}
          confirmLabel={t.principalRevokeConfirm}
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
