import type {
  AccountNotificationCategoryPreference,
  AccountNotificationPreferences,
  AccountSecurityResponse,
  AccountTrustedDevice,
  AccountTrustedDeviceListResponse,
  LinkedExternalIdentity,
  RecoveryCodeStatus,
  SecurityNotificationCategory,
  TOTPEnrollmentStart,
  WebAuthnCredentialSummary,
} from '../../types'
import {
  IconAlertTriangle,
  IconArrowRight,
  IconBell,
  IconCircleCheck,
  IconDeviceLaptop,
  IconDeviceMobile,
  IconFingerprint,
  IconKey,
  IconLifebuoy,
  IconShieldLock,
  IconTrash,
} from '@tabler/icons-react'
import { QRCodeSVG } from 'qrcode.react'
import { type FormEvent, useState } from 'react'
import {
  AuthenticationAPIError,
  confirmTotpEnrollment,
  generateRecoveryCodes,
  isWebAuthnSupported,
  registerPasskey,
  removePasskey,
  removeTotpFactor,
  revokeAllTrustedDevices,
  revokeRecoveryCodes,
  revokeTrustedDevice,
  startTotpEnrollment,
  tenantURL,
  updateNotificationPreferences,
} from '../../api'
import { AccountShell } from '../../components/AccountShell'
import { StepUpCancelledError, useStepUpGuard } from '../../components/StepUpDialog'
import { Alert } from '../../components/ui/alert'
import { Toast } from '../../components/ui/toast'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { useDictionary, useLocale } from '../../lib/i18n'
import { localizedErrorMessage } from '../../lib/i18n/errorMessage'
import type { Locale } from '../../lib/i18n/locale'
import { accountSecurityDictionary } from './AccountSecurityPage.i18n'
import { LinkedIdentitiesCard } from './LinkedIdentitiesCard'
import { formatAccountSecurityDateTime } from './accountSecurityPresentation'

function errorMessage(cause: unknown, fallback: string, locale: Locale): string {
  return cause instanceof AuthenticationAPIError
    ? localizedErrorMessage(locale, cause.code, cause.message, cause.retryAfterSeconds)
    : fallback
}

function isInvalidTotpCode(cause: unknown): boolean {
  return cause instanceof AuthenticationAPIError && cause.code === 'invalid_totp'
}

