import { Dialog } from '@base-ui/react/dialog'
import {
  IconArrowLeft,
  IconChevronRight,
  IconPencil,
  IconPlus,
  IconShieldCheck,
  IconTrash,
  IconUsers,
} from '@tabler/icons-react'
import { type FormEvent, useMemo, useState } from 'react'
import { tenantURL } from '../../api'
import {
  createRoleDefinition,
  deleteRoleDefinition,
  listAdminRoleUsers,
  listRoleDefinitions,
  updateRoleDefinition,
} from '../../api/admin'
import { AuthenticationAPIError, request } from '../../api/core'
import { AdminPaneActions } from '../../components/AdminPaneActions'
import { AdminShell } from '../../components/AdminShell'
import { useAdminThemeProps } from '../../components/AdminTheme'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { FieldError } from '../../components/FieldError'
import { RowSelectButton } from '../../components/RowSelectButton'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Toast } from '../../components/ui/toast'
import { formSchema, requiredText, rule, text, useForm } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import { cn } from '../../lib/utils'
import type {
  AdminRolePolicy,
  AdminUserResponse,
  ListAdminRolePoliciesHttpResponse,
  RoleDefinition,
} from '../../types'
import { adminRolesDictionary } from './AdminRolesPage.i18n'

const ROLE_NAME_MAX = 120
const ROLE_NAME_SYMBOLS = ":!#$%&'()*+,-./;<=>?@[]^_`{|}~"

function hasOnlyRoleNameCharacters(name: string) {
  return [...name].every(
    (character) => /[A-Za-z0-9]/.test(character) || ROLE_NAME_SYMBOLS.includes(character),
  )
}

type RoleData = {
  definitions: RoleDefinition[]
  policies: AdminRolePolicy[]
  users: AdminUserResponse[]
}

