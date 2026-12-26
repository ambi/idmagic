import { useState } from 'react'
import { searchAdminGroups, searchAdminUserOptions } from '../../api'
import { Alert } from '../../components/ui/alert'
import { RemoteSearchSelect, type SearchSelectOption } from '../../components/ui/combobox'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { useDictionary } from '../../lib/i18n'
import {
  type McpAssignmentRange,
  type McpSubject,
  WAG_POLICY_SUBJECT_TYPE,
  subjectKey,
} from '../../lib/mcpAccess'
import type { AdminGroup, McpResourceServer, RelationTuple } from '../../types'
import { McpAssignmentPanel } from '../mcp-assignments/McpAssignmentPanel'
import { useMcpAssignments } from '../mcp-assignments/useMcpAssignments'
import { adminMcpResourceServerDetailDictionary } from './AdminMcpResourceServerDetailPage.i18n'
import {
  type AssignmentAudience,
  type McpServerSubjects,
  useMcpServerSubjects,
} from './mcpServerSubjects'

// McpServerAssignments は、MCP サーバーを一方の区分の主体へ割り当てる (REQ-OAUTH2-119)。
// wagProviders が null なら発行ポリシーを取得できなかった。
export function McpServerAssignments({
  audience,
  csrfToken,
  server,
  tuples,
  truncated,
  users = [],
  groups,
  agents = [],
  wagProviders = [],
}: Partial<McpServerSubjects> & {
  audience: AssignmentAudience
  csrfToken: string
  server: McpResourceServer
  groups: AdminGroup[]
  tuples: RelationTuple[]
  truncated: boolean
}) {
  const t = useDictionary(adminMcpResourceServerDetailDictionary)
  const forAgents = audience === 'agents'
  const { busy, apply, assignmentsOf } = useMcpAssignments(csrfToken, tuples)
  const [kind, setKind] = useState<McpSubject['type']>(forAgents ? 'agent' : 'user')
  const [chosen, setChosen] = useState<SearchSelectOption | null>(null)
  // 名前を引く一覧は先頭のページだけなので、この画面で割り当てた主体は選んだ名前で表示する。
  const [chosenNames, setChosenNames] = useState<Map<string, string>>(new Map())

  const { wagOptions, kindLabels, inAudience, nameOf } = useMcpServerSubjects({
    audience,
    server,
    users,
    groups,
    agents,
    wagProviders,
    chosenNames,
  })
  const kinds: McpSubject['type'][] = forAgents
    ? ['agent', 'group', ...(wagProviders === null ? [] : ([WAG_POLICY_SUBJECT_TYPE] as const))]
    : ['user', 'group']

  const assignments = assignmentsOf(server.id).filter((item) => inAudience(item.subject))
  const subjects = new Map(assignments.map((item) => [subjectKey(item.subject), item.subject]))
  const unassigned = (option: SearchSelectOption) =>
    !subjects.has(subjectKey({ type: kind, id: option.value }))

  // 候補はテナント全体から検索し、この MCP サーバーに割り当て済みの主体を除く。ユーザーは有効な人だけ、
  // Agent は active だけ、Group はこの区分の種別だけにする (REQ-OAUTH2-119)。
  const searchSubjects = async (query: string, limit: number) => {
    const needle = query.trim().toLowerCase()
    switch (kind) {
      case 'user':
        return (await searchAdminUserOptions(query, limit, { activeOnly: true })).filter(unassigned)
      case 'group':
        return (await searchAdminGroups(query, limit))
          .filter((group) => (group.member_type === 'agent') === forAgents)
          .map((group) => ({ value: group.id, label: group.name }))
          .filter(unassigned)
      case 'agent':
        return agents
          .filter((agent) => agent.status === 'active' && agent.name.toLowerCase().includes(needle))
          .map((agent) => ({ value: agent.id, label: agent.name }))
          .filter(unassigned)
          .slice(0, limit)
      default:
        return wagOptions
          .filter((option) => option.label.toLowerCase().includes(needle))
          .filter(unassigned)
          .slice(0, limit)
    }
  }

  const chosenSubject: McpSubject | undefined = chosen
    ? { type: kind, id: chosen.value }
    : undefined

  async function applyByKey(key: string, next: McpAssignmentRange | null) {
    const subject =
      subjects.get(key) ??
      (chosenSubject && subjectKey(chosenSubject) === key ? chosenSubject : undefined)
    if (!subject || !(await apply(server.id, subject, next))) return false
    if (chosen && subject === chosenSubject) {
      setChosenNames((current) => new Map(current).set(key, chosen.label))
    }
    return true
  }

  const headingID = `${audience}-assignments`
  return (
    <section className="space-y-4" aria-labelledby={headingID}>
      <h2 id={headingID} className="text-lg font-semibold">
        {forAgents ? t.agentsHeading : t.usersHeading}
      </h2>
      <p className="text-sm text-slate-600">{forAgents ? t.agentsHelp : t.usersHelp}</p>
      {forAgents && wagProviders === null ? (
        <Alert variant="destructive">{t.wagUnavailable}</Alert>
      ) : null}
      <McpAssignmentPanel
        id={audience}
        leadingColumns={[t.subjectKind, t.subjectName]}
        rows={assignments.map(({ subject, range }) => ({
          key: subjectKey(subject),
          name: nameOf(subject),
          range,
          scopes: server.scopes,
          leading: [kindLabels[subject.type], nameOf(subject)],
        }))}
        emptyNotice={forAgents ? t.agentsEmpty : t.usersEmpty}
        truncated={truncated}
        busy={busy}
        onApply={applyByKey}
        addHeading={forAgents ? t.addAgentHeading : t.addUserHeading}
        addTarget={
          chosen && chosenSubject
            ? { key: subjectKey(chosenSubject), name: chosen.label, scopes: server.scopes }
            : undefined
        }
        addDisabled={server.state !== 'active'}
        onAdded={() => setChosen(null)}
        addFields={
          <>
            <div className="space-y-1">
              <Label htmlFor={`${audience}-kind`}>{t.subjectKind}</Label>
              <Select
                id={`${audience}-kind`}
                value={kind}
                disabled={busy}
                onValueChange={(next) => {
                  setKind(next as McpSubject['type'])
                  setChosen(null)
                }}
                options={kinds.map((value) => ({ value, label: kindLabels[value] }))}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor={`${audience}-subject`}>{t.subjectName}</Label>
              <RemoteSearchSelect
                key={kind}
                id={`${audience}-subject`}
                aria-label={t.subjectName}
                value={chosen?.value ?? ''}
                selectedOption={chosen ?? undefined}
                disabled={busy}
                onValueChange={(_, option) => setChosen(option)}
                search={searchSubjects}
              />
            </div>
          </>
        }
      />
    </section>
  )
}