export function AccountSecurityPage({
  csrfToken,
  username,
  isAdmin,
  security,
  linkedIdentities = [],
  trustedDevices: initialTrustedDevices,
  notificationPreferences: initialNotificationPreferences,
}: {
  csrfToken: string
  username: string
  isAdmin: boolean
  security: AccountSecurityResponse
  linkedIdentities?: LinkedExternalIdentity[]
  trustedDevices?: AccountTrustedDeviceListResponse
  notificationPreferences?: AccountNotificationPreferences
}) {
  const t = useDictionary(accountSecurityDictionary)
  const { locale } = useLocale()
  const [enrolled, setEnrolled] = useState(security.totp_enrolled)
  const [enrollment, setEnrollment] = useState<TOTPEnrollmentStart | null>(null)
  const [enrollCode, setEnrollCode] = useState('')
  const [removeCode, setRemoveCode] = useState('')
  // サーバーが拒否した確認コードのエラー。コード以外の失敗は error に入れ、欄を不正と示さない。
  const [enrollCodeError, setEnrollCodeError] = useState('')
  const [removeCodeError, setRemoveCodeError] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [passkeys, setPasskeys] = useState<WebAuthnCredentialSummary[]>(
    security.webauthn_credentials ?? [],
  )
  const [passkeyLabel, setPasskeyLabel] = useState('')
  const [recovery, setRecovery] = useState<RecoveryCodeStatus>(
    security.recovery_codes ?? { total: 0, remaining: 0 },
  )
  const [generatedCodes, setGeneratedCodes] = useState<string[] | null>(null)
  // 記憶済みデバイス。max_age_seconds が 0 のテナントでは節ごと出さない。
  const [trustedDevices, setTrustedDevices] = useState<AccountTrustedDeviceListResponse>(
    initialTrustedDevices ?? { devices: [], max_age_seconds: 0 },
  )
  // セキュリティ通知の受信設定。必須の種別はサーバーが mandatory を付けて返す。
  const [notifications, setNotifications] = useState<AccountNotificationCategoryPreference[]>(
    initialNotificationPreferences?.categories ?? [],
  )
  const { guard, dialog } = useStepUpGuard()

  // 通知を止めることは乗っ取りに気づく手立てを外すことでもあるので、更新は step-up
  // 再認証を要する。サーバーは「止める種別」の集合を丸ごと置き換える。
  async function handleToggleNotification(
    category: SecurityNotificationCategory,
    enabled: boolean,
  ) {
    const disabled = notifications
      .filter((item) => (item.category === category ? !enabled : !item.enabled && !item.mandatory))
      .map((item) => item.category)
    setBusy(true)
    setError('')
    setNotice('')
    try {
      const updated = await guard(() => updateNotificationPreferences(csrfToken, disabled))
      setNotifications(updated.categories)
      setNotice(t.notificationUpdated)
    } catch (cause) {
      if (cause instanceof StepUpCancelledError) return
      setError(errorMessage(cause, t.notificationUpdateFailed, locale))
    } finally {
      setBusy(false)
    }
  }

  // 記憶の取り消しは step-up 再認証を要する機微操作なので guard を通す。
  async function handleRevokeTrustedDevice(id: string) {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await guard(() => revokeTrustedDevice(csrfToken, id))
      setTrustedDevices((current) => ({
        ...current,
        devices: current.devices.filter((device) => device.id !== id),
      }))
      setNotice(t.trustedDeviceRevoked)
    } catch (cause) {
      if (cause instanceof StepUpCancelledError) return
      setError(errorMessage(cause, t.trustedDeviceRevokeFailed, locale))
    } finally {
      setBusy(false)
    }
  }

  async function handleRevokeAllTrustedDevices() {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await guard(() => revokeAllTrustedDevices(csrfToken))
      setTrustedDevices((current) => ({ ...current, devices: [] }))
      setNotice(t.trustedDeviceRevoked)
    } catch (cause) {
      if (cause instanceof StepUpCancelledError) return
      setError(errorMessage(cause, t.trustedDeviceRevokeFailed, locale))
    } finally {
      setBusy(false)
    }
  }

  async function handleRegisterPasskey() {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await registerPasskey(csrfToken, passkeyLabel)
      setPasskeyLabel('')
      // 登録直後は最新一覧を取得するためページを再読み込みする (loader が再取得する)。
      window.location.reload()
    } catch (cause) {
      if (cause instanceof DOMException) {
        setError(t.passkeyCancelled)
      } else {
        setError(errorMessage(cause, t.passkeyRegisterFailed, locale))
      }
      setBusy(false)
    }
  }

  async function handleRemovePasskey(credentialId: string) {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await guard(() => removePasskey(csrfToken, credentialId))
      setPasskeys((current) => current.filter((c) => c.credential_id !== credentialId))
      setNotice(t.passkeyRemoved)
    } catch (cause) {
      if (cause instanceof StepUpCancelledError) return
      setError(errorMessage(cause, t.passkeyRemoveFailed, locale))
    } finally {
      setBusy(false)
    }
  }

  async function handleGenerateRecovery() {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      const result = await guard(() => generateRecoveryCodes(csrfToken))
      setGeneratedCodes(result.codes)
      setRecovery({
        generated_at: result.generated_at,
        total: result.codes.length,
        remaining: result.codes.length,
      })
    } catch (cause) {
      if (cause instanceof StepUpCancelledError) return
      setError(errorMessage(cause, t.recoveryGenerateFailed, locale))
    } finally {
      setBusy(false)
    }
  }

  async function handleRevokeRecovery() {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await guard(() => revokeRecoveryCodes(csrfToken))
      setGeneratedCodes(null)
      setRecovery({ total: 0, remaining: 0 })
      setNotice(t.recoveryRevoked)
    } catch (cause) {
      if (cause instanceof StepUpCancelledError) return
      setError(errorMessage(cause, t.recoveryRevokeFailed, locale))
    } finally {
      setBusy(false)
    }
  }

  async function handleStart() {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      setEnrollment(await startTotpEnrollment(csrfToken))
      setEnrollCode('')
      setEnrollCodeError('')
    } catch (cause) {
      setError(errorMessage(cause, t.totpStartFailed, locale))
    } finally {
      setBusy(false)
    }
  }

  async function handleConfirm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!enrollment) return
    setBusy(true)
    setError('')
    setEnrollCodeError('')
    try {
      await confirmTotpEnrollment(csrfToken, enrollment.secret, enrollCode.trim())
      setEnrolled(true)
      setEnrollment(null)
      setEnrollCode('')
      setNotice(t.totpEnrolled)
    } catch (cause) {
      if (isInvalidTotpCode(cause)) setEnrollCodeError(t.totpCodeInvalid)
      else setError(errorMessage(cause, t.totpEnrollFailed, locale))
    } finally {
      setBusy(false)
    }
  }

  async function handleRemove(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setBusy(true)
    setError('')
    setRemoveCodeError('')
    try {
      await guard(() => removeTotpFactor(csrfToken, removeCode.trim()))
      setEnrolled(false)
      setRemoveCode('')
      setNotice(t.totpRemoved)
    } catch (cause) {
      if (cause instanceof StepUpCancelledError) return
      if (isInvalidTotpCode(cause)) setRemoveCodeError(t.totpCodeInvalid)
      else setError(errorMessage(cause, t.totpRemoveFailed, locale))
    } finally {
      setBusy(false)
    }
  }

  return (
    <AccountShell
      active="security"
      username={username}
      isAdmin={isAdmin}
      title={t.title}
      description={t.description}
    >
      <Toast message={notice} onDismiss={() => setNotice('')} />
      {error ? <Alert variant="destructive">{error}</Alert> : null}

      {security.mfa_enforcement_start_at && !enrolled && passkeys.length === 0 ? (
        <MfaEnforcementWarning startAt={security.mfa_enforcement_start_at} />
      ) : null}

      <PasswordCard passwordChangedAt={security.password_changed_at} />

      <LinkedIdentitiesCard csrfToken={csrfToken} initialIdentities={linkedIdentities} />

      <TotpCard
        enrolled={enrolled}
        enrollment={enrollment}
        enrollCode={enrollCode}
        removeCode={removeCode}
        enrollCodeError={enrollCodeError}
        removeCodeError={removeCodeError}
        busy={busy}
        onStart={handleStart}
        onConfirm={handleConfirm}
        onCancel={() => {
          setEnrollment(null)
          setEnrollCode('')
          setEnrollCodeError('')
          setError('')
        }}
        onEnrollCodeChange={(value) => {
          setEnrollCode(value)
          setEnrollCodeError('')
        }}
        onRemoveCodeChange={(value) => {
          setRemoveCode(value)
          setRemoveCodeError('')
        }}
        onRemove={handleRemove}
      />

      <PasskeysCard
        passkeys={passkeys}
        passkeyLabel={passkeyLabel}
        busy={busy}
        onPasskeyLabelChange={setPasskeyLabel}
        onRegister={handleRegisterPasskey}
        onRemove={handleRemovePasskey}
      />

      <RecoveryCodesCard
        recovery={recovery}
        generatedCodes={generatedCodes}
        busy={busy}
        onGenerate={handleGenerateRecovery}
        onRevoke={handleRevokeRecovery}
      />

      {trustedDevices.max_age_seconds > 0 ? (
        <TrustedDevicesCard
          devices={trustedDevices.devices}
          busy={busy}
          onRevoke={handleRevokeTrustedDevice}
          onRevokeAll={handleRevokeAllTrustedDevices}
        />
      ) : null}

      {notifications.length > 0 ? (
        <NotificationPreferencesCard
          categories={notifications}
          busy={busy}
          onToggle={handleToggleNotification}
        />
      ) : null}

      <div className="flex items-start gap-3 rounded-xl bg-slate-50 p-3.5 text-xs leading-5 text-slate-600">
        <IconShieldLock className="mt-0.5 shrink-0 text-slate-500" size={17} aria-hidden="true" />
        <p>{t.hint}</p>
      </div>
      {dialog}
    </AccountShell>
  )
}

