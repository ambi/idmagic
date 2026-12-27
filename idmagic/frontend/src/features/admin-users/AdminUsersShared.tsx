import type {
  AdminUserResponse,
  AttributeValue,
  GroupSummaryResponse,
  SessionRecord,
  UserAttributeDef,
  UserGroupsResponse,
} from '../../types'
import {
  IconDeviceLaptop,
  IconShield,
  IconUserMinus,
  IconUserPlus,
  IconUsersGroup,
  IconX,
} from '@tabler/icons-react'
import { type ReactNode, useCallback, useEffect, useId, useState } from 'react'
import {
  addAdminGroupMember,
  AuthenticationAPIError,
  getAdminUserGroups,
  listAdminUserSessions,
  removeAdminGroupMember,
  revokeAdminUserSession,
  revokeAllAdminUserSessions,
  searchAdminGroupOptions,
  tenantURL,
} from '../../api'
import { Alert } from '../../components/ui/alert'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { Button } from '../../components/ui/button'
import { RemoteSearchSelect } from '../../components/ui/combobox'
import { useDictionary, useLocale } from '../../lib/i18n'
import {
  domainLabelsDictionary,
  type DomainLabelsDictionary,
} from '../../lib/i18n/domainLabels.i18n'
import { attributeGroupKey, attributeGroupTitle, cn } from '../../lib/utils'
import { REQUIRED_ACTIONS, requiredActionLabel } from '../../types'
import { adminUsersDictionary } from './AdminUsersPage.i18n'
import { daysUntil, formatDateTime, RoleList } from './AdminUsersPrimitives'

type AdminUsersDictionary = (typeof adminUsersDictionary)['ja']

export function attributeValueToText(value: AttributeValue): string {
  switch (value.type) {
    case 'string':
      return value.string ?? ''
    case 'date':
      return value.date ?? ''
    case 'number':
      return value.number?.toString() ?? ''
    case 'boolean':
      return value.boolean ? 'true' : 'false'
    case 'string_array':
      return (value.string_array ?? []).join(', ')
    default:
      return ''
  }
}

export function groupedAttributeDefs(defs: UserAttributeDef[], t: DomainLabelsDictionary) {
  const groups = new Map<ReturnType<typeof attributeGroupKey>, UserAttributeDef[]>()
  for (const def of defs) {
    const key = attributeGroupKey(def)
    groups.set(key, [...(groups.get(key) ?? []), def])
  }
  return (['profile', 'organization', 'custom'] as const)
    .map((key) => ({ key, title: attributeGroupTitle(key, t), defs: groups.get(key) ?? [] }))
    .filter((group) => group.defs.length > 0)
}

// onToggle が未指定のときは参照専用として描画する (一覧右ペイン / ユーザー詳細画面)。
// 変更操作はユーザー編集画面 (onToggle 指定) に一本化する。
export function UserRequiredActionsSection({
  user,
  busy,
  onToggle,
}: {
  user: AdminUserResponse
  busy: boolean
  onToggle?: (action: string, present: boolean) => void
}) {
  const active = new Set(user.required_actions ?? [])
  const tLabels = useDictionary(domainLabelsDictionary)
  const t = useDictionary(adminUsersDictionary)
  if (!onToggle) {
    const activeActions = REQUIRED_ACTIONS.filter((action) => active.has(action))
    return (
      <section>
        <h3 className="text-xs font-bold uppercase tracking-[0.1em] text-slate-400">
          {t.requiredActionsHeading}
        </h3>
        <p className="mt-1 text-xs text-slate-500">{t.requiredActionsDescription}</p>
        <div className="mt-3 flex flex-wrap gap-2">
          {activeActions.length === 0 ? (
            <span className="text-xs text-slate-400">{t.noRequiredActions}</span>
          ) : (
            activeActions.map((action) => (
              <span
                key={action}
                className="rounded-full border border-amber-300 bg-amber-50 px-3 py-1 text-xs font-medium text-amber-800"
              >
                {requiredActionLabel(action, tLabels)}
              </span>
            ))
          )}
        </div>
      </section>
    )
  }
  return (
    <section>
      <h3 className="text-xs font-bold uppercase tracking-[0.1em] text-slate-400">
        {t.requiredActionsHeading}
      </h3>
      <p className="mt-1 text-xs text-slate-500">{t.requiredActionsDescription}</p>
      <div className="mt-3 flex flex-wrap gap-2">
        {REQUIRED_ACTIONS.map((action) => {
          const present = active.has(action)
          return (
            <button
              key={action}
              type="button"
              disabled={busy}
              onClick={() => onToggle(action, present)}
              aria-pressed={present}
              className={cn(
                'rounded-full border px-3 py-1 text-xs font-medium transition-colors disabled:opacity-50',
                present
                  ? 'border-amber-300 bg-amber-50 text-amber-800 hover:bg-amber-100'
                  : 'border-slate-200 bg-white text-slate-500 hover:bg-slate-50',
              )}
            >
              {present ? '✓ ' : '+ '}
              {requiredActionLabel(action, tLabels)}
            </button>
          )
        })}
      </div>
    </section>
  )
}

