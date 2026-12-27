import type { AdminUserResponse, AgentSummaryResponse, GroupSummaryResponse } from '../../types'
import { useDictionary } from '../../lib/i18n'
import { type McpSubject, subjectKey } from '../../lib/mcpAccess'
import { adminMcpResourceServerDetailDictionary } from './AdminMcpResourceServerDetailPage.i18n'

// AssignmentAudience は一覧の区分である。users は「使えるユーザー」（ユーザーと人の Group）、
// agents は「使えるエージェント」（Agent とエージェントの Group）を扱う (REQ-OAUTH2-119)。
export type AssignmentAudience = 'users' | 'agents'

// McpServerSubjects は、割当の主体の名前と種別を引く一覧である。
export type McpServerSubjects = {
  users: AdminUserResponse[]
  groups: GroupSummaryResponse[]
  agents: AgentSummaryResponse[]
}

// useMcpServerSubjects は、割当の主体を一覧の区分に分け、種類と名前を表示の文言にする。
// chosenNames は、一覧が引けない主体の、画面で選んだ名前である。
export function useMcpServerSubjects({
  audience,
  users,
  groups,
  agents,
  chosenNames,
}: McpServerSubjects & {
  audience: AssignmentAudience
  chosenNames?: Map<string, string>
}) {
  const t = useDictionary(adminMcpResourceServerDetailDictionary)
  const forAgents = audience === 'agents'
  const names: Record<McpSubject['type'], Map<string, string>> = {
    user: new Map(users.map((user) => [user.id, user.preferred_username])),
    group: new Map(groups.map((group) => [group.id, group.name])),
    agent: new Map(agents.map((agent) => [agent.id, agent.name])),
  }
  const kindLabels: Record<McpSubject['type'], string> = {
    user: t.kindUser,
    group: forAgents ? t.kindAgentGroup : t.kindUserGroup,
    agent: t.kindAgent,
  }
  const agentGroupIDs = new Set(
    groups.filter((group) => group.member_type === 'agent').map((group) => group.id),
  )
  return {
    kindLabels,
    nameOf: (subject: McpSubject) =>
      chosenNames?.get(subjectKey(subject)) ?? names[subject.type].get(subject.id) ?? subject.id,
    // 画面で追加した Group は、名前を引く一覧になくても、追加した区分に残す。
    inAudience: (subject: McpSubject) =>
      subject.type === 'group'
        ? chosenNames?.has(subjectKey(subject)) || agentGroupIDs.has(subject.id) === forAgents
        : (subject.type !== 'user') === forAgents,
  }
}
