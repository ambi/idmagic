import type { WagProvider } from '../../api/wag'
import type { SearchSelectOption } from '../../components/ui/combobox'
import { useDictionary } from '../../lib/i18n'
import { type McpSubject, WAG_POLICY_SUBJECT_TYPE, subjectKey } from '../../lib/mcpAccess'
import type { AdminAgent, AdminGroup, AdminUser, McpResourceServer } from '../../types'
import { adminMcpResourceServerDetailDictionary } from './AdminMcpResourceServerDetailPage.i18n'

// AssignmentAudience は一覧の区分である。users は「使えるユーザー」（ユーザーと人の Group）、
// agents は「使えるエージェント」（Agent、エージェントの Group、WAG の発行ポリシー）を扱う (REQ-OAUTH2-119)。
export type AssignmentAudience = 'users' | 'agents'

// McpServerSubjects は、割当の主体の名前と種別を引く一覧である。
export type McpServerSubjects = {
  users: AdminUser[]
  groups: AdminGroup[]
  agents: AdminAgent[]
  // null は WAG 発行ポリシーを取得できなかったことを表す。
  wagProviders: WagProvider[] | null
}

// wagPolicyOptions は、MCP サーバーの resource を宛先とする発行ポリシーを、発行元の名前とクレーム条件で示す。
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

// useMcpServerSubjects は、割当の主体を一覧の区分に分け、種類と名前を表示の文言にする。
// chosenNames は、一覧が引けない主体の、画面で選んだ名前である。
export function useMcpServerSubjects({
  audience,
  server,
  users,
  groups,
  agents,
  wagProviders,
  chosenNames,
}: McpServerSubjects & {
  audience: AssignmentAudience
  server: McpResourceServer
  chosenNames?: Map<string, string>
}) {
  const t = useDictionary(adminMcpResourceServerDetailDictionary)
  const forAgents = audience === 'agents'
  const wagOptions = wagPolicyOptions(wagProviders ?? [], server.resource, t.wagNoConditions)
  const names: Record<McpSubject['type'], Map<string, string>> = {
    user: new Map(users.map((user) => [user.id, user.preferred_username])),
    group: new Map(groups.map((group) => [group.id, group.name])),
    agent: new Map(agents.map((agent) => [agent.id, agent.name])),
    [WAG_POLICY_SUBJECT_TYPE]: new Map(wagOptions.map((option) => [option.value, option.label])),
  }
  const kindLabels: Record<McpSubject['type'], string> = {
    user: t.kindUser,
    group: forAgents ? t.kindAgentGroup : t.kindUserGroup,
    agent: t.kindAgent,
    [WAG_POLICY_SUBJECT_TYPE]: t.kindWagPolicy,
  }
  const agentGroupIDs = new Set(
    groups.filter((group) => group.member_type === 'agent').map((group) => group.id),
  )
  return {
    wagOptions,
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