// SectionVariant は「他コンテンツの下に積む sub-section」と「単独の card として
// 独立させる」の2通りの見出しレベルを切り替える。同じ AdminUser* section を、
// AdminUsersListPage (Profile section の下に積む一覧右ペイン) と
// AdminUserDetailPage (Profile/Attributes/Lifecycle と並ぶ独立カード) の
// 両方で見た目の階層を揃えて使い回すための共通 prop。
type SectionVariant = 'section' | 'card'

const sectionHeadingClassName: Record<SectionVariant, string> = {
  section: 'text-sm font-semibold text-slate-900',
  card: 'text-xs font-bold uppercase tracking-[0.1em] text-slate-400',
}

// UserGroups は ListUserGroups の結果を、ロールの節とグループの節が共有する形で持つ。
// グループの所属を変えるとロールの出どころも変わるため、両方の節が同じ取得を読む。
export type UserGroups = {
  data: UserGroupsResponse | null
  error: string
  reload: () => Promise<void>
}

export function useUserGroups(userId: string): UserGroups {
  const [data, setData] = useState<UserGroupsResponse | null>(null)
  const [error, setError] = useState('')
  const t = useDictionary(adminUsersDictionary)

  const reload = useCallback(async () => {
    try {
      setData(await getAdminUserGroups(userId))
      setError('')
    } catch (err) {
      setError(err instanceof AuthenticationAPIError ? err.message : t.groupFetchError)
    }
  }, [userId, t.groupFetchError])

  useEffect(() => {
    setData(null)
    void reload()
  }, [reload])

  return { data, error, reload }
}

export type UserRoleRow = {
  role: string
  direct: boolean
  groups: { id: string; name: string }[]
  additionalGroupCount: number
}

// userRoleRows は直接のロールと、グループから得たロールを一つの一覧にまとめる
// (REQ-IDMANAGEMENT-108)。直接かどうかは呼び出し側の directRoles で決める。編集中の
// 下書きでは、取得時の role_sources.direct が保存前の変更を反映しないためである。
export function userRoleRows(
  directRoles: string[],
  data: UserGroupsResponse | null,
  otherRoles: string[] = [],
): UserRoleRow[] {
  const sources = new Map(data?.role_sources?.map((source) => [source.role, source]))
  const fromGroups = [...sources.values()]
    .filter((source) => source.groups.length > 0 || source.additional_group_count > 0)
    .map((source) => source.role)
  const names = [...new Set([...directRoles, ...fromGroups, ...otherRoles])].sort()
  return names.map((role) => {
    const source = sources.get(role)
    return {
      role,
      direct: directRoles.includes(role),
      groups: source?.groups ?? [],
      additionalGroupCount: source?.additional_group_count ?? 0,
    }
  })
}

function groupURL(groupId: string) {
  return tenantURL(`/admin/groups?group=${encodeURIComponent(groupId)}`)
}

