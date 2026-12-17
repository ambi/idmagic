import { IconUserPlus, IconX } from '@tabler/icons-react'
import { type FormEvent, useEffect, useMemo, useState } from 'react'
import {
  assignApplication,
  listAdminGroups,
  listAdminUsers,
  listApplicationAssignments,
  searchAdminGroupOptions,
  searchAdminUserOptions,
  tenantURL,
  unassignApplication,
} from '../../api'
import { Button } from '../../components/ui/button'
import { RemoteSearchSelect, type SearchSelectOption } from '../../components/ui/combobox'
import { Label } from '../../components/ui/label'
import { Select, type SelectOption } from '../../components/ui/select'
import { useDictionary } from '../../lib/i18n'
import {
  adminApplicationsDictionary,
  type AdminApplicationsDictionary,
} from './AdminApplicationsPage.i18n'
import { messageOf, SectionTitle } from './AdminApplicationsShared'
import type { AdminGroup, AdminUser, ApplicationAssignment, McpResourceServer } from '../../types'

function useAssignmentData(
  appID: string,
  onError: (msg: string) => void,
  t: AdminApplicationsDictionary,
) {
  const [assignments, setAssignments] = useState<ApplicationAssignment[]>([])
  const [users, setUsers] = useState<AdminUser[]>([])
  const [groups, setGroups] = useState<AdminGroup[]>([])
  const [loaded, setLoaded] = useState(false)

  useEffect(() => {
    let cancelled = false
    void Promise.all([listApplicationAssignments(appID), listAdminUsers(), listAdminGroups()])
      .then(([a, u, g]) => {
        if (cancelled) return
        setAssignments(a)
        setUsers(u)
        setGroups(g)
        setLoaded(true)
      })
      .catch((cause) => onError(messageOf(cause, t.assignmentFetchFailedError)))
    return () => {
      cancelled = true
    }
  }, [appID, onError, t.assignmentFetchFailedError])

  return { assignments, setAssignments, users, groups, loaded }
}

function useDisplayName(users: AdminUser[], groups: AdminGroup[]) {
  const userName = useMemo(() => new Map(users.map((u) => [u.id, u.preferred_username])), [users])
  const groupName = useMemo(() => new Map(groups.map((g) => [g.id, g.name])), [groups])
  return (a: ApplicationAssignment): string => {
    if (a.subject_type === 'user') return userName.get(a.subject_id) ?? a.subject_id
    return groupName.get(a.subject_id) ?? a.subject_id
  }
}

function AssignmentChip({ a, displayName }: { a: ApplicationAssignment; displayName: string }) {
  const t = useDictionary(adminApplicationsDictionary)
  return (
    <span className="flex items-center gap-2">
      <span
        className={`rounded px-1.5 py-0.5 text-xs ${
          a.subject_type === 'user' ? 'bg-blue-50 text-blue-700' : 'bg-violet-50 text-violet-700'
        }`}
      >
        {a.subject_type === 'user' ? t.userTypeLabel : t.groupTypeLabel}
      </span>
      <span className="font-medium text-slate-800">{displayName}</span>
    </span>
  )
}

export function AssignmentList({
  appID,
  onError,
}: {
  appID: string
  onError: (msg: string) => void
}) {
  const t = useDictionary(adminApplicationsDictionary)
  const { assignments, users, groups, loaded } = useAssignmentData(appID, onError, t)
  const displayName = useDisplayName(users, groups)

  if (!loaded) return <p className="text-xs text-slate-400">{t.loadingNotice}</p>
  if (assignments.length === 0) {
    return (
      <p className="rounded-lg border border-dashed border-slate-200 px-3 py-4 text-center text-xs text-slate-400">
        {t.noAssignmentsNotice}
      </p>
    )
  }
  return (
    <ul className="grid gap-2">
      {assignments.map((a) => (
        <li
          key={`${a.subject_type}:${a.subject_id}`}
          className="rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm"
        >
          <AssignmentChip a={a} displayName={displayName(a)} />
        </li>
      ))}
    </ul>
  )
}

