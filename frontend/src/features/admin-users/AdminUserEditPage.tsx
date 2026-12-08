import { IconAlertTriangle, IconArrowLeft, IconShield, IconX } from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import {
  AuthenticationAPIError,
  clearAdminUserRequiredAction,
  getAdminUser,
  setAdminUserRequiredAction,
  tenantURL,
  type UpdateAdminUserInput,
  updateAdminUser,
} from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { SearchableSelect } from '../../components/ui/combobox'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Toast } from '../../components/ui/toast'
import { formSchema, requiredText, text, useFormValidation } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'

const editUserSchema = formSchema({
  preferred_username: requiredText(LENGTH.name),
  name: text(LENGTH.displayName),
  // 更新の契約は given_name と family_name に 200 を許す（作成の契約にはこの二つがない）。
  given_name: text(LENGTH.displayName),
  family_name: text(LENGTH.displayName),
  email: text(LENGTH.email),
})
import { cn } from '../../lib/utils'
import type { AdminUser, TenantUserAttributeSchema } from '../../types'
import {
  AdminAttributeEditorGroups,
  attributeDraftFromUser,
  attributeMapFromDraft,
} from './AdminUserAttributeEditor'
import { adminUsersDictionary } from './AdminUsersPage.i18n'
import {
  UserGroupsSection,
  UserRequiredActionsSection,
  UserSessionsSection,
} from './AdminUsersShared'

function RoleDiff({
  title,
  roles,
  tone,
}: {
  title: string
  roles: string[]
  tone: 'add' | 'remove'
}) {
  const t = useDictionary(adminUsersDictionary)
  return (
    <div>
      <p className="text-xs font-semibold text-slate-500">{title}</p>
      <div className="mt-2 flex min-h-16 flex-wrap content-start gap-1.5 rounded-xl border border-slate-200 bg-white p-3">
        {roles.length === 0 ? (
          <span className="text-xs text-slate-400">{t.roleNone}</span>
        ) : (
          roles.map((role) => (
            <span
              key={role}
              className={cn(
                'rounded-md px-2 py-1 text-xs font-semibold',
                tone === 'add' ? 'bg-emerald-50 text-emerald-700' : 'bg-red-50 text-red-700',
              )}
            >
              {tone === 'add' ? '+' : '-'} {role}
            </span>
          ))
        )}
      </div>
    </div>
  )
}