// membershipKindLabel は所属の種類を示す。外部から同期したグループは種類に関わらず
// 利用者の画面から外せないため、取り込み元を動的な規則より先に判定する。
function membershipKindLabel(group: GroupSummaryResponse, t: AdminUsersDictionary) {
  if (group.scim_source) return t.membershipExternal.replace('{source}', group.scim_source)
  return group.membership_type === 'dynamic' ? t.membershipDynamic : t.membershipManual
}

const sectionListClassName =
  'mt-3 divide-y divide-slate-100 rounded-xl border border-slate-200 bg-white px-3'
const sectionEmptyClassName =
  'mt-3 rounded-xl border border-dashed border-slate-200 px-3 py-2 text-xs text-slate-500'

function UserSectionHeading({
  id,
  title,
  icon: Icon,
  variant,
}: {
  id: string
  title: string
  icon: typeof IconShield
  variant: SectionVariant
}) {
  return (
    <div className="flex items-center justify-between">
      <h3 id={id} className={sectionHeadingClassName[variant]}>
        {title}
      </h3>
      <Icon size={18} className="text-slate-400" aria-hidden="true" />
    </div>
  )
}

// UserRolesSection は利用者のロールを出どころとともに一つの一覧で示す。
// onRemoveDirectRole を渡すと編集の文脈になり、直接のロールだけに外す操作を置く。
// グループから得たロールはグループで変えるため、外す操作の代わりにリンクを示す
// (REQ-IDMANAGEMENT-109)。children にはロールを加える入力を置く。
export function UserRolesSection({
  user,
  groups,
  variant = 'section',
  directRoles = user.roles ?? [],
  onRemoveDirectRole,
  children,
}: {
  user: AdminUserResponse
  groups: UserGroups
  variant?: SectionVariant
  directRoles?: string[]
  onRemoveDirectRole?: (role: string) => void
  children?: ReactNode
}) {
  const t = useDictionary(adminUsersDictionary)
  const headingId = useId()
  const editing = onRemoveDirectRole !== undefined
  // 参照の文脈では、出どころを取得する前も一覧の実効ロールを示す。
  const otherRoles = editing ? [] : (groups.data?.effective_roles ?? user.effective_roles ?? [])
  const rows = userRoleRows(directRoles, groups.data, otherRoles)
  const hasGroupRoles = rows.some((row) => row.groups.length > 0 || row.additionalGroupCount > 0)

  return (
    <section
      aria-labelledby={headingId}
      className={cn(variant === 'section' && 'border-t border-slate-200 pt-5')}
    >
      <UserSectionHeading
        id={headingId}
        title={t.rolesHeading}
        icon={IconShield}
        variant={variant}
      />
      {groups.error && (
        <Alert variant="destructive" className="mt-3">
          {groups.error}
        </Alert>
      )}
      {editing && hasGroupRoles && (
        <p className="mt-1 text-xs text-slate-500">{t.groupRoleEditHint}</p>
      )}
      {rows.length === 0 ? (
        <p className={sectionEmptyClassName}>{t.roleListEmpty}</p>
      ) : (
        <ul className={sectionListClassName}>
          {rows.map((row) => (
            <li key={row.role} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-2">
              <span className="font-mono text-xs font-semibold text-slate-900">{row.role}</span>
              <span className="flex flex-1 flex-wrap gap-x-2 text-xs text-slate-500">
                {row.direct && <span>{t.directRoleSource}</span>}
                {row.groups.map((group) => (
                  <a
                    key={group.id}
                    className="text-indigo-700 hover:underline"
                    href={groupURL(group.id)}
                  >
                    {group.name}
                  </a>
                ))}
                {row.additionalGroupCount > 0 && (
                  <span>
                    {t.additionalRoleGroups.replace('{count}', String(row.additionalGroupCount))}
                  </span>
                )}
              </span>
              {editing && row.direct && (
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t.removeRole.replace('{role}', row.role)}
                  onClick={() => onRemoveDirectRole(row.role)}
                >
                  <IconX aria-hidden="true" />
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {children && <div className="mt-3 grid gap-2">{children}</div>}
    </section>
  )
}

// UserGroupsSection は所属グループと所属の種類を示す。allowEditing=false は一覧右ペインと
// 詳細のような参照専用の文脈で使う。編集の文脈での追加と除外は保存を待たず即時に反映し、
// 反映後に groups を再取得してロールの節の出どころも更新する。
export function UserGroupsSection({
  user,
  csrfToken,
  groups,
  variant = 'section',
  allowEditing = true,
}: {
  user: AdminUserResponse
  csrfToken: string
  groups: UserGroups
  variant?: SectionVariant
  allowEditing?: boolean
}) {
  const [actionError, setActionError] = useState('')
  const [adding, setAdding] = useState(false)
  const [removingGroupId, setRemovingGroupId] = useState<string | null>(null)
  const [selectedGroup, setSelectedGroup] = useState('')
  const t = useDictionary(adminUsersDictionary)
  const headingId = useId()
  const { data, reload } = groups

  async function handleAdd() {
    if (!selectedGroup) return
    setAdding(true)
    setActionError('')
    try {
      await addAdminGroupMember(csrfToken, selectedGroup, user.id)
      setSelectedGroup('')
      await reload()
    } catch (err) {
      setActionError(err instanceof AuthenticationAPIError ? err.message : t.groupAddError)
    } finally {
      setAdding(false)
    }
  }

  async function handleRemove(groupId: string) {
    setRemovingGroupId(groupId)
    setActionError('')
    try {
      await removeAdminGroupMember(csrfToken, groupId, user.id)
      await reload()
    } catch (err) {
      setActionError(err instanceof AuthenticationAPIError ? err.message : t.groupRemoveError)
    } finally {
      setRemovingGroupId(null)
    }
  }

  const memberIDs = new Set(data?.groups.map((g) => g.id) ?? [])
  // 候補はテナント全体から検索し、所属済みの Group を除く (REQ-FRONTEND-007)。
  const searchAddableGroups = async (query: string, limit: number) =>
    (await searchAdminGroupOptions(query, limit)).filter((option) => !memberIDs.has(option.value))
  const error = actionError || groups.error

  return (
    <section
      aria-labelledby={headingId}
      className={cn(variant === 'section' && 'border-t border-slate-200 pt-5')}
    >
      <UserSectionHeading
        id={headingId}
        title={t.groupsHeading}
        icon={IconUsersGroup}
        variant={variant}
      />
      {allowEditing && (
        <p className="mt-1 text-xs text-slate-500">{t.groupMembershipImmediateNotice}</p>
      )}
      {error && (
        <Alert variant="destructive" className="mt-3">
          {error}
        </Alert>
      )}
      {data && data.groups.length === 0 ? (
        <p className={sectionEmptyClassName}>{t.notInAnyGroup}</p>
      ) : data ? (
        <ul className={sectionListClassName}>
          {data.groups.map((group) => (
            <li key={group.id} className="flex flex-wrap items-center justify-between gap-2 py-2">
              <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
                <a
                  href={groupURL(group.id)}
                  className="text-sm font-medium text-indigo-700 hover:underline"
                >
                  {group.name}
                </a>
                <span className="rounded-md bg-slate-100 px-2 py-0.5 text-[0.68rem] font-semibold text-slate-600">
                  {membershipKindLabel(group, t)}
                </span>
              </span>
              <span className="flex items-center gap-2">
                <RoleList roles={group.roles ?? []} />
                {allowEditing ? (
                  <Button
                    type="button"
                    variant="ghost"
                    className="h-8 px-2 text-xs text-rose-700 hover:bg-rose-50"
                    disabled={
                      removingGroupId === group.id ||
                      !!group.scim_source ||
                      group.membership_type === 'dynamic'
                    }
                    onClick={() => void handleRemove(group.id)}
                  >
                    <IconUserMinus size={14} aria-hidden="true" />
                    {t.leaveGroup}
                  </Button>
                ) : null}
              </span>
            </li>
          ))}
        </ul>
      ) : null}

      {allowEditing && (
        <div className="mt-3 flex items-center gap-2">
          <RemoteSearchSelect
            value={selectedGroup}
            onValueChange={(value) => setSelectedGroup(value)}
            disabled={adding}
            placeholder={t.selectGroupPlaceholder}
            aria-label={t.selectGroupPlaceholder}
            className="h-10 flex-1"
            search={searchAddableGroups}
          />
          <Button
            type="button"
            className="h-10"
            disabled={adding || !selectedGroup}
            onClick={() => void handleAdd()}
          >
            <IconUserPlus size={16} aria-hidden="true" />
            {t.add}
          </Button>
        </div>
      )}
    </section>
  )
}

// sessionAmrSummary は AMR コードを人間可読なラベル列に変換する
// (idmagic/frontend/src/features/account/AccountActivityPage.tsx の同名処理と対をなす
// admin 向け。管理者向け辞書 (adminUsersDictionary) の sessionAmr* キーを使う)。
export function sessionAmrSummary(amr: string[], t: Record<string, string>): string {
  if (amr.length === 0) return t.sessionAmrUnknown
  const labels: Record<string, string> = {
    pwd: t.sessionAmrPwd,
    wia: t.sessionAmrWia,
    otp: t.sessionAmrOtp,
    webauthn: t.sessionAmrWebauthn,
    rc: t.sessionAmrRc,
    mfa: t.sessionAmrMfa,
    hwk: t.sessionAmrHwk,
    swk: t.sessionAmrSwk,
  }
  return amr.map((code) => labels[code] ?? code).join(' + ')
}

// Go's zero time.Time marshals as this exact string. A session that was only
// ever used to issue OAuth tokens (never resolved through the browser-cookie
// path) never touches LastSeenAt, so admins would otherwise see a bogus
// "started 0001-01-01" row instead of a plain "never" indicator.
const ZERO_TIME_PREFIX = '0001-01-01'

export function sessionLastSeenLabel(
  lastSeenAt: string,
  t: Record<string, string>,
  locale: 'ja' | 'en',
): string {
  if (lastSeenAt.startsWith(ZERO_TIME_PREFIX)) return t.sessionNeverSeen
  return t.sessionLastSeen.replace('{date}', formatDateTime(lastSeenAt, locale))
}

function AdminSessionRow({
  session,
  busy,
  onRevoke,
}: {
  session: SessionRecord
  busy: boolean
  onRevoke?: () => void
}) {
  const t = useDictionary(adminUsersDictionary)
  const { locale } = useLocale()
  return (
    <li className="flex items-start justify-between gap-3 px-4 py-3">
      <div className="min-w-0">
        <p className="text-sm text-slate-700">{sessionAmrSummary(session.amr, t)}</p>
        <p className="mt-0.5 text-xs text-slate-500">
          {t.sessionStarted.replace('{date}', formatDateTime(session.started_at, locale))}
        </p>
        <p className="text-xs text-slate-400">
          {sessionLastSeenLabel(session.last_seen_at, t, locale)}
        </p>
      </div>
      {onRevoke ? (
        <Button
          type="button"
          variant="outline"
          className="h-8 shrink-0 self-center px-3 text-xs"
          disabled={busy}
          onClick={onRevoke}
        >
          {busy ? t.endingSession : t.endSession}
        </Button>
      ) : null}
    </li>
  )
}

// allowEditing=false は参照専用の文脈 (ユーザー詳細画面) で使う。セッションの終了は
// 編集画面 (allowEditing=true) に一本化する (決定9 の操作を、
// 詳細/編集の分離ポリシーに合わせて移設)。
// 終了 (revoke) はサーバー側で同じ sid を共有する RefreshTokenRecord も
// family/client を横断して失効させる (T004 の RevokeTokensBySid)。
export function UserSessionsSection({
  user,
  csrfToken,
  variant = 'section',
  allowEditing = true,
}: {
  user: AdminUserResponse
  csrfToken: string
  variant?: SectionVariant
  allowEditing?: boolean
}) {
  const [sessions, setSessions] = useState<SessionRecord[] | null>(null)
  const [error, setError] = useState('')
  const [busyId, setBusyId] = useState<string | null>(null)
  const [busyAll, setBusyAll] = useState(false)
  const [confirmAll, setConfirmAll] = useState(false)
  const { id } = user
  const t = useDictionary(adminUsersDictionary)

  const load = useCallback(async () => {
    try {
      setSessions(await listAdminUserSessions(id))
      setError('')
    } catch (err) {
      setError(err instanceof AuthenticationAPIError ? err.message : t.sessionsFetchError)
    }
  }, [id, t.sessionsFetchError])

  useEffect(() => {
    setSessions(null)
    void load()
  }, [load])

  async function handleRevoke(sessionID: string) {
    setBusyId(sessionID)
    setError('')
    try {
      await revokeAdminUserSession(csrfToken, id, sessionID)
      await load()
    } catch (err) {
      setError(err instanceof AuthenticationAPIError ? err.message : t.sessionRevokeError)
    } finally {
      setBusyId(null)
    }
  }

  async function handleRevokeAll() {
    setBusyAll(true)
    setError('')
    try {
      await revokeAllAdminUserSessions(csrfToken, id)
      await load()
      setConfirmAll(false)
    } catch (err) {
      setError(err instanceof AuthenticationAPIError ? err.message : t.sessionsRevokeAllError)
    } finally {
      setBusyAll(false)
    }
  }

  return (
    <section className={cn(variant === 'section' && 'border-t border-slate-200 pt-5')}>
      <div className="flex items-center justify-between">
        <div>
          <h3 className={sectionHeadingClassName[variant]}>{t.sessionsHeading}</h3>
          <p className="mt-0.5 text-xs text-slate-500">{t.sessionsDescription}</p>
        </div>
        {allowEditing && sessions && sessions.length > 0 ? (
          <Button
            type="button"
            variant="destructive"
            className="h-9 px-3 text-xs"
            disabled={busyAll}
            onClick={() => setConfirmAll(true)}
          >
            {t.revokeAllSessions}
          </Button>
        ) : null}
      </div>

      {error && (
        <Alert variant="destructive" className="mt-3">
          {error}
        </Alert>
      )}

      <div className="mt-3 overflow-hidden rounded-xl border border-slate-200">
        {!sessions || sessions.length === 0 ? (
          <div className="flex items-center gap-3 px-4 py-6 text-sm text-slate-500">
            <IconDeviceLaptop size={18} className="text-slate-400" aria-hidden="true" />
            {sessions ? t.noSessions : ''}
          </div>
        ) : (
          <ul className="divide-y divide-slate-100">
            {sessions.map((session) => (
              <AdminSessionRow
                key={session.id}
                session={session}
                busy={busyId === session.id}
                onRevoke={allowEditing ? () => void handleRevoke(session.id) : undefined}
              />
            ))}
          </ul>
        )}
      </div>
      {confirmAll ? (
        <ConfirmActionDialog
          title={t.revokeAllSessions}
          target={user.preferred_username}
          description={t.sessionsRevokeAllConfirm}
          confirmLabel={t.revokeAllSessions}
          busy={busyAll}
          error={error}
          onClose={() => setConfirmAll(false)}
          onConfirm={() => void handleRevokeAll()}
        />
      ) : null}
    </section>
  )
}

// PendingDeletionNotice は削除予約中のユーザーに、猶予残日数と自動完全削除の
// 予定を伝える amber バナー。復元動線 (メニューの「アカウントを復元」) を促す。
export function PendingDeletionNotice({ user }: { user: AdminUserResponse }) {
  const remaining = daysUntil(user.purge_after)
  const t = useDictionary(adminUsersDictionary)
  const { locale } = useLocale()
  return (
    <div className="mt-4 rounded-xl border border-amber-200 bg-amber-50 p-3 text-xs leading-5 text-amber-900">
      <p className="font-semibold">{t.pendingDeletionTitle}</p>
      <p className="mt-1">
        {remaining !== null
          ? t.pendingDeletionRemaining.replace('{days}', String(remaining))
          : t.pendingDeletionRemainingUnknown}
        {t.pendingDeletionRestoreNotice}
      </p>
      {user.purge_after && (
        <p className="mt-1 text-amber-700">
          {t.purgeScheduledAt.replace('{date}', formatDateTime(user.purge_after, locale))}
        </p>
      )}
    </div>
  )
}