// AdminRolesPage はロールの定義の一覧と、作成・説明の編集・削除を扱う (REQ-IDMANAGEMENT-112 から 115)。
export function AdminRolesPage({
  actorUsername,
  csrfToken,
  definitions: initialDefinitions,
  policies: initialPolicies,
  users: initialUsers,
}: {
  actorUsername?: string
  csrfToken: string
  definitions: RoleDefinition[]
  policies: AdminRolePolicy[]
  users: AdminUserResponse[]
}) {
  const [data, setData] = useState<RoleData>({
    definitions: initialDefinitions,
    policies: initialPolicies,
    users: initialUsers,
  })
  const { definitions, policies, users } = data
  const [selectedName, setSelectedName] = useState(definitions[0]?.name ?? '')
  const selected =
    definitions.find((definition) => definition.name === selectedName) ?? definitions[0]
  const t = useDictionary(adminRolesDictionary)
  const [notice, setNotice] = useState('')
  const [createOpen, setCreateOpen] = useState(false)
  const [editTarget, setEditTarget] = useState<RoleDefinition | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<RoleDefinition | null>(null)
  const [deleteBusy, setDeleteBusy] = useState(false)
  const [deleteError, setDeleteError] = useState('')

  const roleCounts = useMemo(
    () =>
      Object.fromEntries(
        definitions.map((definition) => [
          definition.name,
          users.filter((user) => user.roles?.includes(definition.name)).length,
        ]),
      ),
    [definitions, users],
  )
  const policyByName = useMemo(
    () => Object.fromEntries(policies.map((role) => [role.name, role])),
    [policies],
  )

  async function refreshData() {
    const [nextDefinitions, nextPolicies, nextUsers] = await Promise.all([
      listRoleDefinitions(),
      request<ListAdminRolePoliciesHttpResponse>('/api/admin/v1/policy/roles'),
      listAdminRoleUsers(),
    ])
    setData({ definitions: nextDefinitions, policies: nextPolicies.roles, users: nextUsers })
  }

  async function completeWrite(message: string) {
    setNotice(message)
    await refreshData()
  }

  async function handleDelete(definition: RoleDefinition) {
    setDeleteBusy(true)
    setDeleteError('')
    try {
      await deleteRoleDefinition(csrfToken, definition.id)
      const name = definition.name
      setDeleteTarget(null)
      await completeWrite(t.deletedNotice.replace('{role}', name))
    } catch (cause) {
      if (cause instanceof AuthenticationAPIError && cause.code === 'role_definition_in_use') {
        setDeleteError(t.deleteInUseGuidance)
      } else {
        setDeleteError(
          cause instanceof AuthenticationAPIError ? cause.message : t.deleteFailedError,
        )
      }
    } finally {
      setDeleteBusy(false)
    }
  }

  return (
    <AdminShell
      active="roles"
      actorUsername={actorUsername}
      title={t.pageTitle}
      description={t.pageDescription}
      list={{
        total: definitions.length,
        displayed: definitions.length,
        onRefresh: refreshData,
      }}
      actions={
        <Button type="button" onClick={() => setCreateOpen(true)}>
          <IconPlus size={17} aria-hidden="true" />
          {t.createRole}
        </Button>
      }
    >
      <Toast message={notice} onDismiss={() => setNotice('')} />
      <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(0,420px)]">
        <Card className="overflow-hidden">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-slate-200 bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th className="px-5 py-3.5">{t.tableHeaderRole}</th>
                <th className="px-5 py-3.5">{t.tableHeaderKind}</th>
                <th className="px-5 py-3.5">{t.tableHeaderGrantedCount}</th>
                <th className="px-5 py-3.5">{t.tableHeaderOperationCount}</th>
                <th className="px-5 py-3.5" />
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {definitions.map((definition) => {
                const policy = policyByName[definition.name]
                return (
                  <tr
                    key={definition.id}
                    onClick={() => setSelectedName(definition.name)}
                    className={cn(
                      'cursor-pointer transition-colors hover:bg-slate-50',
                      definition.name === selected?.name && 'bg-accent hover:bg-accent',
                    )}
                  >
                    <td className="px-5 py-4">
                      <RowSelectButton
                        selected={definition.name === selected?.name}
                        onSelect={() => setSelectedName(definition.name)}
                      >
                        <span className="block font-mono font-semibold text-slate-900">
                          {definition.name}
                        </span>
                        <span className="mt-1 line-clamp-2 text-xs leading-5 text-slate-500">
                          {definition.description}
                        </span>
                      </RowSelectButton>
                    </td>
                    <td className="px-5 py-4">
                      <span
                        className={cn(
                          'rounded-full px-2 py-0.5 text-[0.68rem] font-bold',
                          definition.built_in
                            ? 'bg-blue-50 text-blue-700'
                            : 'bg-emerald-50 text-emerald-700',
                        )}
                      >
                        {definition.built_in ? t.builtInRole : t.tenantRole}
                      </span>
                    </td>
                    <td className="px-5 py-4 font-semibold">{roleCounts[definition.name] ?? 0}</td>
                    <td className="px-5 py-4">{policy?.permissions.length ?? 0}</td>
                    <td className="px-5 py-4">
                      <div className="flex justify-end gap-1">
                        {definition.built_in ? null : (
                          <>
                            <Button
                              type="button"
                              variant="ghost"
                              size="icon-sm"
                              aria-label={t.edit}
                              onClick={(event) => {
                                event.stopPropagation()
                                setEditTarget(definition)
                              }}
                            >
                              <IconPencil aria-hidden="true" />
                            </Button>
                            <Button
                              type="button"
                              variant="ghost"
                              size="icon-sm"
                              aria-label={t.delete}
                              onClick={(event) => {
                                event.stopPropagation()
                                setDeleteError('')
                                setDeleteTarget(definition)
                              }}
                            >
                              <IconTrash aria-hidden="true" />
                            </Button>
                          </>
                        )}
                        <IconChevronRight
                          size={16}
                          className="mt-2 text-slate-400"
                          aria-hidden="true"
                        />
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </Card>

        <Card className="overflow-hidden">
          {selected ? (
            <div>
              <div className="border-b border-slate-200 bg-white p-4">
                <AdminPaneActions
                  detailHref={tenantURL(`/admin/roles/${encodeURIComponent(selected.name)}`)}
                  onEdit={selected.built_in ? undefined : () => setEditTarget(selected)}
                  actions={
                    selected.built_in
                      ? []
                      : [
                          {
                            label: t.delete,
                            icon: IconTrash,
                            tone: 'danger',
                            onClick: () => {
                              setDeleteError('')
                              setDeleteTarget(selected)
                            },
                          },
                        ]
                  }
                />
              </div>
              <RoleDetails
                definition={selected}
                policy={policyByName[selected.name]}
                count={roleCounts[selected.name] ?? 0}
                usernames={users
                  .filter((user) => user.roles?.includes(selected.name))
                  .map((user) => user.preferred_username)}
                showEndpoints={false}
              />
            </div>
          ) : (
            <div className="p-8 text-sm text-slate-500">{t.selectRolePrompt}</div>
          )}
        </Card>
      </div>

      {createOpen ? (
        <RoleDefinitionFormDialog
          key="create"
          mode="create"
          csrfToken={csrfToken}
          onClose={() => setCreateOpen(false)}
          onSaved={completeWrite}
        />
      ) : null}
      {editTarget ? (
        <RoleDefinitionFormDialog
          key={editTarget.id}
          mode="edit"
          definition={editTarget}
          csrfToken={csrfToken}
          onClose={() => setEditTarget(null)}
          onSaved={completeWrite}
        />
      ) : null}
      {deleteTarget ? (
        <ConfirmActionDialog
          title={t.deleteTitle}
          target={deleteTarget.name}
          description={t.deleteDescription}
          confirmLabel={t.confirmDelete}
          busy={deleteBusy}
          error={deleteError}
          onClose={() => setDeleteTarget(null)}
          onConfirm={() => void handleDelete(deleteTarget)}
        />
      ) : null}
    </AdminShell>
  )
}

function RoleDefinitionFormDialog({
  mode,
  definition,
  csrfToken,
  onClose,
  onSaved,
}: {
  mode: 'create' | 'edit'
  definition?: RoleDefinition
  csrfToken: string
  onClose: () => void
  onSaved: (message: string) => Promise<void>
}) {
  const t = useDictionary(adminRolesDictionary)
  const theme = useAdminThemeProps()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const schema = useMemo(
    () =>
      formSchema({
        // 名前の規則は作成だけに当てる。導入前の値を取り込んだ定義は規則に合わない名前を持ち得るので、
        // 変えられない名前を編集で検証すると、説明を保存できなくなる。
        name:
          mode === 'create'
            ? rule(requiredText(ROLE_NAME_MAX), (value) => {
                if (value === '') return undefined
                if (value.startsWith('.')) {
                  return { kind: 'message', text: t.roleNameLeadingDotError }
                }
                if (!hasOnlyRoleNameCharacters(value)) {
                  return { kind: 'message', text: t.roleNameCharactersError }
                }
                return undefined
              })
            : text(),
        description: text(LENGTH.description),
      }),
    [mode, t.roleNameCharactersError, t.roleNameLeadingDotError],
  )
  const form = useForm(schema, {
    name: definition?.name ?? '',
    description: definition?.description ?? '',
  })

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!form.data) {
      form.revealAll()
      return
    }
    setBusy(true)
    setError('')
    try {
      if (mode === 'create') {
        await createRoleDefinition(csrfToken, form.data)
        await onSaved(t.createdNotice.replace('{role}', form.data.name))
      } else if (definition) {
        await updateRoleDefinition(csrfToken, definition.id, form.data.description)
        await onSaved(t.updatedNotice.replace('{role}', definition.name))
      }
      onClose()
    } catch (cause) {
      if (cause instanceof AuthenticationAPIError) {
        if (cause.code === 'role_definition_conflict') setError(t.roleDefinitionConflict)
        else if (cause.code === 'role_definition_limit_exceeded') {
          setError(t.roleDefinitionLimitExceeded)
        } else setError(cause.message)
      } else {
        setError(mode === 'create' ? t.createFailedError : t.saveFailedError)
      }
      setBusy(false)
    }
  }

  return (
    <Dialog.Root
      open
      disablePointerDismissal
      onOpenChange={(open) => {
        if (!open && !busy) onClose()
      }}
    >
      <Dialog.Portal {...theme}>
        <Dialog.Backdrop className="fixed inset-0 z-50 bg-slate-950/35 backdrop-blur-[2px]" />
        <Dialog.Popup className="fixed inset-0 z-50 m-auto h-fit w-[calc(100%-2rem)] max-w-xl outline-none">
          <Card className="p-6 shadow-2xl">
            <Dialog.Title className="text-lg font-semibold">
              {mode === 'create' ? t.createRoleTitle : t.editRoleTitle}
            </Dialog.Title>
            <form className="mt-5 grid gap-4" onSubmit={handleSubmit}>
              {error ? (
                <Alert variant="destructive" role="alert">
                  {error}
                </Alert>
              ) : null}
              <div className="grid gap-1.5">
                <Label htmlFor="role-definition-name" required>
                  {t.nameLabel}
                </Label>
                <Input
                  id="role-definition-name"
                  readOnly={mode === 'edit'}
                  className={mode === 'edit' ? 'bg-slate-50' : undefined}
                  {...form.input('name')}
                />
                <FieldError form={form} name="name" />
                {mode === 'create' ? (
                  <p className="text-xs leading-5 text-slate-500">{t.roleNameHelp}</p>
                ) : null}
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="role-definition-description" optional>
                  {t.descriptionLabel}
                </Label>
                <textarea
                  id="role-definition-description"
                  className="min-h-24 rounded-md border border-slate-300 bg-white px-3.5 py-2 text-sm text-slate-950 outline-none transition-[border-color,box-shadow] placeholder:text-slate-400 hover:border-slate-400 focus:border-accent focus:ring-3 focus:ring-accent/15"
                  {...form.input('description')}
                />
                <FieldError form={form} name="description" />
              </div>
              <div className="flex justify-end gap-2">
                <Button type="button" variant="outline" disabled={busy} onClick={onClose}>
                  {t.cancel}
                </Button>
                <Button type="submit" disabled={busy || !form.data}>
                  {mode === 'create' ? t.create : t.save}
                </Button>
              </div>
            </form>
          </Card>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

// AdminRoleDetailPage はロールの説明、組み込みの操作と付与ユーザーを扱う専用詳細画面。
export function AdminRoleDetailPage({
  actorUsername,
  definition,
  policy,
  count,
  usernames,
}: {
  actorUsername?: string
  definition: RoleDefinition
  policy?: AdminRolePolicy
  count: number
  usernames: string[]
}) {
  const t = useDictionary(adminRolesDictionary)
  return (
    <AdminShell
      active="roles"
      actorUsername={actorUsername}
      title={definition.name}
      description={definition.description}
      actions={
        <a
          href={tenantURL('/admin/roles')}
          className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm font-semibold text-slate-700 transition-colors hover:bg-slate-50"
        >
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.backToRoleList}
        </a>
      }
    >
      <Card className="overflow-hidden">
        <RoleDetails definition={definition} policy={policy} count={count} usernames={usernames} />
      </Card>
    </AdminShell>
  )
}

function RoleDetails({
  definition,
  policy,
  count,
  usernames,
  showEndpoints = true,
}: {
  definition: RoleDefinition
  policy?: AdminRolePolicy
  count: number
  usernames: string[]
  showEndpoints?: boolean
}) {
  const t = useDictionary(adminRolesDictionary)
  return (
    <div>
      <div className="border-b border-slate-200 p-5">
        <div className="flex items-start gap-3">
          <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-blue-50 text-blue-700">
            <IconShieldCheck size={20} aria-hidden="true" />
          </span>
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="font-mono text-lg font-semibold text-slate-950">{definition.name}</h2>
              <span
                className={cn(
                  'rounded-full px-2 py-0.5 text-[0.68rem] font-bold',
                  definition.built_in
                    ? 'bg-blue-50 text-blue-700'
                    : 'bg-emerald-50 text-emerald-700',
                )}
              >
                {definition.built_in ? t.builtInRole : t.tenantRole}
              </span>
            </div>
            <p className="mt-1 text-sm leading-6 text-slate-600">{definition.description}</p>
            {policy && policy.aliases.length > 0 ? (
              <div className="mt-3 flex flex-wrap gap-1.5">
                {policy.aliases.map((alias) => (
                  <span
                    key={alias}
                    className="rounded-md bg-slate-100 px-2 py-1 text-xs text-slate-600"
                  >
                    {alias}
                  </span>
                ))}
              </div>
            ) : null}
          </div>
        </div>
      </div>

      <section className="border-b border-slate-200 p-5">
        <h3 className="text-sm font-semibold text-slate-900">{t.allowedOperationsHeading}</h3>
        {!policy || policy.permissions.length === 0 ? (
          <p className="mt-3 text-sm text-slate-500">{t.noPermissionsNotice}</p>
        ) : (
          <div className="mt-3 grid gap-2.5">
            {policy.permissions.map((permission) => (
              <div key={permission.action} className="rounded-xl border border-slate-200 p-3">
                <code className="text-sm font-semibold text-slate-900">{permission.action}</code>
                <p className="mt-1 text-xs leading-5 text-slate-600">{permission.description}</p>
                {showEndpoints && (
                  <div className="mt-3 grid gap-1.5">
                    {permission.interfaces.map((iface) => (
                      <div
                        key={iface.name}
                        className="flex items-center gap-2 rounded-lg bg-slate-50 px-3 py-2 text-xs"
                      >
                        <span className="w-14 font-bold text-blue-700">{iface.method}</span>
                        <code className="min-w-0 break-all text-slate-700">{iface.path}</code>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
      </section>

      <section className="p-5">
        <div className="flex items-center justify-between">
          <div>
            <h3 className="text-sm font-semibold text-slate-900">{t.usersWithRoleHeading}</h3>
            <p className="mt-1 text-xs text-slate-500">
              {t.peopleCount.replace('{count}', String(count))}
            </p>
          </div>
          <IconUsers size={18} className="text-slate-400" aria-hidden="true" />
        </div>
        {usernames.length > 0 ? (
          <div className="mt-3 flex flex-wrap gap-2">
            {usernames.map((username) => (
              <a
                key={username}
                href={`${tenantURL('/admin/users')}?role=${encodeURIComponent(definition.name)}`}
                className="rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-accent-foreground hover:bg-blue-50"
              >
                @{username}
              </a>
            ))}
          </div>
        ) : (
          <p className="mt-3 text-sm text-slate-500">{t.noMatchingUsersNotice}</p>
        )}
      </section>
    </div>
  )
}