export function AssignmentManager({
  appID,
  csrfToken,
  onError,
}: {
  appID: string
  csrfToken: string
  onError: (msg: string) => void
}) {
  const t = useDictionary(adminApplicationsDictionary)
  const { assignments, setAssignments, users, groups, loaded } = useAssignmentData(
    appID,
    onError,
    t,
  )
  const listedName = useDisplayName(users, groups)
  const [subjectType, setSubjectType] = useState<'user' | 'group'>('user')
  const [subject, setSubject] = useState<SearchSelectOption | null>(null)
  const subjectID = subject?.value ?? ''
  // 名前を引く一覧は先頭のページだけなので、この画面で割り当てた対象は選んだ名前で表示する。
  const [chosenNames, setChosenNames] = useState<Map<string, string>>(new Map())
  const displayName = (a: ApplicationAssignment) =>
    chosenNames.get(`${a.subject_type}:${a.subject_id}`) ?? listedName(a)
  const [busy, setBusy] = useState(false)

  const assignedKeys = useMemo(
    () => new Set(assignments.map((a) => `${a.subject_type}:${a.subject_id}`)),
    [assignments],
  )

  // 候補はテナント全体から検索し、割り当て済みの対象を除く (REQ-FRONTEND-007)。
  const searchSubjects = async (query: string, limit: number) => {
    const search = subjectType === 'user' ? searchAdminUserOptions : searchAdminGroupOptions
    return (await search(query, limit)).filter(
      (option) => !assignedKeys.has(`${subjectType}:${option.value}`),
    )
  }

  // Base UI の Select は items の参照変化に敏感なため、インライン配列リテラルを渡さず
  // 安定した参照を保つ (毎レンダー新規配列だと操作中に選択状態が失われることがある)。
  const subjectTypeOptions: SelectOption[] = useMemo(
    () => [
      { value: 'user', label: t.userTypeLabel },
      { value: 'group', label: t.groupTypeLabel },
    ],
    [t.userTypeLabel, t.groupTypeLabel],
  )

  async function add(event: FormEvent) {
    event.preventDefault()
    if (!subjectID) return
    setBusy(true)
    try {
      const created = await assignApplication(csrfToken, appID, {
        subject_type: subjectType,
        subject_id: subjectID,
      })
      setAssignments((current) => [...current, created])
      if (subject) {
        const label = subject.label
        setChosenNames((current) =>
          new Map(current).set(`${created.subject_type}:${created.subject_id}`, label),
        )
      }
      setSubject(null)
    } catch (cause) {
      onError(messageOf(cause, t.assignmentAddFailedError))
    } finally {
      setBusy(false)
    }
  }

  async function remove(a: ApplicationAssignment) {
    try {
      await unassignApplication(csrfToken, appID, a.subject_type, a.subject_id)
      setAssignments((current) =>
        current.filter(
          (x) => !(x.subject_type === a.subject_type && x.subject_id === a.subject_id),
        ),
      )
    } catch (cause) {
      onError(messageOf(cause, t.assignmentRemoveFailedError))
    }
  }

  return (
    <section className="grid gap-3">
      <SectionTitle>{t.assignmentsHeading}</SectionTitle>
      <p className="text-xs text-slate-500">{t.assignmentsManagerHelp}</p>
      {!loaded ? (
        <p className="text-xs text-slate-400">{t.loadingNotice}</p>
      ) : assignments.length === 0 ? (
        <p className="rounded-lg border border-dashed border-slate-200 px-3 py-4 text-center text-xs text-slate-400">
          {t.noAssignmentsShortNotice}
        </p>
      ) : (
        <ul className="grid gap-2">
          {assignments.map((a) => (
            <li
              key={`${a.subject_type}:${a.subject_id}`}
              className="flex items-center justify-between rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm"
            >
              <AssignmentChip a={a} displayName={displayName(a)} />
              <Button
                variant="ghost"
                className="text-rose-700 hover:bg-rose-50"
                onClick={() => remove(a)}
              >
                <IconX size={14} aria-hidden="true" />
                {t.unassign}
              </Button>
            </li>
          ))}
        </ul>
      )}

      <form className="flex flex-wrap items-end gap-2" onSubmit={add}>
        <div className="grid gap-1.5">
          <Label>{t.targetFieldLabel}</Label>
          <Select
            value={subjectType}
            onValueChange={(v) => {
              setSubjectType(v as 'user' | 'group')
              setSubject(null)
            }}
            options={subjectTypeOptions}
            className="w-32"
          />
        </div>
        <div className="grid flex-1 gap-1.5">
          <Label>{subjectType === 'user' ? t.selectUserFieldLabel : t.selectGroupFieldLabel}</Label>
          {/* 種類を切り替えたら部品を作り直し、前の種類の語と候補を残さない。 */}
          <RemoteSearchSelect
            key={subjectType}
            value={subjectID}
            selectedOption={subject ?? undefined}
            onValueChange={(_, option) => setSubject(option)}
            search={searchSubjects}
            placeholder={t.selectPlaceholder}
            emptyMessage={t.noTargetsNotice}
            aria-label={subjectType === 'user' ? t.selectUserFieldLabel : t.selectGroupFieldLabel}
            className="w-full"
          />
        </div>
        <Button type="submit" disabled={busy || !subjectID}>
          <IconUserPlus size={16} aria-hidden="true" />
          {t.assign}
        </Button>
      </form>
    </section>
  )
}

// aiConnectionsOf は、アプリケーションを AI アプリとして許可した接続先を返す (REQ-OAUTH2-121)。
export function aiConnectionsOf(appID: string, servers: McpResourceServer[]): McpResourceServer[] {
  return servers.filter((server) => server.ai_application_ids?.includes(appID))
}

// AiApplicationAssignmentNotice は、AI アプリとして許可したアプリケーションの割り当ての代わりに示す。
// AI アプリの利用は接続先の割当で決まり、アプリケーションの割り当ては評価されないためである (REQ-OAUTH2-121)。
export function AiApplicationAssignmentNotice({
  connections,
}: {
  connections: McpResourceServer[]
}) {
  const t = useDictionary(adminApplicationsDictionary)
  return (
    <div className="grid gap-2 text-sm text-slate-700">
      <p>{t.aiAppAssignmentNotice}</p>
      <ul className="grid gap-1">
        {connections.map((server) => (
          <li key={server.id}>
            <a
              className="font-medium text-accent-foreground hover:underline"
              href={tenantURL(`/admin/mcp-resource-servers/${encodeURIComponent(server.id)}`)}
            >
              {server.name}
            </a>
          </li>
        ))}
      </ul>
    </div>
  )
}
