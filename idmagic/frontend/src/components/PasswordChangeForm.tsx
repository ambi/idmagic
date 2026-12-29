import { IconArrowRight, IconEye, IconEyeOff, IconLock } from '@tabler/icons-react'
import type { FormEvent } from 'react'
import { AuthenticationAPIError, PasswordPolicyError } from '../api'
import { useDictionary } from '../lib/i18n'
import { localizedErrorMessage } from '../lib/i18n/errorMessage'
import type { Locale } from '../lib/i18n/locale'
import { passwordChangeFormDictionary } from './PasswordChangeForm.i18n'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Label } from './ui/label'

type PasswordChangeText = typeof passwordChangeFormDictionary.ja

export function passwordViolationMessage(
  violation: string,
  t: PasswordChangeText = passwordChangeFormDictionary.ja,
): string {
  switch (violation) {
    case 'too_short':
      return t.tooShort
    case 'too_long':
      return t.tooLong
    case 'contains_identifier':
      return t.containsIdentifier
    case 'common':
      return t.common
    default:
      return t.policy
  }
}

// passwordChangeErrorMessage は、パスワードの変更の失敗を画面に出す文面へ写す。
export function passwordChangeErrorMessage(
  cause: unknown,
  t: PasswordChangeText,
  locale: Locale,
): string {
  if (cause instanceof PasswordPolicyError) {
    return (
      cause.violations.map((violation) => passwordViolationMessage(violation, t)).join(' ') ||
      cause.message
    )
  }
  if (!(cause instanceof AuthenticationAPIError)) return t.unavailable
  switch (cause.code) {
    case 'access_denied':
      return t.currentMismatch
    case 'password_reuse':
      return t.reuse
    case 'authentication_required':
      return t.sessionExpired
    case 'rate_limited':
      return localizedErrorMessage(locale, cause.code, cause.message, cause.retryAfterSeconds)
    default:
      return cause.message
  }
}

export function PasswordChangeForm({
  showCurrent,
  showNew,
  submitting,
  submitLabel,
  onToggleShowCurrent,
  onToggleShowNew,
  onSubmit,
}: {
  showCurrent: boolean
  showNew: boolean
  submitting: boolean
  submitLabel: string
  onToggleShowCurrent: () => void
  onToggleShowNew: () => void
  onSubmit: (event: FormEvent<HTMLFormElement>) => void
}) {
  const t = useDictionary(passwordChangeFormDictionary)
  return (
    <form onSubmit={onSubmit}>
      <div className="flex flex-col gap-5">
        <div className="flex flex-col gap-2">
          <Label htmlFor="current_password">{t.current}</Label>
          <div className="relative">
            <IconLock
              aria-hidden="true"
              className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-slate-400"
              size={18}
            />
            <Input
              id="current_password"
              type={showCurrent ? 'text' : 'password'}
              name="current_password"
              placeholder={t.currentPlaceholder}
              className="px-10"
              autoComplete="current-password"
              required
              autoFocus
              disabled={submitting}
            />
            <button
              type="button"
              onClick={onToggleShowCurrent}
              className="absolute right-2.5 top-1/2 flex size-8 -translate-y-1/2 cursor-pointer items-center justify-center rounded-md text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-blue-600/30"
              aria-label={showCurrent ? t.hide : t.show}
              aria-pressed={showCurrent}
            >
              {showCurrent ? (
                <IconEyeOff size={18} aria-hidden="true" />
              ) : (
                <IconEye size={18} aria-hidden="true" />
              )}
            </button>
          </div>
        </div>

        <div className="flex flex-col gap-2">
          <Label htmlFor="new_password">{t.new}</Label>
          <div className="relative">
            <IconLock
              aria-hidden="true"
              className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-slate-400"
              size={18}
            />
            <Input
              id="new_password"
              type={showNew ? 'text' : 'password'}
              name="new_password"
              placeholder={t.newPlaceholder}
              className="px-10"
              autoComplete="new-password"
              minLength={12}
              required
              disabled={submitting}
            />
            <button
              type="button"
              onClick={onToggleShowNew}
              className="absolute right-2.5 top-1/2 flex size-8 -translate-y-1/2 cursor-pointer items-center justify-center rounded-md text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-blue-600/30"
              aria-label={showNew ? t.hide : t.show}
              aria-pressed={showNew}
            >
              {showNew ? (
                <IconEyeOff size={18} aria-hidden="true" />
              ) : (
                <IconEye size={18} aria-hidden="true" />
              )}
            </button>
          </div>
        </div>

        <Button type="submit" size="lg" className="mt-1 w-full" disabled={submitting}>
          {submitting ? t.submitting : submitLabel}
          <IconArrowRight size={18} aria-hidden="true" />
        </Button>
      </div>
    </form>
  )
}