function MfaEnforcementWarning({ startAt }: { startAt: string }) {
  const t = useDictionary(accountSecurityDictionary)
  const { locale } = useLocale()
  return (
    <Card className="flex items-start gap-3 border-amber-200 bg-amber-50/70 p-4">
      <IconAlertTriangle className="mt-0.5 shrink-0 text-amber-600" size={20} aria-hidden="true" />
      <div>
        <p className="text-sm font-semibold text-amber-900">{t.mfaEnforcementTitle}</p>
        <p className="mt-1 text-sm text-amber-900">
          {t.mfaEnforcementWarning.replace(
            '{date}',
            formatAccountSecurityDateTime(startAt, locale, t.noRecord),
          )}
        </p>
      </div>
    </Card>
  )
}

function PasswordCard({ passwordChangedAt }: { passwordChangedAt?: string }) {
  const t = useDictionary(accountSecurityDictionary)
  const { locale } = useLocale()
  return (
    <Card className="flex flex-col gap-4 p-5">
      <div className="flex items-start gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-600">
          <IconKey size={20} aria-hidden="true" />
        </span>
        <div className="min-w-0">
          <p className="text-sm font-semibold text-slate-900">{t.password}</p>
          <p className="mt-1 text-sm text-slate-600">
            {t.changedAt.replace(
              '{date}',
              formatAccountSecurityDateTime(passwordChangedAt, locale, t.noRecord),
            )}
          </p>
        </div>
      </div>
      <div>
        <Button
          variant="outline"
          nativeButton={false}
          render={<a href={tenantURL('/account/password')} />}
        >
          {t.changePassword}
          <IconArrowRight size={16} aria-hidden="true" />
        </Button>
      </div>
    </Card>
  )
}

