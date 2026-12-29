import { IconAlertCircle, IconShieldLock } from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import { changeRequiredPassword, continueBrowserFlow, tenantURL } from '../../api'
import { AuthShell } from '../../components/AuthShell'
import { PasswordChangeForm, passwordChangeErrorMessage } from '../../components/PasswordChangeForm'
import { passwordChangeFormDictionary } from '../../components/PasswordChangeForm.i18n'
import { Alert } from '../../components/ui/alert'
import { useDictionary, useLocale } from '../../lib/i18n'
import { requiredPasswordChangePageDictionary } from './RequiredPasswordChangePage.i18n'

// RequiredPasswordChangePage は、サインインの途中で必須のパスワードの変更を済ませ、中断した流れへ戻す。
export function RequiredPasswordChangePage({
  csrfToken,
  returnTo,
}: {
  csrfToken: string
  returnTo?: string
}) {
  const t = useDictionary(requiredPasswordChangePageDictionary)
  const formText = useDictionary(passwordChangeFormDictionary)
  const [showCurrent, setShowCurrent] = useState(false)
  const [showNew, setShowNew] = useState(false)
  const { locale } = useLocale()
  const [error, setError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    setSubmitting(true)
    setError('')
    try {
      continueBrowserFlow(
        await changeRequiredPassword(
          csrfToken,
          String(form.get('current_password') ?? ''),
          String(form.get('new_password') ?? ''),
          returnTo,
        ),
      )
    } catch (cause) {
      setError(passwordChangeErrorMessage(cause, formText, locale))
      setSubmitting(false)
    }
  }

  return (
    <AuthShell>
      <div className="flex flex-col gap-6">
        <header className="flex flex-col gap-2.5">
          <p className="eyebrow">{t.eyebrow}</p>
          <h2 className="page-title">{t.title}</h2>
          <p className="page-description">{t.description}</p>
        </header>
        {error ? (
          <Alert variant="destructive" className="flex gap-3" aria-live="polite">
            <IconAlertCircle className="mt-0.5 shrink-0" size={19} aria-hidden="true" />
            <div>
              <p className="font-semibold">{t.failed}</p>
              <p className="mt-1 text-sm leading-5">{error}</p>
            </div>
          </Alert>
        ) : null}
        <PasswordChangeForm
          showCurrent={showCurrent}
          showNew={showNew}
          submitting={submitting}
          submitLabel={t.submit}
          onToggleShowCurrent={() => setShowCurrent((visible) => !visible)}
          onToggleShowNew={() => setShowNew((visible) => !visible)}
          onSubmit={handleSubmit}
        />
        <a
          href={tenantURL('/forgot_password')}
          className="w-fit text-sm font-semibold text-blue-700 hover:underline"
        >
          {t.forgot}
        </a>
        <div className="flex gap-3 rounded-xl bg-slate-50 p-3.5 text-xs text-slate-600">
          <IconShieldLock className="shrink-0" size={17} aria-hidden="true" />
          <p>{t.hint}</p>
        </div>
      </div>
    </AuthShell>
  )
}
