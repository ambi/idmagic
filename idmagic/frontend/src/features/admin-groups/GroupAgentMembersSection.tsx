import type { GroupAgentMemberResponse, GroupSummaryResponse } from '../../types'
import { IconUserMinus, IconUserPlus } from '@tabler/icons-react'
import { useEffect, useState } from 'react'
import {
  addAdminGroupAgentMember,
  AuthenticationAPIError,
  getAdminGroup,
  listAdminAgents,
  removeAdminGroupAgentMember,
  tenantURL,
} from '../../api'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { RemoteSearchSelect } from '../../components/ui/combobox'
import { useDictionary } from '../../lib/i18n'
import { adminGroupsDictionary } from './AdminGroupsPage.i18n'

// GroupAgentMembersSection は、エージェントの Group の成員を一覧し、追加と除外をする (REQ-IDMANAGEMENT-117)。
// エージェントの Group は手動の所属だけなので、CSV の取り込みと出力は出さない。
export function GroupAgentMembersSection({
  group,
  csrfToken,
  allowEditing = true,
}: {
  group: GroupSummaryResponse
  csrfToken: string
  allowEditing?: boolean
}) {
  const [members, setMembers] = useState<GroupAgentMemberResponse[]>([])
  const [addID, setAddID] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const t = useDictionary(adminGroupsDictionary)

  useEffect(() => {
    setError('')
    let cancelled = false
    void getAdminGroup(group.id).then((detail) => {
      if (!cancelled) setMembers(detail.agent_members ?? [])
    })
    return () => {
      cancelled = true
    }
  }, [group.id])

  async function withBusy(action: () => Promise<void>) {
    setBusy(true)
    setError('')
    try {
      await action()
      setMembers((await getAdminGroup(group.id)).agent_members ?? [])
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.genericOpError)
    } finally {
      setBusy(false)
    }
  }

  const memberIDs = new Set(members.map((member) => member.agent_id))
  // Agent の一覧 API は名前で検索できないので、取得した範囲を手元で絞り、停止済みとすでに成員の Agent を除く。
  const searchAddableAgents = async (query: string, limit: number) => {
    const needle = query.trim().toLowerCase()
    return (await listAdminAgents())
      .filter((agent) => agent.status !== 'killed' && !memberIDs.has(agent.id))
      .filter((agent) => agent.name.toLowerCase().includes(needle))
      .slice(0, limit)
      .map((agent) => ({ value: agent.id, label: agent.name }))
  }

  return (
    <section className="border-t border-slate-100 p-5">
      <h3 className="text-xs font-bold uppercase tracking-normal text-slate-400">
        {t.agentMembersHeading.replace('{count}', String(members.length))}
      </h3>
      {error ? (
        <Alert variant="destructive" className="mt-3">
          {error}
        </Alert>
      ) : null}
      <ul className="mt-3 grid gap-2">
        {members.map((member) => (
          <li
            key={member.agent_id}
            className="flex items-center justify-between rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm"
          >
            <a
              className="font-medium text-accent-foreground hover:underline"
              href={tenantURL(`/admin/agents/${encodeURIComponent(member.agent_id)}`)}
            >
              {member.name}
            </a>
            {allowEditing ? (
              <Button
                variant="ghost"
                className="text-rose-700 hover:bg-rose-50"
                disabled={busy}
                onClick={() =>
                  withBusy(() => removeAdminGroupAgentMember(csrfToken, group.id, member.agent_id))
                }
              >
                <IconUserMinus size={14} aria-hidden="true" />
                {t.removeMember}
              </Button>
            ) : null}
          </li>
        ))}
        {members.length === 0 ? (
          <li className="text-xs text-slate-400">{t.noAgentMembers}</li>
        ) : null}
      </ul>
      {allowEditing ? (
        <div className="mt-3 flex items-center gap-2">
          <RemoteSearchSelect
            value={addID}
            onValueChange={(value) => setAddID(value)}
            className="h-10 flex-1"
            placeholder={t.selectAgentPlaceholder}
            aria-label={t.selectAgentToAddAria}
            search={searchAddableAgents}
          />
          <Button
            className="h-10"
            disabled={busy || !addID}
            onClick={() =>
              withBusy(async () => {
                await addAdminGroupAgentMember(csrfToken, group.id, addID)
                setAddID('')
              })
            }
          >
            <IconUserPlus size={14} aria-hidden="true" />
            {t.add}
          </Button>
        </div>
      ) : null}
    </section>
  )
}