// 送信の結果として一度だけ現れるので、入力中の検証の FieldError と違い role="alert" で通知する。
function TotpCodeError({ id, message }: { id: string; message?: string }) {
  if (!message) return null
  return (
    <p id={id} role="alert" className="text-xs leading-5 text-destructive">
      {message}
    </p>
  )
}

export function TotpEnrollmentForm({
  enrollment,
  enrollCode,
  codeError,
  busy,
  onConfirm,
  onCancel,
  onEnrollCodeChange,
}: {
  enrollment: TOTPEnrollmentStart
  enrollCode: string
  codeError?: string
  busy: boolean
  onConfirm: (event: FormEvent<HTMLFormElement>) => void
  onCancel: () => void
  onEnrollCodeChange: (value: string) => void
}) {
  const t = useDictionary(accountSecurityDictionary)
  return (
    <form onSubmit={onConfirm} className="grid gap-4 border-t border-slate-100 pt-4">
      <div className="flex flex-col items-center gap-3 border-b border-slate-100 pb-4">
        <p className="text-center text-sm text-slate-700">{t.scanQR}</p>
        <div className="rounded-xl border border-slate-200 bg-white p-3">
          <QRCodeSVG
            value={enrollment.otpauth_uri}
            size={176}
            level="M"
            marginSize={0}
            title={t.qrTitle}
          />
        </div>
      </div>
      <details className="rounded-lg bg-slate-50 px-3.5 py-3 text-sm text-slate-600">
        <summary className="cursor-pointer font-medium text-slate-700">{t.cannotScan}</summary>
        <div className="mt-3 grid gap-1.5">
          <Label htmlFor="totp-secret">{t.setupKey}</Label>
          <Input
            id="totp-secret"
            readOnly
            value={enrollment.secret}
            className="font-mono tracking-wider"
            onFocus={(event) => event.target.select()}
          />
          <p className="mt-1 text-xs text-slate-500">{t.setupHelp}</p>
          <p className="mt-2 break-all text-xs text-slate-400">{enrollment.otpauth_uri}</p>
        </div>
      </details>
      <div className="grid gap-1.5">
        <Label htmlFor="totp-code">{t.totpCode}</Label>
        <Input
          id="totp-code"
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern="[0-9]{6}"
          maxLength={6}
          required
          placeholder="123456"
          value={enrollCode}
          aria-invalid={codeError ? true : undefined}
          aria-describedby={codeError ? 'totp-code-error' : undefined}
          className="font-mono tracking-[0.3em]"
          onChange={(event) => onEnrollCodeChange(event.target.value.replace(/\D/g, ''))}
        />
        <TotpCodeError id="totp-code-error" message={codeError} />
      </div>
      <div className="flex gap-2">
        <Button type="submit" disabled={busy || enrollCode.trim().length !== 6}>
          {busy ? t.enrolling : t.completeEnrollment}
        </Button>
        <Button type="button" variant="ghost" disabled={busy} onClick={onCancel}>
          {t.cancel}
        </Button>
      </div>
    </form>
  )
}

