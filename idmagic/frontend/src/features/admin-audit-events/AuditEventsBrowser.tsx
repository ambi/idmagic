import type { AdminAuditEventResponse, AuditEventSearchOptionsResponse } from '../../types'
import { Select } from '@/components/ui/select'
import { IconPlus, IconRefresh, IconSearch, IconTrash } from '@tabler/icons-react'
import { type FormEvent, useEffect, useId, useState } from 'react'
import { ResourceListToolbar } from '../../components/ResourceListToolbar'
import { RowSelectButton } from '../../components/RowSelectButton'
import {
  type AdminAuditEventCategory,
  type AdminAuditEventPage,
  type AdminAuditEventsSearchParams,
  AuthenticationAPIError,
  type AuditExportClient,
} from '../../api'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { PageNavigation, type PageNavigationData } from '../../components/ui/page-navigation'
import { Toast } from '../../components/ui/toast'
import { createFormatters, useDictionary, useLocale } from '../../lib/i18n'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import { friendlyEventName } from './eventNames'
import {
  adminAuditEventsDictionary,
  type AdminAuditEventsDictionary,
} from './AdminAuditEventsPage.i18n'
import { AuditExportPanel } from './AuditExportPanel'

// 「誰を検索するか」を含むすべての検索条件を1つの一覧に統一する。quick.* は
// registry の filter attribute ではなく、トップレベル query param (category/sub/username) へ
// 変換される疑似フィールド。それ以外は既存の registry allowlist の filter[] へ変換される。
type AuditFilterField =
  | 'quick.category'
  | 'quick.actor_id'
  | 'quick.username'
  | 'actor.username'
  | 'client.ip'
  | 'event.type'
  | 'outcome'
  | 'target.id'
  | 'session.id'
  | 'actor.type'
  | 'agent.id'
  | 'delegation.actor'
  | 'delegation.depth'
  | 'delegation.mode'

// 委譲の軸。エージェントが利用者を代行した操作を、利用者本人の操作と区別して引く。
const DELEGATION_FIELDS: AuditFilterField[] = [
  'actor.type',
  'agent.id',
  'delegation.actor',
  'delegation.depth',
  'delegation.mode',
]

type AuditFilterRow = {
  id: number
  field: AuditFilterField
  value: string
}

function auditFilterFields(
  t: AdminAuditEventsDictionary,
): Array<{ value: AuditFilterField; label: string; placeholder?: string }> {
  return [
    { value: 'quick.category', label: t.eventCategoryFieldLabel },
    {
      value: 'quick.actor_id',
      label: t.actorUserIdFieldLabel,
      placeholder: t.actorUserIdFieldPlaceholder,
    },
    {
      value: 'quick.username',
      label: t.actorUsernameFieldLabel,
      placeholder: t.actorUsernameFieldPlaceholder,
    },
    {
      value: 'actor.username',
      label: t.filterFieldUsername,
      placeholder: t.filterFieldUsernamePlaceholder,
    },
    { value: 'client.ip', label: t.filterFieldIp, placeholder: t.filterFieldIpPlaceholder },
    { value: 'event.type', label: t.filterFieldEventType },
    { value: 'outcome', label: t.filterFieldOutcome },
    {
      value: 'target.id',
      label: t.filterFieldTargetUser,
      placeholder: t.filterFieldTargetUserPlaceholder,
    },
    {
      value: 'session.id',
      label: t.filterFieldSession,
      placeholder: t.filterFieldSessionPlaceholder,
    },
    { value: 'actor.type', label: t.filterFieldActorType },
    {
      value: 'agent.id',
      label: t.filterFieldAgentId,
      placeholder: t.filterFieldAgentIdPlaceholder,
    },
    {
      value: 'delegation.actor',
      label: t.filterFieldDelegationActor,
      placeholder: t.filterFieldDelegationActorPlaceholder,
    },
    {
      value: 'delegation.depth',
      label: t.filterFieldDelegationDepth,
      placeholder: t.filterFieldDelegationDepthPlaceholder,
    },
    { value: 'delegation.mode', label: t.filterFieldDelegationMode },
  ]
}

