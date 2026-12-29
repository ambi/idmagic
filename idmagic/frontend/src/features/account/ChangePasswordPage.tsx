import {
  IconAlertCircle,
  IconArrowLeft,
  IconCircleCheck,
  IconShieldLock,
} from '@tabler/icons-react'
import { type FormEvent, type ReactNode, useState } from 'react'
import { changePassword, tenantURL } from '../../api'
import { AuthShell } from '../../components/AuthShell'
import { PasswordChangeForm, passwordChangeErrorMessage } from '../../components/PasswordChangeForm'
import { passwordChangeFormDictionary } from '../../components/PasswordChangeForm.i18n'
import { StepUpCancelledError, useStepUpGuard } from '../../components/StepUpDialog'
import { Alert } from '../../components/ui/alert'
import { useDictionary, useLocale } from '../../lib/i18n'
import { changePasswordDictionary } from './ChangePasswordPage.i18n'

export function ChangePasswordPage({
  csrfToken,
  preferredUsername,
  isAdmin,
}: {
  csrfToken: string
  preferredUsername: string
  isAdmin: boolean
}) {
  const t = useDictionary(changePasswordDictionary)
  const formText = useDictionary(passwordChangeFormDictionary)
  const backHref = isAdmin ? tenantURL('/admin') : tenantURL('/account/profile')
  const backLabel = isAdmin ? t.backAdmin : t.backProfile
  const [showCurrent, setShowCurrent] = useState(false)
  const [showNew, setShowNew] = useState(false)
  const { locale } = useLocale()
  const [error, setError] = useState('')
  const [success, setSuccess] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const { guard, dialog } = useStepUpGuard()

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const formEl = event.currentTarget
    const form = new FormData(formEl)
    const current = String(form.get('current_password') ?? '')
    const next = String(form.get('new_password') ?? '')
    setSubmitting(true)
    setError('')
    setSuccess(false)
    try {
      await guard(() => changePassword(csrfToken, current, next))
      setSuccess(true)
      formEl.reset()
    } catch (cause) {
      if (cause instanceof StepUpCancelledError) return
      setError(passwordChangeErrorMessage(cause, formText, locale))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <ChangePasswordPresentation
      backHref={backHref}
      backLabel={backLabel}
      preferredUsername={preferredUsername}
      showCurrent={showCurrent}
      showNew={showNew}
      error={error}
      success={success}
      submitting={submitting}
      dialog={dialog}
      onToggleShowCurrent={() => setShowCurrent((visible) => !visible)}
      onToggleShowNew={() => setShowNew((visible) => !visible)}
      onSubmit={handleSubmit}
    />
  )
}

export function ChangePasswordPresentation({
  backHref,
  backLabel,
  preferredUsername,
  showCurrent,
  showNew,
  error,
  success,
  submitting,
  dialog,
  onToggleShowCurrent,
  onToggleShowNew,
  onSubmit,
}: {
  backHref: string
  backLabel: string
  preferredUsername: string
  showCurrent: boolean
  showNew: boolean
  error: string
  success: boolean
  submitting: boolean
  dialog: ReactNode
  onToggleShowCurrent: () => void
  onToggleShowNew: () => void
  onSubmit: (event: FormEvent<HTMLFormElement>) => void
}) {
  const t = useDictionary(changePasswordDictionary)
  return (
    <AuthShell aside={false}>
      <div className="flex flex-col gap-7">
        <header className="flex flex-col gap-2.5">
          <a
            href={backHref}
            className="inline-flex w-fit items-center gap-1 text-sm font-medium text-slate-500 hover:text-slate-800"
          >
            <IconArrowLeft size={15} aria-hidden="true" />
            {backLabel}
          </a>
          <p className="eyebrow">{t.eyebrow}</p>
          <h2 className="page-title">{t.title}</h2>
          <p className="page-description">
            {preferredUsername
              ? t.description.replace('{name}', preferredUsername)
              : t.descriptionAnonymous}
          </p>
        </header>

        {success ? (
          <Alert
            variant="destructive"
            className="flex gap-3 border-emerald-200 bg-emerald-50"
            aria-live="polite"
          >
            <IconCircleCheck
              className="mt-0.5 shrink-0 text-emerald-600"
              size={19}
              aria-hidden="true"
            />
            <div>
              <p className="font-semibold text-emerald-900">{t.updated}</p>
              <p className="mt-1 text-sm leading-5 text-emerald-900">{t.updatedDescription}</p>
              <a
                href={backHref}
                className="mt-2 inline-flex items-center gap-1 text-sm font-semibold text-emerald-900 hover:underline"
              >
                <IconArrowLeft size={15} aria-hidden="true" />
                {backLabel}
              </a>
            </div>
          </Alert>
        ) : null}

        {error ? (
          <Alert variant="destructive" className="flex gap-3" aria-live="polite">
            <IconAlertCircle
              className="mt-0.5 shrink-0 text-red-600"
              size={19}
              aria-hidden="true"
            />
            <div>
              <p className="font-semibold">{t.failed}</p>
              <p className="mt-1 text-sm leading-5 text-red-800">{error}</p>
            </div>
          </Alert>
        ) : null}

        <PasswordChangeForm
          showCurrent={showCurrent}
          showNew={showNew}
          submitting={submitting}
          submitLabel={t.submit}
          onToggleShowCurrent={onToggleShowCurrent}
          onToggleShowNew={onToggleShowNew}
          onSubmit={onSubmit}
        />

        <div className="flex items-start gap-3 rounded-xl bg-slate-50 p-3.5 text-xs leading-5 text-slate-600">
          <IconShieldLock className="mt-0.5 shrink-0 text-slate-500" size={17} aria-hidden="true" />
          <p>{t.hint}</p>
        </div>
      </div>
      {dialog}
    </AuthShell>
  )
}