// AdminUserEditPage はユーザー編集の専用画面 (wi-126 §6)。従来モーダルだった編集
// フォームを詳細→編集ポリシーに沿って独立画面へ移し、保存後は詳細画面へ戻す。
// ロール変更を含む場合は保存前に確認ステップ (confirming) を同一画面で挟む。
export function AdminUserEditPage({
  csrfToken,
  actorUsername,
  user,
  schema,
  roleNames = [],
}: {
  csrfToken: string
  actorUsername?: string
  user: AdminUser
  schema: TenantUserAttributeSchema
  roleNames?: string[]
}) {
  const attributeDefs = [...schema.builtin, ...schema.attributes]
  const detailPath = tenantURL(`/admin/users/${encodeURIComponent(user.id)}`)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [liveUser, setLiveUser] = useState(user)
  const [actionBusy, setActionBusy] = useState(false)
  const t = useDictionary(adminUsersDictionary)

  async function handleRequiredAction(action: string, present: boolean) {
    setActionBusy(true)
    setError('')
    setNotice('')
    try {
      if (present) {
        await clearAdminUserRequiredAction(csrfToken, user.id, action)
      } else {
        await setAdminUserRequiredAction(csrfToken, user.id, action)
      }
      setLiveUser(await getAdminUser(user.id))
      setNotice(present ? t.requiredActionClearedNotice : t.requiredActionSetNotice)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.genericActionError)
    } finally {
      setActionBusy(false)
    }
  }

  async function persist(input: UpdateAdminUserInput) {
    setBusy(true)
    setError('')
    try {
      await updateAdminUser(csrfToken, user.id, input, user)
      window.location.assign(detailPath)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.updateFailed)
      setBusy(false)
    }
  }

  const initialUsername = user.preferred_username
  const initialName = user.name ?? ''
  const initialGivenName = user.given_name ?? ''
  const initialFamilyName = user.family_name ?? ''
  const initialEmail = user.email ?? ''
  const initialEmailVerified = user.email_verified
  const initialAttrDraft = attributeDraftFromUser(user, attributeDefs)

  const [username, setUsername] = useState(initialUsername)
  const [name, setName] = useState(initialName)
  const [givenName, setGivenName] = useState(initialGivenName)
  const [familyName, setFamilyName] = useState(initialFamilyName)
  const [email, setEmail] = useState(initialEmail)
  const [emailVerified, setEmailVerified] = useState(initialEmailVerified)
  const [emailVerifiedTouched, setEmailVerifiedTouched] = useState(false)
  const [roles, setRoles] = useState(user.roles)
  const [newRole, setNewRole] = useState('')
  const [attrDraft, setAttrDraft] = useState<Record<string, string>>(initialAttrDraft)
  const [confirming, setConfirming] = useState(false)

  const form = useFormValidation(editUserSchema, {
    preferred_username: username,
    name,
    given_name: givenName,
    family_name: familyName,
    email,
  })
  const profile = form.data ?? {
    preferred_username: username.trim(),
    name: name.trim(),
    given_name: givenName.trim(),
    family_name: familyName.trim(),
    email: email.trim(),
  }
  const emailChanged = profile.email !== initialEmail
  const effectiveEmailVerified = emailChanged && !emailVerifiedTouched ? false : emailVerified
  const attributesChanged = attributeDefs.some(
    (def) => (attrDraft[def.key] ?? '') !== (initialAttrDraft[def.key] ?? ''),
  )
  const profileChanged =
    profile.preferred_username !== initialUsername ||
    profile.name !== initialName ||
    profile.given_name !== initialGivenName ||
    profile.family_name !== initialFamilyName ||
    emailChanged ||
    effectiveEmailVerified !== initialEmailVerified ||
    attributesChanged
  const nextRoles = [...roles].sort()
  const existingRoleOptions = roleNames
    .filter((role) => !roles.includes(role))
    .map((role) => ({ value: role, label: role }))
  const newRoleName = newRole.trim()
  const addedRoles = nextRoles.filter((role) => !user.roles.includes(role))
  const removedRoles = user.roles.filter((role) => !nextRoles.includes(role))
  const rolesChanged = addedRoles.length > 0 || removedRoles.length > 0
  const changed = profileChanged || rolesChanged

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const data = form.data
    if (!data) {
      form.revealAll()
      return
    }
    if (!changed) return
    if (rolesChanged && !confirming) {
      setConfirming(true)
      return
    }
    const input: UpdateAdminUserInput = {}
    if (data.preferred_username !== initialUsername) {
      input.preferred_username = data.preferred_username
    }
    if (data.name !== initialName) input.name = data.name
    if (data.given_name !== initialGivenName) input.given_name = data.given_name
    if (data.family_name !== initialFamilyName) input.family_name = data.family_name
    if (data.email !== initialEmail) input.email = data.email
    if (effectiveEmailVerified !== initialEmailVerified) {
      input.email_verified = effectiveEmailVerified
    }
    if (rolesChanged) input.roles = nextRoles
    // admin は属性バッグ全体を置換するため、ドラフトから完全な map を再構成する。
    if (attributesChanged) input.attributes = attributeMapFromDraft(attrDraft, attributeDefs)
    void persist(input)
  }

  return (
    <AdminShell
      active="users"
      actorUsername={actorUsername}
      title={t.editUserTitle}
      description={`${user.name || user.preferred_username} (@${user.preferred_username})`}
      actions={
        <Button variant="outline" nativeButton={false} render={<a href={detailPath} />}>
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.userDetail}
        </Button>
      }
    >
      {error && <Alert variant="destructive">{error}</Alert>}
      <Toast message={notice} onDismiss={() => setNotice('')} />
      <Card className="w-full max-w-6xl overflow-hidden">
        <div className="border-b border-slate-200 px-6 py-5">
          <p className="text-xs font-bold uppercase tracking-[0.12em] text-blue-700">
            {t.profileAndAccessLabel}
          </p>
          <h2 className="mt-1 text-xl font-semibold">
            {confirming ? t.confirmChangesHeading : t.editUserTitle}
          </h2>
        </div>

        <form onSubmit={handleSubmit} className="flex flex-col">
          <div>
            {confirming ? (
              <div className="p-6">
                <div className="rounded-xl border border-amber-200 bg-amber-50 p-4">
                  <div className="flex gap-3">
                    <IconShield
                      size={19}
                      className="mt-0.5 shrink-0 text-amber-700"
                      aria-hidden="true"
                    />
                    <div>
                      <p className="text-sm font-semibold text-amber-950">
                        {t.roleChangeWarningTitle}
                      </p>
                      <p className="mt-1 text-xs leading-5 text-amber-800">
                        {t.roleChangeWarningDescription}
                      </p>
                    </div>
                  </div>
                </div>
                <div className="mt-5 grid gap-4 sm:grid-cols-2">
                  <RoleDiff title={t.rolesAdded} roles={addedRoles} tone="add" />
                  <RoleDiff title={t.rolesRemoved} roles={removedRoles} tone="remove" />
                </div>
                {profileChanged && (
                  <p className="mt-4 text-xs leading-5 text-slate-500">{t.profileChangeNotice}</p>
                )}
              </div>
            ) : (
              <div className="grid gap-6 p-6 xl:grid-cols-3">
                <div className="flex flex-col gap-6 xl:col-span-2">
                  {user.scim_source && (
                    <Alert variant="destructive">
                      <div className="flex gap-3">
                        <IconAlertTriangle className="mt-0.5 shrink-0 text-blue-700" size={19} />
                        <div>
                          <p className="text-sm font-semibold text-blue-950">
                            {t.scimSyncUserTitle}
                          </p>
                          <p className="mt-1 text-xs leading-5 text-blue-800">
                            {t.scimSyncUserDescription.replace('{source}', user.scim_source)}
                          </p>
                        </div>
                      </div>
                    </Alert>
                  )}

                  <section className="grid gap-4">
                    <h3 className="text-xs font-bold uppercase tracking-[0.1em] text-slate-400">
                      {t.profileHeading}
                    </h3>
                    <div className="grid gap-4 sm:grid-cols-2">
                      <div className="grid gap-2">
                        <Label htmlFor="user-editor-username" required>
                          {t.username}
                        </Label>
                        <Input
                          id="user-editor-username"
                          value={username}
                          onChange={(event) => setUsername(event.target.value)}
                          autoFocus={!user.scim_source}
                          required
                          readOnly={!!user.scim_source}
                          className={user.scim_source ? 'bg-slate-50' : undefined}
                          {...form.fieldProps('preferred_username')}
                        />
                        <FieldError form={form} name="preferred_username" />
                        <p className="text-xs leading-5 text-slate-500">{t.usernameHelp}</p>
                      </div>
                      <div className="grid gap-2">
                        <Label htmlFor="user-editor-name">{t.displayName}</Label>
                        <Input
                          id="user-editor-name"
                          value={name}
                          onChange={(event) => setName(event.target.value)}
                          readOnly={!!user.scim_source}
                          className={user.scim_source ? 'bg-slate-50' : undefined}
                          {...form.fieldProps('name')}
                        />
                        <FieldError form={form} name="name" />
                      </div>
                      <div className="grid gap-2">
                        <Label htmlFor="user-editor-given-name">{t.givenName} (given_name)</Label>
                        <Input
                          id="user-editor-given-name"
                          value={givenName}
                          onChange={(event) => setGivenName(event.target.value)}
                          readOnly={!!user.scim_source}
                          className={user.scim_source ? 'bg-slate-50' : undefined}
                          {...form.fieldProps('given_name')}
                        />
                        <FieldError form={form} name="given_name" />
                      </div>
                      <div className="grid gap-2">
                        <Label htmlFor="user-editor-family-name">
                          {t.familyName} (family_name)
                        </Label>
                        <Input
                          id="user-editor-family-name"
                          value={familyName}
                          onChange={(event) => setFamilyName(event.target.value)}
                          readOnly={!!user.scim_source}
                          className={user.scim_source ? 'bg-slate-50' : undefined}
                          {...form.fieldProps('family_name')}
                        />
                        <FieldError form={form} name="family_name" />
                      </div>
                      <div className="grid gap-2 sm:col-span-2">
                        <Label htmlFor="user-editor-email">{t.emailFieldLabel}</Label>
                        <Input
                          id="user-editor-email"
                          type="email"
                          value={email}
                          onChange={(event) => {
                            setEmail(event.target.value)
                            setEmailVerifiedTouched(false)
                          }}
                          readOnly={!!user.scim_source}
                          className={user.scim_source ? 'bg-slate-50' : undefined}
                          {...form.fieldProps('email')}
                        />
                        <FieldError form={form} name="email" />
                        {emailChanged && (
                          <p className="text-xs leading-5 text-amber-700">
                            {t.emailChangedVerificationNotice}
                          </p>
                        )}
                      </div>
                    </div>
                    <label className="flex items-start gap-3 rounded-xl border border-slate-200 bg-slate-50 p-4 text-sm text-slate-700">
                      <input
                        type="checkbox"
                        className="mt-0.5 size-4 rounded border-slate-300 disabled:opacity-50"
                        checked={effectiveEmailVerified}
                        onChange={(event) => {
                          setEmailVerified(event.target.checked)
                          setEmailVerifiedTouched(true)
                        }}
                        disabled={!!user.scim_source}
                      />
                      <span>
                        <span className="block font-semibold text-slate-900">
                          {t.saveAsVerified}
                        </span>
                        <span className="mt-0.5 block text-xs leading-5 text-slate-500">
                          {t.verifiedOwnershipNotice}
                        </span>
                      </span>
                    </label>
                  </section>

                  <section className="grid gap-2 border-t border-slate-200 pt-5">
                    <h3 className="text-xs font-bold uppercase tracking-[0.1em] text-slate-400">
                      {t.rolesHeading}
                    </h3>
                    {roles.length > 0 ? (
                      <ul className="flex flex-wrap gap-2">
                        {nextRoles.map((role) => (
                          <li
                            key={role}
                            className="flex items-center gap-1 rounded-md bg-slate-100 pl-2 text-sm text-slate-900"
                          >
                            {role}
                            <Button
                              type="button"
                              variant="ghost"
                              size="icon-sm"
                              aria-label={t.removeRole.replace('{role}', role)}
                              onClick={() =>
                                setRoles((current) => current.filter((name) => name !== role))
                              }
                            >
                              <IconX aria-hidden="true" />
                            </Button>
                          </li>
                        ))}
                      </ul>
                    ) : null}
                    {existingRoleOptions.length > 0 ? (
                      <SearchableSelect
                        value=""
                        onValueChange={(role) => {
                          if (role) setRoles((current) => [...current, role])
                        }}
                        options={existingRoleOptions}
                        placeholder={t.chooseExistingRole}
                      />
                    ) : null}
                    <div className="flex flex-wrap items-center gap-2">
                      <Label htmlFor="user-editor-new-role" className="sr-only">
                        {t.newRoleName}
                      </Label>
                      <Input
                        id="user-editor-new-role"
                        className="min-w-40 flex-1"
                        value={newRole}
                        onChange={(event) => setNewRole(event.target.value)}
                        onKeyDown={(event) => {
                          if (event.key === 'Enter' && !event.nativeEvent.isComposing)
                            event.preventDefault()
                        }}
                        placeholder={t.newRoleName}
                      />
                      <Button
                        type="button"
                        variant="outline"
                        disabled={
                          !newRoleName ||
                          roleNames.includes(newRoleName) ||
                          roles.includes(newRoleName)
                        }
                        onClick={() => {
                          setRoles((current) => [...current, newRoleName])
                          setNewRole('')
                        }}
                      >
                        {t.addNewRole}
                      </Button>
                    </div>
                  </section>

                  <AdminAttributeEditorGroups
                    defs={attributeDefs}
                    values={attrDraft}
                    onChange={(key, next) =>
                      setAttrDraft((current) => ({ ...current, [key]: next }))
                    }
                    readOnly={!!user.scim_source}
                  />
                </div>

                <div className="flex flex-col gap-6">
                  <section className="rounded-xl border border-slate-200 p-4">
                    <UserGroupsSection user={user} csrfToken={csrfToken} variant="card" />
                  </section>
                  <section className="rounded-xl border border-slate-200 p-4">
                    <UserRequiredActionsSection
                      user={liveUser}
                      busy={actionBusy}
                      onToggle={(action, present) => void handleRequiredAction(action, present)}
                    />
                  </section>
                  <section className="rounded-xl border border-slate-200 p-4">
                    <UserSessionsSection user={user} csrfToken={csrfToken} variant="card" />
                  </section>
                </div>
              </div>
            )}
          </div>
          <div className="flex justify-end gap-2 border-t border-slate-200 bg-slate-50 px-6 py-4">
            {confirming ? (
              <Button type="button" variant="outline" onClick={() => setConfirming(false)}>
                {t.back}
              </Button>
            ) : (
              <Button variant="outline" nativeButton={false} render={<a href={detailPath} />}>
                {t.cancel}
              </Button>
            )}
            <Button type="submit" disabled={busy || !form.data || !changed}>
              {confirming ? t.confirmChanges : rolesChanged ? t.confirmChangesHeading : t.save}
            </Button>
          </div>
        </form>
      </Card>
    </AdminShell>
  )
}