const FAIL_TYPES = new Set(['AuthenticationFailed', 'MfaChallengeFailed'])
const AGGREGATED_TYPES = new Set(['AuthenticationEventAggregated', 'LoginThrottled'])
const AUTH_TYPES = new Set([
  'UserAuthenticated',
  'MfaChallengeIssued',
  'MfaChallengeSucceeded',
  'BackupCodeConsumed',
  'SessionEnded',
  'FederatedAuthenticated',
  'SessionImpersonationStarted',
  'SessionImpersonationEnded',
  ...FAIL_TYPES,
  ...AGGREGATED_TYPES,
])

type EventKind = 'success' | 'fail' | 'aggregated'

function authEventKind(type: string): EventKind | null {
  if (!AUTH_TYPES.has(type)) return null
  if (FAIL_TYPES.has(type)) return 'fail'
  if (AGGREGATED_TYPES.has(type)) return 'aggregated'
  return 'success'
}

const KIND_BADGE: Record<EventKind, string> = {
  success: 'bg-emerald-50 text-emerald-700',
  fail: 'bg-rose-50 text-rose-700',
  aggregated: 'bg-amber-50 text-amber-700',
}

function kindLabel(kind: EventKind, t: AdminAuditEventsDictionary): string {
  return { success: t.kindSuccess, fail: t.kindFail, aggregated: t.kindAggregated }[kind]
}

const DEFAULT_OUTCOME_CHOICES = ['success', 'failure']
const DEFAULT_ACTOR_TYPE_CHOICES = ['user', 'agent']
const DEFAULT_DELEGATION_MODE_CHOICES = ['direct', 'autonomous', 'on_behalf_of']

function outcomeLabel(value: string, t: AdminAuditEventsDictionary): string {
  if (value === 'success') return t.outcomeSuccessOption
  if (value === 'failure') return t.outcomeFailureOption
  return value
}

function actorTypeLabel(value: string, t: AdminAuditEventsDictionary): string {
  if (value === 'user') return t.actorTypeUserOption
  if (value === 'agent') return t.actorTypeAgentOption
  return value
}

function delegationModeLabel(value: string, t: AdminAuditEventsDictionary): string {
  if (value === 'direct') return t.delegationModeDirectOption
  if (value === 'autonomous') return t.delegationModeAutonomousOption
  if (value === 'on_behalf_of') return t.delegationModeOnBehalfOfOption
  return value
}

// 監査イベントの payload から委譲チェーンを読み出す。チェーンを持たないイベント
// (この軸が追加される前の記録を含む) では undefined を返す。
type DelegationChain = {
  participants: string[]
  depth?: number
  mode?: string
  agentId?: string
}

function delegationChainOf(event: AdminAuditEventResponse | null): DelegationChain | undefined {
  const payload = event?.payload as Record<string, unknown> | undefined
  if (!payload) return undefined
  const raw = payload.actorChain
  const participants = Array.isArray(raw)
    ? raw.filter((v): v is string => typeof v === 'string')
    : []
  const depth = typeof payload.delegationDepth === 'number' ? payload.delegationDepth : undefined
  const mode = typeof payload.delegationMode === 'string' ? payload.delegationMode : undefined
  const agentId = typeof payload.agentId === 'string' ? payload.agentId : undefined
  if (participants.length === 0 && depth === undefined && mode === undefined) return undefined
  return { participants, depth, mode, agentId }
}

