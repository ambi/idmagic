import { IconAlertCircle, IconArrowRight, IconCircleCheck, IconLock } from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import { AuthenticationAPIError, PasswordPolicyError, resetPassword } from '../../api'
import { tenantURL } from '../../api/core'
import { AuthShell } from '../../components/AuthShell'
import { passwordViolationMessage } from '../../components/PasswordChangeForm'
import { passwordChangeFormDictionary } from '../../components/PasswordChangeForm.i18n'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { useDictionary } from '../../lib/i18n'
import { passwordRecoveryDictionary } from './PasswordRecoveryPages.i18n'

export function ResetPasswordPage({ csrfToken, token }: { csrfToken: string; token: string }) {
  const t = useDictionary(passwordRecoveryDictionary)
  const changeText = useDictionary(passwordChangeFormDictionary)
  const [submitting, setSubmitting] = useState(false)
  const [success, setSuccess] = useState(false)
  const [error, setError] = useState(token ? '' : t.invalidResetLink)

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const password = String(new FormData(event.currentTarget).get('new_password') ?? '')
    setSubmitting(true)
    setError('')
    try {
      await resetPassword(csrfToken, token, password)
      setSuccess(true)
    } catch (cause) {
      if (cause instanceof PasswordPolicyError) {
        const reasons = cause.violations.map((violation) =>
          passwordViolationMessage(violation, changeText),
        )
        setError([t.passwordPolicy, ...reasons].join(' '))
      } else if (cause instanceof AuthenticationAPIError) {
        setError(cause.message)
      } else {
        setError(t.networkError)
      }
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <AuthShell>
      <div className="flex flex-col gap-7">
        <header className="flex flex-col gap-2.5">
          <p className="eyebrow">{t.resetEyebrow}</p>
          <h2 className="page-title">{t.resetTitle}</h2>
          <p className="page-description">{t.resetDescription}</p>
        </header>
        {success ? (
          <Alert
            variant="destructive"
            className="flex gap-3 border-emerald-200 bg-emerald-50"
            aria-live="polite"
          >
            <IconCircleCheck className="mt-0.5 text-emerald-600" size={19} aria-hidden="true" />
            <p className="text-sm text-emerald-900">{t.passwordUpdated}</p>
          </Alert>
        ) : null}
        {error ? (
          <Alert variant="destructive" className="flex gap-3" aria-live="polite">
            <IconAlertCircle className="mt-0.5 text-red-600" size={19} aria-hidden="true" />
            <p className="text-sm text-red-800">{error}</p>
          </Alert>
        ) : null}
        {!success ? (
          <ResetPasswordFormPresentation
            token={token}
            submitting={submitting}
            onSubmit={handleSubmit}
          />
        ) : null}
        <a
          className="text-center text-sm font-medium text-blue-700 hover:underline"
          href={tenantURL('/login')}
        >
          {t.returnToSignIn}
        </a>
      </div>
    </AuthShell>
  )
}

export function ResetPasswordFormPresentation({
  token,
  submitting,
  onSubmit,
}: {
  token: string
  submitting: boolean
  onSubmit: (event: FormEvent<HTMLFormElement>) => void
}) {
  const t = useDictionary(passwordRecoveryDictionary)
  return (
    <form onSubmit={onSubmit}>
      <div className="flex flex-col gap-5">
        <div className="flex flex-col gap-2">
          <Label htmlFor="new_password">{t.newPassword}</Label>
          <div className="relative">
            <IconLock
              className="absolute left-3.5 top-1/2 -translate-y-1/2 text-slate-400"
              size={18}
            />
            <Input
              id="new_password"
              name="new_password"
              type="password"
              className="pl-10"
              autoComplete="new-password"
              minLength={12}
              required
              autoFocus
              disabled={!token || submitting}
            />
          </div>
        </div>
        <Button type="submit" size="lg" className="w-full" disabled={!token || submitting}>
          {submitting ? t.updating : t.updatePassword}
          <IconArrowRight size={18} aria-hidden="true" />
        </Button>
      </div>
    </form>
  )
}
