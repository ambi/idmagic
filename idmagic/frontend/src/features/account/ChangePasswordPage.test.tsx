import { describe, it, expect, mock } from 'bun:test'
import { screen, fireEvent } from '@testing-library/react'
import { renderWithRouter as renderWithRouterBase } from '../../test/renderWithRouter'
import { passwordViolationMessage } from '../../components/PasswordChangeForm'
import { passwordChangeFormDictionary } from '../../components/PasswordChangeForm.i18n'
import { ChangePasswordPresentation } from './ChangePasswordPage'

const renderWithRouter = (ui: Parameters<typeof renderWithRouterBase>[0]) =>
  renderWithRouterBase(ui, { locale: 'ja' })

describe('passwordViolationMessage', () => {
  it('translates too_short', () => {
    expect(passwordViolationMessage('too_short')).toBe('パスワードが短すぎます。')
  })

  it('translates too_long', () => {
    expect(passwordViolationMessage('too_long')).toBe('パスワードが長すぎます。')
  })

  it('explains guessable passwords', () => {
    expect(passwordViolationMessage('contains_identifier')).toBe(
      'ユーザー名、メールアドレス、製品名を含むパスワードは使用できません。',
    )
    expect(passwordViolationMessage('common')).toBe(
      'よく使われているパスワードのため、使用できません。',
    )
  })

  it('falls back for unknown violations', () => {
    expect(passwordViolationMessage('something_else')).toBe(
      'パスワードがセキュリティ要件を満たしていません。',
    )
  })
})

describe('ChangePasswordPresentation', () => {
  const baseProps = {
    backHref: '/account/profile',
    backLabel: 'プロフィールへ戻る',
    preferredUsername: 'taro',
    showCurrent: false,
    showNew: false,
    error: '',
    success: false,
    submitting: false,
    dialog: null,
    onToggleShowCurrent: mock(),
    onToggleShowNew: mock(),
    onSubmit: mock((event: React.FormEvent<HTMLFormElement>) => event.preventDefault()),
  }

  it('shows the success message once changed', async () => {
    await renderWithRouter(<ChangePasswordPresentation {...baseProps} success />)
    expect(screen.getByText('パスワードを更新しました')).toBeInTheDocument()
  })

  it('shows the error message when present', async () => {
    await renderWithRouter(
      <ChangePasswordPresentation {...baseProps} error="現在のパスワードが一致しません。" />,
    )
    expect(screen.getByText('現在のパスワードが一致しません。')).toBeInTheDocument()
  })

  it('toggles the current password visibility', async () => {
    const onToggleShowCurrent = mock()
    await renderWithRouter(
      <ChangePasswordPresentation {...baseProps} onToggleShowCurrent={onToggleShowCurrent} />,
    )
    const [currentToggle] = screen.getAllByRole('button', { name: 'パスワードを表示' })
    fireEvent.click(currentToggle)
    expect(onToggleShowCurrent).toHaveBeenCalledTimes(1)
  })

  it('renders password fields as masked by default', async () => {
    await renderWithRouter(<ChangePasswordPresentation {...baseProps} />)
    const current = document.getElementById('current_password') as HTMLInputElement
    expect(current.type).toBe('password')
  })

  it('shows password fields as text when show flags are set', async () => {
    await renderWithRouter(<ChangePasswordPresentation {...baseProps} showCurrent showNew />)
    const current = document.getElementById('current_password') as HTMLInputElement
    const next = document.getElementById('new_password') as HTMLInputElement
    expect(current.type).toBe('text')
    expect(next.type).toBe('text')
  })

  it('disables the submit button while submitting', async () => {
    await renderWithRouter(<ChangePasswordPresentation {...baseProps} submitting />)
    expect(
      screen.getByRole('button', { name: passwordChangeFormDictionary.ja.submitting }),
    ).toBeDisabled()
  })
})