// datetime-local 入力は timezone を持たないローカル時刻表記を要求する。API 用 ISO 文字列
// (buildQuery が new Date(after).toISOString() で生成) を、URL 経由で受け取った検索条件から
// フォームへ復元する際はローカル時刻へ戻す。
function isoToDatetimeLocal(iso?: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

// URL query (category / sub / username / filter[]) を検索条件一覧の行へ復元する。
// トップレベル query param もすべて同じ一覧の行として表示し、UI 上の置き場所を1つに統一する。
function filtersFromSearch(search?: AdminAuditEventsSearchParams): AuditFilterRow[] {
  const rows: AuditFilterRow[] = []
  let nextID = 1
  if (search?.category) rows.push({ id: nextID++, field: 'quick.category', value: search.category })
  if (search?.sub) rows.push({ id: nextID++, field: 'quick.actor_id', value: search.sub })
  if (search?.username) rows.push({ id: nextID++, field: 'quick.username', value: search.username })
  for (const raw of search?.filter ?? []) {
    const firstColon = raw.indexOf(':')
    const secondColon = raw.indexOf(':', firstColon + 1)
    const field = (firstColon >= 0 ? raw.slice(0, firstColon) : raw) as AuditFilterField
    const value = secondColon >= 0 ? raw.slice(secondColon + 1) : ''
    rows.push({ id: nextID++, field, value })
  }
  if (rows.length === 0) rows.push({ id: 1, field: 'quick.category', value: '' })
  return rows
}

// AuditEventsBrowser は監査イベントの検索フォーム、一覧、詳細、エクスポートを持つ。
//
// 権限判断はここに無い。どのテナントを扱うかは呼び出し側が渡す listEvents と exportClient が
// 決め、この部品は結果を描くだけである。範囲を切り替える入力も持たない。
export function AuditEventsBrowser({
  events: initial,
  pagination,
  previousCursor = null,
  nextCursor: initialNextCursor,
  search,
  searchOptions,
  listEvents,
  exportClient,
  csrfToken,
  onSearch,
  onPage,
  cursorReset = false,
  initialError,
}: {
  events: AdminAuditEventResponse[]
  pagination?: Omit<PageNavigationData, 'nextCursor' | 'previousCursor'>
  previousCursor?: string | null
  nextCursor: string | null
  search?: AdminAuditEventsSearchParams
  searchOptions?: AuditEventSearchOptionsResponse
  listEvents: (query: AdminAuditEventsSearchParams) => Promise<AdminAuditEventPage>
  exportClient: AuditExportClient
  csrfToken: string
  onSearch?: (search: AdminAuditEventsSearchParams) => void
  onPage?: (cursor: string | null) => void
  cursorReset?: boolean
  // 初期表示 (loader) 側の取得失敗。URL の検索条件が壊れていてもページ自体は表示し、
  // ページ内のエラー表示に留める。
  initialError?: string
}) {
  const rowID = useId()
  const [events, setEvents] = useState(initial)
  const [page, setPage] = useState(pagination)
  const [selected, setSelected] = useState<AdminAuditEventResponse | null>(initial[0] ?? null)
  const [after, setAfter] = useState(isoToDatetimeLocal(search?.after))
  const [before, setBefore] = useState(isoToDatetimeLocal(search?.before))
  const [limit, setLimit] = useState(search?.limit !== undefined ? String(search.limit) : '100')
  const [filters, setFilters] = useState<AuditFilterRow[]>(filtersFromSearch(search))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(initialError ?? '')
  const [notice, setNotice] = useState('')
  const t = useDictionary(adminAuditEventsDictionary)
  const tCommon = useDictionary(commonDictionary)
  const { locale } = useLocale()

  // URL の検索結果だけを同期し、進行中のエクスポートは検索の更新をまたいで保つ。
  useEffect(() => {
    setEvents(initial)
    setPage(pagination)
    setSelected(initial[0] ?? null)
    setAfter(isoToDatetimeLocal(search?.after))
    setBefore(isoToDatetimeLocal(search?.before))
    setLimit(search?.limit !== undefined ? String(search.limit) : '100')
    setFilters(filtersFromSearch(search))
    setError(initialError ?? '')
  }, [initial, pagination, search, initialError])

  useEffect(() => {
    if (cursorReset) setNotice(tCommon.cursorResetNotice)
  }, [cursorReset, tCommon.cursorResetNotice])

  const eventTypeChoices = searchOptions?.event_types ?? []
  const outcomeChoices = searchOptions?.outcomes ?? DEFAULT_OUTCOME_CHOICES
  const actorTypeChoices = searchOptions?.actor_types ?? DEFAULT_ACTOR_TYPE_CHOICES
  const delegationModeChoices = searchOptions?.delegation_modes ?? DEFAULT_DELEGATION_MODE_CHOICES
  const delegationSelected = filters.some((row) => DELEGATION_FIELDS.includes(row.field))
  const delegationChain = delegationChainOf(selected)

  function buildQuery(): AdminAuditEventsSearchParams {
    const parsedLimit = limit.trim() ? Number.parseInt(limit, 10) : undefined
    const query: AdminAuditEventsSearchParams = {
      after: after.trim() ? new Date(after).toISOString() : undefined,
      before: before.trim() ? new Date(before).toISOString() : undefined,
      limit: Number.isFinite(parsedLimit) ? parsedLimit : undefined,
    }
    const filterExprs: string[] = []
    for (const row of filters) {
      const value = row.value.trim()
      if (!value) continue
      switch (row.field) {
        case 'quick.category':
          query.category = value as AdminAuditEventCategory
          break
        case 'quick.actor_id':
          query.sub = value
          break
        case 'quick.username':
          query.username = value
          break
        default:
          filterExprs.push(`${row.field}:eq:${value}`)
      }
    }
    query.filter = filterExprs
    return query
  }

  function addFilter() {
    setFilters((current) => [...current, { id: Date.now(), field: 'event.type', value: '' }])
  }

  function updateFilter(id: number, patch: Partial<Omit<AuditFilterRow, 'id'>>) {
    setFilters((current) => current.map((row) => (row.id === id ? { ...row, ...patch } : row)))
  }

  function removeFilter(id: number) {
    setFilters((current) =>
      current.length === 1
        ? [{ ...current[0], value: '' }]
        : current.filter((row) => row.id !== id),
    )
  }

  async function handleQuery(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setBusy(true)
    setError('')
    const query = buildQuery()
    onSearch?.(query)
    try {
      const next = await listEvents(query)
      setEvents(next.events)
      setPage(next)
      setSelected(next.events[0] ?? null)
    } catch (cause) {
      setError(
        cause instanceof AuthenticationAPIError ? cause.message : t.auditEventsFetchFailedError,
      )
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <ResourceListToolbar
        total={page?.totalItems}
        displayed={events.length}
        busy={busy}
        onRefresh={async () => {
          const next = await listEvents(search ?? {})
          setEvents(next.events)
          setPage(next)
          setSelected(next.events[0] ?? null)
        }}
      />
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />

      <Card className="p-5">
        <form onSubmit={handleQuery} className="grid gap-4 lg:grid-cols-3">
          <Field label={t.startDateFieldLabel}>
            <Input type="datetime-local" value={after} onChange={(e) => setAfter(e.target.value)} />
          </Field>
          <Field label={t.endDateFieldLabel}>
            <Input
              type="datetime-local"
              value={before}
              onChange={(e) => setBefore(e.target.value)}
            />
          </Field>
          <Field label={t.maxCountFieldLabel}>
            <Input
              type="number"
              min={1}
              max={1000}
              value={limit}
              onChange={(e) => setLimit(e.target.value)}
            />
          </Field>
          <div className="grid gap-3 lg:col-span-3">
            <div className="flex items-center justify-between gap-3">
              <Label className="text-xs font-semibold uppercase tracking-wide text-slate-500">
                {t.searchAttributesLabel}
              </Label>
              <Button type="button" variant="ghost" onClick={addFilter} disabled={busy}>
                <IconPlus size={16} aria-hidden="true" />
                {t.addCondition}
              </Button>
            </div>
            <p className="text-xs text-slate-500">{t.searchAttributesHint}</p>
            {delegationSelected ? (
              <p className="text-xs text-slate-500">{t.delegationAxesHint}</p>
            ) : null}
            <div className="grid gap-2">
              {filters.map((filter) => {
                const fields = auditFilterFields(t)
                const selectedField =
                  fields.find((field) => field.value === filter.field) ?? fields[0]
                return (
                  <div
                    key={filter.id}
                    className="grid gap-2 rounded-md border border-slate-200 p-2 sm:grid-cols-[190px_minmax(0,1fr)_40px]"
                  >
                    <Select
                      aria-label={t.searchAttributesLabel}
                      value={filter.field}
                      onValueChange={(next) =>
                        updateFilter(filter.id, {
                          field: next as AuditFilterField,
                          value: '',
                        })
                      }
                      options={fields.map((field) => ({ value: field.value, label: field.label }))}
                    />
                    {filter.field === 'quick.category' ? (
                      <Select
                        aria-label={selectedField.label}
                        value={filter.value}
                        onValueChange={(next) => updateFilter(filter.id, { value: next })}
                        options={[
                          { value: '', label: t.allEventsOption },
                          {
                            label: t.authenticationGroupLabel,
                            options: [
                              { value: 'authentication', label: t.authenticationAllOption },
                              { value: 'success', label: t.kindSuccess },
                              { value: 'fail', label: t.kindFail },
                              { value: 'aggregated', label: t.authAggregatedOption },
                            ],
                          },
                          {
                            label: t.adminOperationsGroupLabel,
                            options: [
                              { value: 'user', label: t.userManagementOption },
                              { value: 'group', label: t.groupManagementOption },
                              { value: 'client', label: t.clientManagementOption },
                              { value: 'consent', label: t.consentOption },
                              { value: 'token', label: t.tokenFlowOption },
                              { value: 'tenant', label: t.tenantManagementOption },
                              { value: 'key', label: t.signingKeyOption },
                            ],
                          },
                        ]}
                      />
                    ) : filter.field === 'event.type' ? (
                      <Select
                        aria-label={selectedField.label}
                        value={filter.value}
                        onValueChange={(next) => updateFilter(filter.id, { value: next })}
                        options={[
                          { value: '', label: t.filterFieldAnyOption },
                          ...eventTypeChoices.map((choice) => ({
                            value: choice,
                            label: friendlyEventName(choice, locale),
                          })),
                        ]}
                      />
                    ) : filter.field === 'outcome' ? (
                      <Select
                        aria-label={selectedField.label}
                        value={filter.value}
                        onValueChange={(next) => updateFilter(filter.id, { value: next })}
                        options={[
                          { value: '', label: t.filterFieldAnyOption },
                          ...outcomeChoices.map((choice) => ({
                            value: choice,
                            label: outcomeLabel(choice, t),
                          })),
                        ]}
                      />
                    ) : filter.field === 'actor.type' ? (
                      <Select
                        aria-label={selectedField.label}
                        value={filter.value}
                        onValueChange={(next) => updateFilter(filter.id, { value: next })}
                        options={[
                          { value: '', label: t.filterFieldAnyOption },
                          ...actorTypeChoices.map((choice) => ({
                            value: choice,
                            label: actorTypeLabel(choice, t),
                          })),
                        ]}
                      />
                    ) : filter.field === 'delegation.mode' ? (
                      <Select
                        aria-label={selectedField.label}
                        value={filter.value}
                        onValueChange={(next) => updateFilter(filter.id, { value: next })}
                        options={[
                          { value: '', label: t.filterFieldAnyOption },
                          ...delegationModeChoices.map((choice) => ({
                            value: choice,
                            label: delegationModeLabel(choice, t),
                          })),
                        ]}
                      />
                    ) : (
                      <Input
                        className="h-9"
                        value={filter.value}
                        onChange={(e) => updateFilter(filter.id, { value: e.target.value })}
                        placeholder={selectedField.placeholder}
                      />
                    )}
                    <Button
                      type="button"
                      variant="ghost"
                      className="h-9 w-9 px-0"
                      onClick={() => removeFilter(filter.id)}
                      disabled={busy}
                      aria-label={t.removeConditionAria}
                    >
                      <IconTrash size={16} aria-hidden="true" />
                    </Button>
                  </div>
                )
              })}
            </div>
          </div>
          <div className="flex items-end gap-2 lg:col-span-3">
            <Button type="submit" disabled={busy}>
              <IconSearch size={16} aria-hidden="true" />
              {t.filterAction}
            </Button>
          </div>
        </form>
      </Card>

      <AuditExportPanel client={exportClient} csrfToken={csrfToken} query={buildQuery} />

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_420px]">
        <Card className="overflow-hidden">
          <table className="w-full text-sm">
            <thead className="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th className="px-4 py-3">{t.tableHeaderOccurredAt}</th>
                <th className="px-4 py-3">{t.tableHeaderType}</th>
                <th className="px-4 py-3">{t.tableHeaderTenant}</th>
              </tr>
            </thead>
            <tbody>
              {events.length === 0 ? (
                <tr>
                  <td colSpan={3} className="px-4 py-12 text-center text-sm text-slate-500">
                    {t.noMatchingEventsNotice}
                  </td>
                </tr>
              ) : null}
              {events.map((e, index) => (
                <tr
                  key={e.id}
                  onClick={() => setSelected(e)}
                  className={`cursor-pointer border-t border-slate-100 hover:bg-slate-50 ${
                    selected?.id === e.id ? 'bg-accent' : ''
                  }`}
                >
                  <td className="px-4 py-3 font-mono text-xs">
                    {/* 日時だけでは同じ時刻のイベントを聞き分けられないので、名前に種類も含める。 */}
                    <RowSelectButton
                      id={`${rowID}-time-${index}`}
                      aria-labelledby={`${rowID}-time-${index} ${rowID}-type-${index}`}
                      selected={selected?.id === e.id}
                      onSelect={() => setSelected(e)}
                    >
                      {formatDate(e.occurred_at, locale)}
                    </RowSelectButton>
                  </td>
                  <td className="px-4 py-3" id={`${rowID}-type-${index}`}>
                    <span className="inline-flex items-center gap-2">
                      {authEventKind(e.type) ? (
                        <span
                          className={`rounded px-2 py-0.5 text-xs font-medium ${KIND_BADGE[authEventKind(e.type) as EventKind]}`}
                        >
                          {kindLabel(authEventKind(e.type) as EventKind, t)}
                        </span>
                      ) : null}
                      {friendlyEventName(e.type, locale)}
                    </span>
                  </td>
                  <td className="px-4 py-3 font-mono text-xs">{e.tenant_id}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {onPage ? (
            <PageNavigation
              {...page}
              previousCursor={previousCursor}
              nextCursor={initialNextCursor}
              onNavigate={onPage}
            />
          ) : null}
        </Card>

        <Card className="p-5">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold text-slate-700">{t.payloadHeading}</h2>
            {selected ? (
              <Button
                variant="ghost"
                onClick={() =>
                  navigator.clipboard?.writeText(JSON.stringify(selected.payload, null, 2))
                }
                aria-label={t.copyPayloadAria}
              >
                <IconRefresh size={14} aria-hidden="true" />
                {t.copy}
              </Button>
            ) : null}
          </div>
          {selected ? (
            <>
              <dl className="mt-4 grid grid-cols-[80px_minmax(0,1fr)] gap-y-2 text-xs">
                <dt className="text-slate-500">{t.idLabel}</dt>
                <dd className="break-all font-mono">{selected.id}</dd>
                <dt className="text-slate-500">{t.tableHeaderType}</dt>
                <dd>{friendlyEventName(selected.type, locale)}</dd>
                <dt className="text-slate-500">{t.tableHeaderTenant}</dt>
                <dd className="font-mono">{selected.tenant_id}</dd>
                <dt className="text-slate-500">{t.dateTimeLabel}</dt>
                <dd>{formatDate(selected.occurred_at, locale)}</dd>
              </dl>
              {delegationChain ? (
                <DelegationChainView
                  chain={delegationChain}
                  t={t}
                  onSearchParticipant={(participant) =>
                    setFilters([{ id: Date.now(), field: 'delegation.actor', value: participant }])
                  }
                />
              ) : null}
              <pre className="mt-4 max-h-[420px] overflow-auto rounded-md bg-slate-950 p-3 text-xs text-slate-50">
                {JSON.stringify(selected.payload, null, 2)}
              </pre>
            </>
          ) : (
            <p className="mt-4 text-sm text-slate-500">{t.selectEventPrompt}</p>
          )}
        </Card>
      </div>
    </>
  )
}

// 委譲チェーンを展開して表示する。参加者は外側 (現在の行為者) から内側へ並び、
// 最後が代行された主体である。参加者をクリックすると、その参加者がチェーンのどの段に
// いても引ける delegation.actor での絞り込みに切り替える。
function DelegationChainView({
  chain,
  t,
  onSearchParticipant,
}: {
  chain: DelegationChain
  t: AdminAuditEventsDictionary
  onSearchParticipant: (participant: string) => void
}) {
  return (
    <section className="mt-4 rounded-md border border-slate-200 p-3">
      <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-500">
        {t.delegationChainHeading}
      </h3>
      <dl className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-slate-600">
        {chain.mode ? (
          <div className="flex gap-1">
            <dt className="text-slate-500">{t.delegationChainModeLabel}</dt>
            <dd>{delegationModeLabel(chain.mode, t)}</dd>
          </div>
        ) : null}
        {chain.depth !== undefined ? (
          <div className="flex gap-1">
            <dt className="text-slate-500">{t.delegationChainDepthLabel}</dt>
            <dd className="font-mono">{chain.depth}</dd>
          </div>
        ) : null}
        {chain.agentId ? (
          <div className="flex gap-1">
            <dt className="text-slate-500">{t.delegationChainAgentLabel}</dt>
            <dd className="break-all font-mono">{chain.agentId}</dd>
          </div>
        ) : null}
      </dl>
      {chain.participants.length === 0 ? (
        <p className="mt-2 text-xs text-slate-500">{t.delegationChainAbsentNotice}</p>
      ) : (
        <ol className="mt-2 flex flex-wrap items-center gap-1 text-xs">
          {chain.participants.map((participant, index) => (
            <li key={participant} className="flex items-center gap-1">
              {index > 0 ? (
                <span className="text-slate-400">{t.delegationChainActingFor}</span>
              ) : null}
              <button
                type="button"
                onClick={() => onSearchParticipant(participant)}
                aria-label={`${t.delegationChainSearchAria}: ${participant}`}
                className="break-all rounded bg-slate-100 px-2 py-0.5 font-mono hover:bg-slate-200"
              >
                {participant}
              </button>
            </li>
          ))}
        </ol>
      )}
    </section>
  )
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="grid gap-1.5">
      <Label className="text-xs font-semibold uppercase tracking-wide text-slate-500">
        {label}
      </Label>
      {children}
    </div>
  )
}

function formatDate(value: string, locale: 'ja' | 'en'): string {
  try {
    return createFormatters(locale).formatDateTimeWithSeconds(value)
  } catch {
    return value
  }
}
