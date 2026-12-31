import {
  IconAlertCircle,
  IconArrowRight,
  IconFingerprint,
  IconKey,
  IconLifebuoy,
  IconShieldCheck,
} from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import {
  AuthenticationAPIError,
  continueBrowserFlow,
  loginWithPasskey,
  submitRecoveryCode,
  submitTOTP,
} from '../../api'
import { AuthShell } from '../../components/AuthShell'
import { RejectedFieldError, rejectedFieldProps } from '../../components/RejectedFieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { useDictionary, useLocale } from '../../lib/i18n'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import { localizedErrorMessage } from '../../lib/i18n/errorMessage'
import { totpPageDictionary } from './TotpPage.i18n'

type SecondFactorMethod = 'totp' | 'webauthn' | 'recovery_code'

const methodOrder: SecondFactorMethod[] = ['totp', 'webauthn', 'recovery_code']

export function availableSecondFactorMethods(methods?: string[]): SecondFactorMethod[] {
  const available = methodOrder.filter((method) => (methods ?? ['totp']).includes(method))
  return available.length > 0 ? available : ['totp']
}

// TotpPage は password 認証後の第二要素ステップ。利用できる method (認証アプリ / パスキー /
// リカバリコード) を選択して検証する。
export function TotpPage({
  csrfToken,
  returnTo,
  secondFactorMethods,
  canRememberDevice,
}: {
  csrfToken: string
  returnTo?: string
  secondFactorMethods?: string[]
  canRememberDevice?: boolean
}) {
  const t = useDictionary(totpPageDictionary)
  const tCommon = useDictionary(commonDictionary)
  const methodLabels: Record<SecondFactorMethod, string> = {
    totp: t.methodTotp,
    webauthn: t.methodWebauthn,
    recovery_code: t.methodRecoveryCode,
  }
  const { locale } = useLocale()
  const methods = availableSecondFactorMethods(secondFactorMethods)
  const [method, setMethod] = useState<SecondFactorMethod>(methods[0])
  const [code, setCode] = useState('')
  const [error, setError] = useState('')
  // API が拒否したコードのエラー。コード以外の失敗は error に入れ、欄を不正と示さない。
  const [codeError, setCodeError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  // 記憶の同意は本人が明示的に付ける。既定は off で、リカバリコードでは提示しない
  // (要素喪失時の経路の端末を長期の信頼に足るものとして扱わないため)。
  const [rememberDevice, setRememberDevice] = useState(false)
  const rememberable = (canRememberDevice ?? false) && method !== 'recovery_code'

  function fail(cause: unknown, fallback: string) {
    setError(
      cause instanceof AuthenticationAPIError
        ? localizedErrorMessage(locale, cause.code, cause.message, cause.retryAfterSeconds)
        : fallback,
    )
    setSubmitting(false)
  }

  function failCode(cause: unknown, rejectedCode: string, message: string) {
    if (cause instanceof AuthenticationAPIError && cause.code === rejectedCode) {
      setCodeError(message)
      setSubmitting(false)
      return
    }
    fail(cause, tCommon.networkError)
  }

  async function handleTotp(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setSubmitting(true)
    setError('')
    setCodeError('')
    try {
      continueBrowserFlow(await submitTOTP(csrfToken, code.trim(), returnTo, rememberDevice))
    } catch (cause) {
      failCode(cause, 'invalid_totp', tCommon.totpCodeInvalid)
    }
  }

  async function handleRecovery(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setSubmitting(true)
    setError('')
    setCodeError('')
    try {
      continueBrowserFlow(await submitRecoveryCode(csrfToken, code.trim(), returnTo))
    } catch (cause) {
      failCode(cause, 'invalid_recovery_code', tCommon.recoveryCodeInvalid)
    }
  }

  async function handlePasskey() {
    setSubmitting(true)
    setError('')
    try {
      continueBrowserFlow(await loginWithPasskey(csrfToken, returnTo, rememberDevice))
    } catch (cause) {
      if (cause instanceof DOMException) {
        fail(cause, t.passkeyCancelled)
        return
      }
      fail(cause, t.passkeyFailed)
    }
  }

  function changeCode(next: string) {
    setCode(next)
    setCodeError('')
  }

  function selectMethod(next: SecondFactorMethod) {
    setMethod(next)
    changeCode('')
    setError('')
  }

  return (
    <AuthShell>
      <div className="flex flex-col gap-7">
        <header className="flex flex-col gap-2.5">
          <p className="eyebrow">{t.eyebrow}</p>
          <h2 className="page-title">{t.title}</h2>
          <p className="page-description">{t.description}</p>
        </header>

        {error ? (
          <Alert variant="destructive" className="flex gap-3" aria-live="polite">
            <IconAlertCircle
              className="mt-0.5 shrink-0 text-red-600"
              size={19}
              aria-hidden="true"
            />
            <div>
              <p className="font-semibold">{t.errorTitle}</p>
              <p className="mt-1 text-sm leading-5 text-red-800">{error}</p>
            </div>
          </Alert>
        ) : null}

        {methods.length > 1 ? (
          <div className="flex flex-wrap gap-2" role="tablist" aria-label={t.methodTabsLabel}>
            {methods.map((option) => (
              <Button
                key={option}
                type="button"
                variant={option === method ? 'default' : 'outline'}
                className="h-9 px-3 text-xs"
                aria-pressed={option === method}
                disabled={submitting}
                onClick={() => selectMethod(option)}
              >
                {methodLabels[option]}
              </Button>
            ))}
          </div>
        ) : null}

        {method === 'totp' ? (
          <form onSubmit={handleTotp}>
            <div className="flex flex-col gap-5">
              <div className="flex flex-col gap-2">
                <Label htmlFor="code">{t.codeLabel}</Label>
                <div className="relative">
                  <IconKey
                    aria-hidden="true"
                    className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-slate-400"
                    size={18}
                  />
                  <Input
                    id="code"
                    name="code"
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    pattern="[0-9]{6}"
                    maxLength={6}
                    placeholder="000000"
                    className="pl-10"
                    required
                    autoFocus
                    disabled={submitting}
                    value={code}
                    {...rejectedFieldProps('code-error', codeError)}
                    onChange={(event) => changeCode(event.target.value.replace(/\D/g, ''))}
                  />
                </div>
                <RejectedFieldError id="code-error" message={codeError} />
              </div>
              <Button type="submit" size="lg" className="mt-1 w-full" disabled={submitting}>
                {submitting ? t.verifying : t.verifyCode}
                <IconArrowRight size={18} aria-hidden="true" />
              </Button>
            </div>
          </form>
        ) : null}

        {method === 'webauthn' ? (
          <div className="flex flex-col gap-4">
            <p className="text-sm text-slate-600">{t.webauthnDescription}</p>
            <Button
              type="button"
              size="lg"
              className="w-full"
              disabled={submitting}
              onClick={handlePasskey}
            >
              <IconFingerprint size={18} aria-hidden="true" />
              {submitting ? t.authenticating : t.authenticateWithPasskey}
            </Button>
          </div>
        ) : null}

        {method === 'recovery_code' ? (
          <form onSubmit={handleRecovery}>
            <div className="flex flex-col gap-5">
              <div className="flex flex-col gap-2">
                <Label htmlFor="recovery">{t.recoveryLabel}</Label>
                <div className="relative">
                  <IconLifebuoy
                    aria-hidden="true"
                    className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-slate-400"
                    size={18}
                  />
                  <Input
                    id="recovery"
                    name="recovery"
                    autoComplete="one-time-code"
                    placeholder="xxxxxxxxxx"
                    className="pl-10 font-mono tracking-wider"
                    required
                    autoFocus
                    disabled={submitting}
                    value={code}
                    {...rejectedFieldProps('recovery-error', codeError)}
                    onChange={(event) => changeCode(event.target.value)}
                  />
                </div>
                <RejectedFieldError id="recovery-error" message={codeError} />
                <p className="text-xs text-slate-500">{t.recoveryHint}</p>
              </div>
              <Button type="submit" size="lg" className="mt-1 w-full" disabled={submitting}>
                {submitting ? t.verifying : t.verifyRecoveryCode}
                <IconArrowRight size={18} aria-hidden="true" />
              </Button>
            </div>
          </form>
        ) : null}

        {rememberable ? (
          <div className="flex flex-col gap-1.5">
            <label className="flex items-start gap-2.5 text-sm text-slate-700">
              <input
                type="checkbox"
                name="remember_device"
                className="mt-0.5 size-4 shrink-0 rounded border-slate-300"
                disabled={submitting}
                checked={rememberDevice}
                onChange={(event) => setRememberDevice(event.target.checked)}
              />
              <span>{t.rememberDevice}</span>
            </label>
            <p className="pl-6.5 text-xs leading-5 text-slate-500">{t.rememberDeviceHint}</p>
          </div>
        ) : null}

        <div className="flex items-start gap-3 rounded-xl bg-slate-50 p-3.5 text-xs leading-5 text-slate-600">
          <IconShieldCheck
            className="mt-0.5 shrink-0 text-slate-500"
            size={17}
            aria-hidden="true"
          />
          <p>{t.passkeyFooterNote}</p>
        </div>
      </div>
    </AuthShell>
  )
}