export function TotpRemovalForm({
  removeCode,
  codeError,
  busy,
  onSubmit,
  onRemoveCodeChange,
}: {
  removeCode: string
  codeError?: string
  busy: boolean
  onSubmit: (event: FormEvent<HTMLFormElement>) => void
  onRemoveCodeChange: (value: string) => void
}) {
  const t = useDictionary(accountSecurityDictionary)
  return (
    <form onSubmit={onSubmit} className="grid gap-4 border-t border-slate-100 pt-4">
      <div className="grid gap-1.5">
        <Label htmlFor="remove-code">{t.removalCode}</Label>
        <Input
          id="remove-code"
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern="[0-9]{6}"
          maxLength={6}
          required
          placeholder="123456"
          value={removeCode}
          aria-invalid={codeError ? true : undefined}
          aria-describedby={codeError ? 'remove-code-error' : undefined}
          className="font-mono tracking-[0.3em]"
          onChange={(event) => onRemoveCodeChange(event.target.value.replace(/\D/g, ''))}
        />
        <TotpCodeError id="remove-code-error" message={codeError} />
        <p className="text-xs text-slate-500">{t.removalHelp}</p>
      </div>
      <div>
        <Button
          type="submit"
          variant="destructive"
          disabled={busy || removeCode.trim().length !== 6}
        >
          {busy ? t.removing : t.removeTotp}
        </Button>
      </div>
    </form>
  )
}

function TotpCard({
  enrolled,
  enrollment,
  enrollCode,
  removeCode,
  enrollCodeError,
  removeCodeError,
  busy,
  onStart,
  onConfirm,
  onCancel,
  onEnrollCodeChange,
  onRemoveCodeChange,
  onRemove,
}: {
  enrolled: boolean
  enrollment: TOTPEnrollmentStart | null
  enrollCode: string
  removeCode: string
  enrollCodeError: string
  removeCodeError: string
  busy: boolean
  onStart: () => void
  onConfirm: (event: FormEvent<HTMLFormElement>) => void
  onCancel: () => void
  onEnrollCodeChange: (value: string) => void
  onRemoveCodeChange: (value: string) => void
  onRemove: (event: FormEvent<HTMLFormElement>) => void
}) {
  const t = useDictionary(accountSecurityDictionary)
  return (
    <Card className="flex flex-col gap-4 p-5">
      <div className="flex items-start gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-600">
          <IconDeviceMobile size={20} aria-hidden="true" />
        </span>
        <div className="min-w-0">
          <p className="text-sm font-semibold text-slate-900">{t.totp}</p>
          <p className="mt-1 text-sm text-slate-600">{t.totpDescription}</p>
          <span
            className={`mt-2 inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium ${
              enrolled ? 'bg-emerald-50 text-emerald-700' : 'bg-slate-100 text-slate-600'
            }`}
          >
            {enrolled ? <IconCircleCheck size={13} aria-hidden="true" /> : null}
            {enrolled ? t.configured : t.notConfigured}
          </span>
        </div>
      </div>

      {!enrolled && !enrollment ? (
        <div>
          <Button type="button" onClick={onStart} disabled={busy}>
            {busy ? t.preparing : t.setUpTotp}
          </Button>
        </div>
      ) : null}

      {!enrolled && enrollment ? (
        <TotpEnrollmentForm
          enrollment={enrollment}
          enrollCode={enrollCode}
          codeError={enrollCodeError}
          busy={busy}
          onConfirm={onConfirm}
          onCancel={onCancel}
          onEnrollCodeChange={onEnrollCodeChange}
        />
      ) : null}

      {enrolled ? (
        <TotpRemovalForm
          removeCode={removeCode}
          codeError={removeCodeError}
          busy={busy}
          onSubmit={onRemove}
          onRemoveCodeChange={onRemoveCodeChange}
        />
      ) : null}
    </Card>
  )
}

