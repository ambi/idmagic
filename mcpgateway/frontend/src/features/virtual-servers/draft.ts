import type { Aggregation, Member, Upstream } from '../../api'
import type { Translate } from '../../lib/i18n'
import { knownTools } from '../../lib/tools'

/** MemberDraft は、一つの MCP サーバーを載せるかと、載せるツールである。 */
export type MemberDraft = {
  server: Upstream
  included: boolean
  range: 'all' | 'some'
  known: string[]
  chosen: string[]
}

export const toMemberDraft = (server: Upstream, aggregation?: Aggregation): MemberDraft => {
  const member = aggregation?.members.find((other) => other.upstream_path === server.path)
  const chosen = member?.tools ?? []
  return {
    server,
    included: Boolean(member),
    range: member?.tools ? 'some' : 'all',
    known: [...new Set([...knownTools(server), ...chosen])],
    chosen,
  }
}

/** cannotCombine は、承認かトークンの交換を使うために、まとめられない MCP サーバーかを返す。 */
export const cannotCombine = (server: Upstream): boolean =>
  Boolean(server.downstream_resource) ||
  Object.values(server.tools ?? {}).some(
    (rule) => rule.require_approval || rule.require_approval_when,
  )

/** toMembers は、入力を保存する一覧にする。選択が足りなければ、理由を投げる。 */
export function toMembers(drafts: MemberDraft[], t: Translate): Member[] {
  const members = drafts
    .filter((draft) => draft.included)
    .map(({ server, range, chosen }): Member => {
      if (range === 'all') return { upstream_path: server.path }
      if (chosen.length === 0)
        throw new Error(
          t(
            `Choose the tools of “${server.path}”.`,
            `「${server.path}」のツールを選んでください。`,
          ),
        )
      return { upstream_path: server.path, tools: chosen }
    })
  if (members.length === 0)
    throw new Error(t('Choose at least one MCP server.', 'MCP サーバーを一つ以上選んでください。'))
  return members
}
