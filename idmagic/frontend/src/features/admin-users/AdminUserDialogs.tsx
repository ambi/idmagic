import type { AdminUserResponse, AuthenticatorResetTarget } from '../../types'
import { Dialog } from '@base-ui/react/dialog'
import { IconAlertTriangle, IconBan, IconShieldX, IconTrash, IconX } from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import { useAdminThemeProps } from '../../components/AdminTheme'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { useDictionary } from '../../lib/i18n'
import { cn } from '../../lib/utils'
import { adminUsersDictionary } from './AdminUsersPage.i18n'
import { DisableDownstreamImpact } from './UserProvisioningSection'
import { userProvisioningDictionary } from './UserProvisioningSection.i18n'

// REQUIRE_USERNAME_CONFIRMATION は削除確認としてユーザー名の再入力を求める
// オプション機能のスイッチ。既定では無効。誤操作の最終防御を強めたい運用では
// true にすると、削除前に対象のユーザー名タイピングを要求する。
const REQUIRE_USERNAME_CONFIRMATION: boolean = false

// DeleteUserDialog は削除前の確認ダイアログ。mode='soft' は削除予約 (復元可能)、
// mode='purge' は完全削除 (匿名化・不可逆)。ユーザー名の再入力確認は
// REQUIRE_USERNAME_CONFIRMATION が true のときだけ求める (既定は無効)。
export function DeleteUserDialog({
  user,
  busy,
  mode,
  onClose,
  onConfirm,
}: {
  user: AdminUserResponse
  busy: boolean
  mode: 'soft' | 'purge'
  onClose: () => void
  onConfirm: () => void
}) {
  const [confirmName, setConfirmName] = useState('')
  const canConfirm = !REQUIRE_USERNAME_CONFIRMATION || confirmName === user.preferred_username
  const purge = mode === 'purge'
  const t = useDictionary(adminUsersDictionary)

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!canConfirm) return
    onConfirm()
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/35 p-5 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="delete-user-title"
    >
      <button
        type="button"
        className="absolute inset-0 cursor-default"
        aria-label={t.close}
        onClick={onClose}
      />
      <Card className="relative w-full max-w-lg overflow-hidden shadow-2xl">
        <div className="flex items-start justify-between border-b border-slate-200 px-6 py-5">
          <div className="flex gap-3">
            <span
              className={cn(
                'flex size-9 shrink-0 items-center justify-center rounded-full',
                purge ? 'bg-red-50 text-red-700' : 'bg-amber-50 text-amber-700',
              )}
            >
              <IconAlertTriangle size={18} aria-hidden="true" />
            </span>
            <div>
              <p
                className={cn(
                  'text-xs font-bold uppercase tracking-[0.12em]',
                  purge ? 'text-red-700' : 'text-amber-700',
                )}
              >
                {purge ? t.irreversibleAction : t.reversibleFor30Days}
              </p>
              <h2 id="delete-user-title" className="mt-1 text-xl font-semibold">
                {purge ? t.deleteUserPermanently : t.deleteUser}
              </h2>
              <p className="mt-1 text-sm text-slate-500">
                {user.name || user.preferred_username} (@{user.preferred_username})
              </p>
            </div>
          </div>
          <Button variant="ghost" className="px-2.5" onClick={onClose} aria-label={t.close}>
            <IconX size={18} aria-hidden="true" />
          </Button>
        </div>

        <form onSubmit={handleSubmit}>
          <div className="grid gap-5 p-6">
            {purge ? (
              <div className="rounded-xl border border-red-200 bg-red-50 p-4 text-xs leading-5 text-red-900">
                <p className="font-semibold">{t.purgeConsequencesHeading}</p>
                <ul className="mt-1.5 list-disc pl-5">
                  <li>{t.purgeConsequenceConsents}</li>
                  <li>{t.purgeConsequenceSessions}</li>
                  <li>{t.purgeConsequenceMfa}</li>
                  <li>{t.purgeConsequenceDeviceAuth}</li>
                </ul>
                <p className="mt-2">
                  {t.purgeSubNoteLead} <code>sub</code> {t.purgeSubNoteMid}
                  <strong>{t.purgeSubNoteStrong}</strong>
                </p>
              </div>
            ) : (
              <div className="rounded-xl border border-amber-200 bg-amber-50 p-4 text-xs leading-5 text-amber-900">
                <p className="font-semibold">{t.softDeleteRestorableNotice}</p>
                <p className="mt-1.5">{t.softDeleteDescription}</p>
              </div>
            )}

            {REQUIRE_USERNAME_CONFIRMATION && (
              <div className="grid gap-2">
                <Label htmlFor="delete-user-confirm">
                  {t.confirmUsernamePrefix}{' '}
                  <span className="font-mono text-slate-700">{user.preferred_username}</span>{' '}
                  {t.confirmUsernameSuffix}
                </Label>
                <Input
                  id="delete-user-confirm"
                  value={confirmName}
                  onChange={(event) => setConfirmName(event.target.value)}
                  autoFocus
                  autoComplete="off"
                />
              </div>
            )}
          </div>

          <div className="flex justify-end gap-2 border-t border-slate-200 bg-slate-50 px-6 py-4">
            <Button type="button" variant="outline" onClick={onClose} disabled={busy}>
              {t.cancel}
            </Button>
            <Button type="submit" variant="destructive" disabled={busy || !canConfirm}>
              <IconTrash size={16} aria-hidden="true" />
              {purge ? t.purgeConfirm : t.confirmDelete}
            </Button>
          </div>
        </form>
      </Card>
    </div>
  )
}