export function PasskeyList({
  passkeys,
  busy,
  onRemove,
}: {
  passkeys: WebAuthnCredentialSummary[]
  busy: boolean
  onRemove: (credentialId: string) => void
}) {
  const t = useDictionary(accountSecurityDictionary)
  const { locale } = useLocale()
  if (passkeys.length === 0) {
    return <p className="border-t border-slate-100 pt-4 text-sm text-slate-500">{t.noPasskeys}</p>
  }
  return (
    <ul className="flex flex-col gap-2 border-t border-slate-100 pt-4">
      {passkeys.map((passkey) => (
        <li
          key={passkey.credential_id}
          className="flex items-center justify-between gap-3 rounded-lg border border-slate-200 px-3.5 py-2.5"
        >
          <div className="min-w-0">
            <p className="truncate text-sm font-medium text-slate-800">
              {passkey.label ?? t.passkey}
            </p>
            <p className="mt-0.5 text-xs text-slate-500">
              {t.registered.replace(
                '{date}',
                formatAccountSecurityDateTime(passkey.created_at, locale, t.noRecord),
              )}
              {passkey.last_used_at
                ? t.lastUsed.replace(
                    '{date}',
                    formatAccountSecurityDateTime(passkey.last_used_at, locale, t.noRecord),
                  )
                : ''}
            </p>
          </div>
          <Button
            type="button"
            variant="ghost"
            className="h-8 shrink-0 px-2 text-red-600 hover:bg-red-50"
            disabled={busy}
            onClick={() => onRemove(passkey.credential_id)}
          >
            <IconTrash size={16} aria-hidden="true" />
            {t.remove}
          </Button>
        </li>
      ))}
    </ul>
  )
}

export function PasskeyRegisterForm({
  passkeyLabel,
  busy,
  onLabelChange,
  onRegister,
}: {
  passkeyLabel: string
  busy: boolean
  onLabelChange: (value: string) => void
  onRegister: () => void
}) {
  const t = useDictionary(accountSecurityDictionary)
  if (!isWebAuthnSupported()) {
    return <p className="text-sm text-slate-500">{t.unsupported}</p>
  }
  return (
    <div className="flex flex-col gap-2">
      <Label htmlFor="passkey-label">{t.passkeyName}</Label>
      <div className="flex gap-2">
        <Input
          id="passkey-label"
          placeholder={t.passkeyExample}
          maxLength={64}
          value={passkeyLabel}
          disabled={busy}
          onChange={(event) => onLabelChange(event.target.value)}
        />
        <Button type="button" className="shrink-0" onClick={onRegister} disabled={busy}>
          {busy ? t.register : t.registerPasskey}
        </Button>
      </div>
    </div>
  )
}

function PasskeysCard({
  passkeys,
  passkeyLabel,
  busy,
  onPasskeyLabelChange,
  onRegister,
  onRemove,
}: {
  passkeys: WebAuthnCredentialSummary[]
  passkeyLabel: string
  busy: boolean
  onPasskeyLabelChange: (value: string) => void
  onRegister: () => void
  onRemove: (credentialId: string) => void
}) {
  const t = useDictionary(accountSecurityDictionary)
  return (
    <Card className="flex flex-col gap-4 p-5">
      <div className="flex items-start gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-600">
          <IconFingerprint size={20} aria-hidden="true" />
        </span>
        <div className="min-w-0">
          <p className="text-sm font-semibold text-slate-900">{t.passkeys}</p>
          <p className="mt-1 text-sm text-slate-600">{t.passkeysDescription}</p>
        </div>
      </div>

      <PasskeyList passkeys={passkeys} busy={busy} onRemove={onRemove} />
      <PasskeyRegisterForm
        passkeyLabel={passkeyLabel}
        busy={busy}
        onLabelChange={onPasskeyLabelChange}
        onRegister={onRegister}
      />
    </Card>
  )
}

