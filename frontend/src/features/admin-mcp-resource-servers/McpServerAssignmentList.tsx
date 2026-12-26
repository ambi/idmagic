import { Alert } from '../../components/ui/alert'
import { useDictionary } from '../../lib/i18n'
import { mcpAssignments, subjectKey } from '../../lib/mcpAccess'
import type { McpResourceServer, RelationTuple } from '../../types'
import {
  McpAssignmentRangeNotes,
  registeredScopes,
} from '../mcp-assignments/McpAssignmentRangeField'
import { mcpAssignmentsDictionary } from '../mcp-assignments/mcpAssignments.i18n'
import { adminMcpResourceServerDetailDictionary } from './AdminMcpResourceServerDetailPage.i18n'
import {
  type AssignmentAudience,
  type McpServerSubjects,
  useMcpServerSubjects,
} from './mcpServerSubjects'

// McpServerAssignmentList は、MCP サーバーを使える一方の区分の主体を参照だけで示す (REQ-OAUTH2-119)。
export function McpServerAssignmentList({
  audience,
  server,
  tuples,
  truncated,
  ...subjects
}: McpServerSubjects & {
  audience: AssignmentAudience
  server: McpResourceServer
  tuples: RelationTuple[]
  truncated: boolean
}) {
  const t = useDictionary(adminMcpResourceServerDetailDictionary)
  const labels = useDictionary(mcpAssignmentsDictionary)
  const forAgents = audience === 'agents'
  const { kindLabels, nameOf, inAudience } = useMcpServerSubjects({ audience, server, ...subjects })
  const assignments = mcpAssignments(tuples, server.id).filter((item) => inAudience(item.subject))
  const headingID = `${audience}-assignments`
  return (
    <section className="space-y-3" aria-labelledby={headingID}>
      <h2 id={headingID} className="text-lg font-semibold">
        {forAgents ? t.agentsHeading : t.usersHeading}
      </h2>
      <p className="text-sm text-slate-600">{forAgents ? t.agentsHelp : t.usersHelp}</p>
      {forAgents && subjects.wagProviders === null ? (
        <Alert variant="destructive">{t.wagNamesUnavailable}</Alert>
      ) : null}
      {truncated ? <Alert variant="destructive">{t.listTruncated}</Alert> : null}
      {assignments.length === 0 ? (
        <p className="text-sm">{forAgents ? t.agentsEmpty : t.usersEmpty}</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead>
              <tr>
                {[t.subjectKind, t.subjectName, labels.scopes].map((label) => (
                  <th key={label} className="p-2">
                    {label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {assignments.map(({ subject, range }) => (
                <tr key={subjectKey(subject)} className="border-t align-top">
                  <td className="p-2">{kindLabels[subject.type]}</td>
                  <td className="p-2">{nameOf(subject)}</td>
                  <td className="p-2">
                    <code>{registeredScopes(range, server.scopes).join(' ')}</code>
                    <McpAssignmentRangeNotes range={range} scopes={server.scopes} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