// DisableUserDialog は無効化 (disable) 前に挟む軽い確認ダイアログ。削除と違い
// 復元可能なため username typing は求めず、影響と復元動線の説明だけで確定させる
// (enable 方向はダイアログ無しで即時実行する)。
export function DisableUserDialog({
  user,
  busy,
  onClose,
  onConfirm,
}: {
  user: AdminUserResponse
  busy: boolean
  onClose: () => void
  onConfirm: () => void
}) {
  const t = useDictionary(adminUsersDictionary)
  const tProvisioning = useDictionary(userProvisioningDictionary)
  const theme = useAdminThemeProps()
  return (
    <Dialog.Root
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <Dialog.Portal {...theme}>
        <Dialog.Backdrop className="fixed inset-0 z-50 bg-slate-950/35 backdrop-blur-[2px]" />
        <Dialog.Popup className="fixed inset-0 z-50 m-auto h-fit w-[calc(100%-2rem)] max-w-lg outline-none">
          <Card className="relative w-full max-w-lg overflow-hidden shadow-2xl">
            <div className="flex items-start justify-between border-b border-slate-200 px-6 py-5">
              <div className="flex gap-3">
                <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-red-50 text-red-700">
                  <IconBan size={18} aria-hidden="true" />
                </span>
                <div>
                  <p className="text-xs font-bold uppercase tracking-[0.12em] text-red-700">
                    {t.accountAccessBadge}
                  </p>
                  <Dialog.Title className="mt-1 text-xl font-semibold">
                    {t.disableAccount}
                  </Dialog.Title>
                  <p className="mt-1 text-sm text-slate-500">
                    {user.name || user.preferred_username} (@{user.preferred_username})
                  </p>
                </div>
              </div>
              <Button variant="ghost" className="px-2.5" onClick={onClose} aria-label={t.close}>
                <IconX size={18} aria-hidden="true" />
              </Button>
            </div>

            <div className="grid gap-5 p-6">
              <div className="rounded-xl border border-red-200 bg-red-50 p-4 text-xs leading-5 text-red-900">
                <p className="font-semibold">{tProvisioning.disableInternalHeading}</p>
                <p className="mt-1">{t.disableConsequencesHeading}</p>
                <ul className="mt-1.5 list-disc pl-5">
                  <li>{t.disableConsequenceLogin}</li>
                  <li>{t.disableConsequenceSessions}</li>
                  <li>{t.disableConsequenceRefresh}</li>
                </ul>
                <p className="mt-2">
                  {t.disableUndoNotePrefix}{' '}
                  <span className="font-semibold">{t.disableUndoNoteEmphasis}</span>{' '}
                  {t.disableUndoNoteSuffix}
                </p>
              </div>
              <DisableDownstreamImpact userID={user.id} />
            </div>

            <div className="flex justify-end gap-2 border-t border-slate-200 bg-slate-50 px-6 py-4">
              <Button type="button" variant="outline" onClick={onClose} disabled={busy}>
                {t.cancel}
              </Button>
              <Button type="button" variant="destructive" disabled={busy} onClick={onConfirm}>
                <IconBan size={16} aria-hidden="true" />
                {t.disableConfirm}
              </Button>
            </div>
          </Card>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

// ResetAuthenticatorDialog は管理者による認証器リセット (第2層) の
// 確認ダイアログ。対象 factor を選んでもらい、削除のみ (代替 factor の登録はしない) で
// あることと、TOTP / WebAuthn を両方失う場合の再登録強制を明示する。
export function ResetAuthenticatorDialog({
  user,
  busy,
  onClose,
  onConfirm,
}: {
  user: AdminUserResponse
  busy: boolean
  onClose: () => void
  onConfirm: (targets: AuthenticatorResetTarget[]) => void
}) {
  const t = useDictionary(adminUsersDictionary)
  const [selected, setSelected] = useState<Record<AuthenticatorResetTarget, boolean>>({
    totp: false,
    webauthn: false,
    recovery_code: false,
  })
  const targets = (Object.keys(selected) as AuthenticatorResetTarget[]).filter(
    (key) => selected[key],
  )

  function toggle(target: AuthenticatorResetTarget) {
    setSelected((prev) => ({ ...prev, [target]: !prev[target] }))
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (targets.length === 0) return
    onConfirm(targets)
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/35 p-5 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="reset-authenticators-title"
    >
      <button
        type="button"
        className="absolute inset-0 cursor-default"
        aria-label={t.close}
        onClick={onClose}
      />
      <Card className="relative w-full max-w-lg overflow-hidden shadow-2xl">
        <div className="flex items-start justify-between border-b border-slate-200 px-6 py-5">
          <div className="flex gap-3">
            <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-red-50 text-red-700">
              <IconShieldX size={18} aria-hidden="true" />
            </span>
            <div>
              <p className="text-xs font-bold uppercase tracking-[0.12em] text-red-700">
                {t.resetAuthenticatorsBadge}
              </p>
              <h2 id="reset-authenticators-title" className="mt-1 text-xl font-semibold">
                {t.resetAuthenticatorsTitle}
              </h2>
              <p className="mt-1 text-sm text-slate-500">
                {user.name || user.preferred_username} (@{user.preferred_username})
              </p>
            </div>
          </div>
          <Button variant="ghost" className="px-2.5" onClick={onClose} aria-label={t.close}>
            <IconX size={18} aria-hidden="true" />
          </Button>
        </div>

        <form onSubmit={handleSubmit}>
          <div className="grid gap-5 p-6">
            <div className="rounded-xl border border-red-200 bg-red-50 p-4 text-xs leading-5 text-red-900">
              <p className="font-semibold">{t.resetAuthenticatorsDescription}</p>
              <p className="mt-1.5">{t.resetConsequenceReenrollment}</p>
              <p className="mt-1.5">{t.resetConsequencePartial}</p>
            </div>

            <div className="grid gap-2">
              <label className="flex items-start gap-2 text-sm text-slate-700">
                <input
                  id="reset-target-totp"
                  type="checkbox"
                  className="mt-0.5"
                  checked={selected.totp}
                  onChange={() => toggle('totp')}
                />
                {t.resetTargetTotp}
              </label>
              <label className="flex items-start gap-2 text-sm text-slate-700">
                <input
                  id="reset-target-webauthn"
                  type="checkbox"
                  className="mt-0.5"
                  checked={selected.webauthn}
                  onChange={() => toggle('webauthn')}
                />
                {t.resetTargetWebauthn}
              </label>
              <label className="flex items-start gap-2 text-sm text-slate-700">
                <input
                  id="reset-target-recovery-code"
                  type="checkbox"
                  className="mt-0.5"
                  checked={selected.recovery_code}
                  onChange={() => toggle('recovery_code')}
                />
                {t.resetTargetRecoveryCode}
              </label>
              {targets.length === 0 && (
                <p className="text-xs text-amber-700">{t.resetTargetsRequired}</p>
              )}
            </div>
          </div>

          <div className="flex justify-end gap-2 border-t border-slate-200 bg-slate-50 px-6 py-4">
            <Button type="button" variant="outline" onClick={onClose} disabled={busy}>
              {t.cancel}
            </Button>
            <Button type="submit" variant="destructive" disabled={busy || targets.length === 0}>
              <IconShieldX size={16} aria-hidden="true" />
              {t.resetConfirm}
            </Button>
          </div>
        </form>
      </Card>
    </div>
  )
}