export function RecoveryCodesPanel({
  recovery,
  generatedCodes,
  busy,
  onGenerate,
  onRevoke,
}: {
  recovery: RecoveryCodeStatus
  generatedCodes: string[] | null
  busy: boolean
  onGenerate: () => void
  onRevoke: () => void
}) {
  const t = useDictionary(accountSecurityDictionary)
  return (
    <>
      {generatedCodes ? (
        <div className="flex flex-col gap-3 border-t border-slate-100 pt-4">
          <Alert variant="destructive">{t.codesWarning}</Alert>
          <ul className="grid grid-cols-2 gap-2 rounded-lg bg-slate-50 p-3 font-mono text-sm text-slate-800">
            {generatedCodes.map((code) => (
              <li key={code} className="tracking-wider">
                {code}
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      <div className="flex flex-wrap gap-2 border-t border-slate-100 pt-4">
        <Button type="button" onClick={onGenerate} disabled={busy}>
          {busy ? t.processing : recovery.total > 0 ? t.regenerate : t.generate}
        </Button>
        {recovery.total > 0 ? (
          <Button type="button" variant="outline" onClick={onRevoke} disabled={busy}>
            {t.revokeAll}
          </Button>
        ) : null}
      </div>
      {recovery.total > 0 ? (
        <p className="text-xs text-slate-500">{t.regenerationWarning}</p>
      ) : null}
    </>
  )
}

function RecoveryCodesCard({
  recovery,
  generatedCodes,
  busy,
  onGenerate,
  onRevoke,
}: {
  recovery: RecoveryCodeStatus
  generatedCodes: string[] | null
  busy: boolean
  onGenerate: () => void
  onRevoke: () => void
}) {
  const t = useDictionary(accountSecurityDictionary)
  return (
    <Card className="flex flex-col gap-4 p-5">
      <div className="flex items-start gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-600">
          <IconLifebuoy size={20} aria-hidden="true" />
        </span>
        <div className="min-w-0">
          <p className="text-sm font-semibold text-slate-900">{t.recoveryCodes}</p>
          <p className="mt-1 text-sm text-slate-600">{t.recoveryDescription}</p>
          <span className="mt-2 inline-flex items-center gap-1 rounded-full bg-slate-100 px-2 py-0.5 text-xs font-medium text-slate-600">
            {t.remaining
              .replace('{remaining}', String(recovery.remaining))
              .replace('{total}', String(recovery.total))}
          </span>
        </div>
      </div>

      <RecoveryCodesPanel
        recovery={recovery}
        generatedCodes={generatedCodes}
        busy={busy}
        onGenerate={onGenerate}
        onRevoke={onRevoke}
      />
    </Card>
  )
}

// TrustedDevicesCard は第二要素を省略できるブラウザーの一覧と取り消しを提示する。
// 生の User-Agent は保存していないので、ラベルはブラウザーと OS の系統だけになる。
function TrustedDevicesCard({
  devices,
  busy,
  onRevoke,
  onRevokeAll,
}: {
  devices: AccountTrustedDevice[]
  busy: boolean
  onRevoke: (id: string) => void
  onRevokeAll: () => void
}) {
  const t = useDictionary(accountSecurityDictionary)
  const { locale } = useLocale()
  return (
    <Card className="flex flex-col gap-4 p-5">
      <div className="flex items-start gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-600">
          <IconDeviceLaptop size={20} aria-hidden="true" />
        </span>
        <div className="min-w-0">
          <p className="text-sm font-semibold text-slate-900">{t.trustedDevices}</p>
          <p className="mt-1 text-sm text-slate-600">{t.trustedDevicesDescription}</p>
        </div>
      </div>

      {devices.length === 0 ? (
        <p className="text-sm text-slate-500">{t.trustedDeviceEmpty}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {devices.map((device) => (
            <li
              key={device.id}
              className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 p-3"
            >
              <div className="min-w-0">
                <p className="truncate text-sm font-medium text-slate-900">
                  {device.label || t.trustedDeviceUnknown}
                  {device.current ? (
                    <span className="ml-2 rounded-full bg-slate-100 px-2 py-0.5 text-xs font-medium text-slate-600">
                      {t.trustedDeviceCurrent}
                    </span>
                  ) : null}
                </p>
                <p className="mt-0.5 text-xs text-slate-500">
                  {t.trustedDeviceLastUsed.replace(
                    '{value}',
                    formatAccountSecurityDateTime(device.last_used_at, locale, t.noRecord),
                  )}
                  {' · '}
                  {t.trustedDeviceExpires.replace(
                    '{value}',
                    formatAccountSecurityDateTime(device.expires_at, locale, t.noRecord),
                  )}
                </p>
              </div>
              <Button
                type="button"
                variant="outline"
                className="h-9 px-3 text-xs"
                disabled={busy}
                onClick={() => onRevoke(device.id)}
              >
                {t.trustedDeviceRevoke}
              </Button>
            </li>
          ))}
        </ul>
      )}

      {devices.length > 0 ? (
        <div>
          <Button
            type="button"
            variant="outline"
            className="h-9 px-3 text-xs"
            disabled={busy}
            onClick={onRevokeAll}
          >
            {t.trustedDeviceRevokeAll}
          </Button>
        </div>
      ) : null}
    </Card>
  )
}

// NotificationPreferencesCard はセキュリティ通知の種別ごとの受信設定を提示する。
// 必須の種別はトグルを操作不能にし、「常に通知」であることを明示する。乗っ取りの直後に
// 攻撃者が最初に消すのは通知であり、消せることは通知が無いことと変わらないためである。
function NotificationPreferencesCard({
  categories,
  busy,
  onToggle,
}: {
  categories: AccountNotificationCategoryPreference[]
  busy: boolean
  onToggle: (category: SecurityNotificationCategory, enabled: boolean) => void
}) {
  const t = useDictionary(accountSecurityDictionary)
  const labels: Record<SecurityNotificationCategory, { title: string; hint: string }> = {
    new_device_sign_in: {
      title: t.notificationCategoryNewDeviceSignIn,
      hint: t.notificationCategoryNewDeviceSignInHint,
    },
    credential_change: {
      title: t.notificationCategoryCredentialChange,
      hint: t.notificationCategoryCredentialChangeHint,
    },
    mfa_change: {
      title: t.notificationCategoryMfaChange,
      hint: t.notificationCategoryMfaChangeHint,
    },
    contact_change: {
      title: t.notificationCategoryContactChange,
      hint: t.notificationCategoryContactChangeHint,
    },
    session_revoked: {
      title: t.notificationCategorySessionRevoked,
      hint: t.notificationCategorySessionRevokedHint,
    },
    impersonation: {
      title: t.notificationCategoryImpersonation,
      hint: t.notificationCategoryImpersonationHint,
    },
  }
  return (
    <Card className="flex flex-col gap-4 p-5">
      <div className="flex items-start gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-600">
          <IconBell size={20} aria-hidden="true" />
        </span>
        <div className="min-w-0">
          <p className="text-sm font-semibold text-slate-900">{t.notifications}</p>
          <p className="mt-1 text-sm text-slate-600">{t.notificationsDescription}</p>
        </div>
      </div>

      <ul className="flex flex-col gap-2">
        {categories.map((preference) => {
          const label = labels[preference.category]
          return (
            <li
              key={preference.category}
              className="flex flex-wrap items-start justify-between gap-3 rounded-xl border border-slate-200 p-3"
            >
              <div className="min-w-0">
                <p className="text-sm font-medium text-slate-900">
                  {label.title}
                  {preference.mandatory ? (
                    <span className="ml-2 rounded-full bg-slate-100 px-2 py-0.5 text-xs font-medium text-slate-600">
                      {t.notificationMandatory}
                    </span>
                  ) : null}
                </p>
                <p className="mt-0.5 text-xs text-slate-500">{label.hint}</p>
              </div>
              <label className="flex items-center gap-2 text-xs text-slate-600">
                <input
                  type="checkbox"
                  className="size-4 rounded border-slate-300"
                  checked={preference.enabled}
                  disabled={busy || preference.mandatory}
                  aria-label={label.title}
                  onChange={(event) => onToggle(preference.category, event.target.checked)}
                />
              </label>
            </li>
          )
        })}
      </ul>
    </Card>
  )
}
