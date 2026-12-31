import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import { ConsentPage } from './ConsentPage'
import { DevicePage } from './DevicePage'
import { EmailVerifyPage } from './EmailVerifyPage'
import { ForgotPasswordPage } from './ForgotPasswordPage'
import { LoginPage } from './LoginPage'
import { MfaEnrollmentPage } from './MfaEnrollmentPage'
import { RequiredPasswordChangePage } from './RequiredPasswordChangePage'
import { ResetPasswordPage } from './ResetPasswordPage'
import { TotpPage } from './TotpPage'
import { loginPageDictionary } from './LoginPage.i18n'
import { mfaEnrollmentPageDictionary } from './MfaEnrollmentPage.i18n'
import { passwordRecoveryDictionary } from './PasswordRecoveryPages.i18n'
import { totpPageDictionary } from './TotpPage.i18n'

// docs/requirements/standards.md の WCAG22-LABELS-ERRORS と WCAG22-STATUS を、認証画面を入口として
// 観測する。行は「すべての認証操作」を対象にしているので、入口は個々の部品ではなく画面で
// あり、8 つある認証画面すべてを通す。
//
// 残る 2 行 (WCAG22-KEYBOARD / WCAG22-FOCUS) は
// idmagic/frontend/tests/e2e/authentication-accessibility.spec.ts が持つ。実キーの走査と算出後の
// スタイルは実ブラウザーにしか無く、ここで書けるのは「クラス名が付いている」までである。

const loginT = loginPageDictionary.en
const recoveryT = passwordRecoveryDictionary.en
const totpT = totpPageDictionary.en
const enrollmentT = mfaEnrollmentPageDictionary.en
const commonT = commonDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

// 画面のブランディングの取得は 204 ではなく JSON の本文で答える。本文のない成功は undefined になる。
const brandingOr204 = (url: string) =>
  url.endsWith('/api/branding') ? response(200, {}) : response(204)

// どの画面も AuthShell がブランディングを、画面によっては自分の初期取得を行う。1 つの本文で
// すべてを賄えるので、既定の取得はまとめて成功させる。
const readyBody = {
  providers: [],
  secret: 'JBSWY3DPEHPK3PXP',
  account_name: 'alice@example.com',
  issuer: 'IdMagic',
}

/**
 * 支援技術が読む名前。label 要素、aria-label、aria-labelledby、title の順に見る。
 * 空文字を返したら、その入力には名前が無い。
 */
function accessibleName(element: Element): string {
  const ariaLabel = element.getAttribute('aria-label')
  if (ariaLabel?.trim()) return ariaLabel.trim()

  const labelledBy = element.getAttribute('aria-labelledby')
  if (labelledBy) {
    const named = labelledBy
      .split(/\s+/)
      .map((id) => document.getElementById(id)?.textContent ?? '')
      .join(' ')
      .trim()
    if (named) return named
  }

  if (element.id) {
    const label = document.querySelector(`label[for="${element.id}"]`)
    if (label?.textContent?.trim()) return label.textContent.trim()
  }

  const wrapping = element.closest('label')
  if (wrapping?.textContent?.trim()) return wrapping.textContent.trim()

  return element.getAttribute('title')?.trim() ?? ''
}

/**
 * 支援技術へ通知される入れ物。`role="alert"` と `role="status"` は暗黙のライブリージョンで、
 * `aria-live` は明示のそれである。どれでもなければ、内容が変わっても読み上げは起きない。
 */
function enclosingLiveRegion(element: Element): Element | null {
  return element.closest('[aria-live], [role="alert"], [role="status"]')
}

/** 画面に出ている入力の識別子。id か name のどちらかで呼ぶ。 */
function renderedInputs(): string[] {
  return [...document.querySelectorAll('input')]
    .filter((input) => input.type !== 'hidden')
    .map((input) => input.id || input.name || `(${input.type})`)
    .sort()
}

function unnamedInputs(): string[] {
  return [...document.querySelectorAll('input')]
    .filter((input) => input.type !== 'hidden')
    .filter((input) => accessibleName(input) === '')
    .map((input) => input.id || input.name || `(${input.type})`)
    .sort()
}

/**
 * 名前付きの認証画面と、そこに出るはずの入力。`inputs` を書いておかないと、画面が何も
 * 描画できていないときにも「名前の無い入力は 0 件」で通ってしまう。
 */
const authenticationScreens: { name: string; inputs: string[]; render: () => void }[] = [
  {
    name: 'login',
    inputs: ['password', 'username'],
    render: () => render(<LoginPage csrfToken="csrf" returnTo="/return" />),
  },
  {
    name: 'totp',
    inputs: ['code', 'remember_device'],
    render: () =>
      render(
        <TotpPage
          csrfToken="csrf"
          secondFactorMethods={['totp', 'webauthn', 'recovery_code']}
          canRememberDevice
        />,
      ),
  },
  {
    name: 'mfa-enrollment',
    inputs: ['enrollment-code'],
    render: () => render(<MfaEnrollmentPage csrfToken="csrf" />),
  },
  {
    name: 'required-password-change',
    inputs: ['current_password', 'new_password'],
    render: () => render(<RequiredPasswordChangePage csrfToken="csrf" />),
  },
  {
    name: 'device',
    inputs: ['user-code'],
    render: () => render(<DevicePage csrfToken="csrf" userCode="ABCD-EFGH" />),
  },
  {
    name: 'forgot-password',
    inputs: ['email'],
    render: () => render(<ForgotPasswordPage csrfToken="csrf" />),
  },
  {
    name: 'reset-password',
    inputs: ['new_password'],
    render: () => render(<ResetPasswordPage csrfToken="csrf" token="reset-token" />),
  },
  {
    name: 'email-verify',
    inputs: [],
    render: () => render(<EmailVerifyPage csrfToken="csrf" token="tok" />),
  },
  {
    name: 'consent',
    inputs: [],
    render: () => render(<ConsentPage csrfToken="csrf" clientName="Portal" scopes={['openid']} />),
  },
]

describe('authentication screen accessibility', () => {
  const originalLocation = window.location

  beforeEach(() => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal('fetch', mock().mockResolvedValue(response(200, readyBody)))
  })

  afterEach(() => restoreGlobals())

  //spec:covers WCAG22-LABELS-ERRORS: どの認証画面でも、すべての入力が支援技術から読める名前を持つ。
  it('gives every input on every authentication screen an accessible name', async () => {
    for (const authenticationScreen of authenticationScreens) {
      document.body.innerHTML = ''
      authenticationScreen.render()
      // 取得のあとに現れる入力があるので、期待する入力が揃うまで待つ。ここが揃わないまま
      // 名前を数えると、描画できていない画面が「名前の無い入力は 0 件」で通ってしまう。
      await waitFor(() =>
        expect({ screen: authenticationScreen.name, inputs: renderedInputs() }).toEqual({
          screen: authenticationScreen.name,
          inputs: [...authenticationScreen.inputs].sort(),
        }),
      )
      expect({ screen: authenticationScreen.name, unnamed: unnamedInputs() }).toEqual({
        screen: authenticationScreen.name,
        unnamed: [],
      })
    }
  })

  //spec:covers WCAG22-LABELS-ERRORS: 送信の失敗はテキストで識別され、直せる失敗はその直し方を述べる。
  // 表示するのは backend の生の本文ではなく、対応付けた文言である。生の本文をそのまま出す
  // 実装は、識別はできても修正方法を示せない。
  it('identifies a failed submission in text and states how to correct it', async () => {
    stubGlobal(
      'fetch',
      mock((_input: RequestInfo | URL, init?: RequestInit) =>
        Promise.resolve(
          init?.method === 'POST'
            ? response(403, { error: 'csrf_token', message: 'csrf token mismatch' })
            : response(200, readyBody),
        ),
      ),
    )
    render(<LoginPage csrfToken="csrf" returnTo="/return" />)
    fireEvent.change(screen.getByLabelText(loginT.usernameLabel), { target: { value: 'alice' } })
    fireEvent.change(screen.getByLabelText(loginT.passwordLabel), { target: { value: 'secret' } })
    fireEvent.click(screen.getByRole('button', { name: loginT.submit }))

    const alert = await screen.findByRole('alert')
    // 「ページを再読み込みして、もう一度お試しください」— 次にとる行動を述べている。
    expect(alert).toHaveTextContent(commonT.csrfToken)
    expect(alert).not.toHaveTextContent('csrf token mismatch')

    // 入力の内容そのものが不正な失敗でも、直し方が本文に出る。
    document.body.innerHTML = ''
    stubGlobal(
      'fetch',
      mock().mockResolvedValue(
        response(422, { type: 'urn:idmagic:error:password_policy', violations: ['too_short'] }),
      ),
    )
    render(<ResetPasswordPage csrfToken="csrf" token="reset-token" />)
    fireEvent.change(screen.getByLabelText(recoveryT.newPassword), {
      target: { value: 'a long new password' },
    })
    fireEvent.click(screen.getByRole('button', { name: recoveryT.updatePassword }))
    expect(await screen.findByRole('alert')).toHaveTextContent(recoveryT.passwordPolicy)
  })

  const codeForms = [
    {
      name: 'authenticator app',
      endpoint: '/api/auth/totp',
      render: () => render(<TotpPage csrfToken="csrf" />),
      label: totpT.codeLabel,
      submit: totpT.verifyCode,
      status: 401,
      code: 'invalid_totp',
      message: commonT.totpCodeInvalid,
    },
    {
      name: 'recovery',
      endpoint: '/api/auth/recovery-code',
      render: () => render(<TotpPage csrfToken="csrf" secondFactorMethods={['recovery_code']} />),
      label: totpT.recoveryLabel,
      submit: totpT.verifyRecoveryCode,
      status: 401,
      code: 'invalid_recovery_code',
      message: commonT.recoveryCodeInvalid,
    },
    {
      name: 'enrollment',
      endpoint: '/api/auth/mfa/enrollment/totp/confirm',
      render: () => render(<MfaEnrollmentPage csrfToken="csrf" />),
      label: enrollmentT.verificationCode,
      submit: enrollmentT.submit,
      status: 400,
      code: 'invalid_totp',
      message: commonT.totpCodeInvalid,
    },
  ]
  for (const form of codeForms) {
    const submitCode = async (status: number, code: string) => {
      stubGlobal(
        'fetch',
        mock((url: string) =>
          Promise.resolve(
            url.endsWith(form.endpoint)
              ? response(status, { type: `urn:idmagic:error:${code}`, detail: 'Server detail.' })
              : response(200, readyBody),
          ),
        ),
      )
      form.render()
      const input = await screen.findByLabelText(form.label)
      fireEvent.change(input, { target: { value: '000000' } })
      fireEvent.click(screen.getByRole('button', { name: form.submit }))
      return input
    }

    //spec:covers WCAG22-LABELS-ERRORS, WCAG22-STATUS: 拒否されたコードの欄を不正と示し、直し方を欄の説明と一つの alert で伝え、入力を残し、直し始めたら消すこと
    it(`ties a rejected ${form.name} code to its field until it is edited`, async () => {
      const input = await submitCode(form.status, form.code)

      expect(await screen.findByRole('alert')).toHaveTextContent(form.message)
      expect(input).toBeInvalid()
      expect(input).toHaveAccessibleDescription(form.message)
      expect(input).toHaveValue('000000')
      expect(screen.getByRole('button', { name: form.submit })).toBeEnabled()

      fireEvent.change(input, { target: { value: '00000' } })
      expect(input).not.toHaveAttribute('aria-invalid')
      expect(input).not.toHaveAttribute('aria-describedby')
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    })

    //spec:covers WCAG22-LABELS-ERRORS, WCAG22-STATUS: コード以外の失敗は alert で伝え、コードの欄を不正と示さないこと
    it(`does not blame the ${form.name} code field for other failures`, async () => {
      const input = await submitCode(503, 'mfa_unavailable')

      expect(await screen.findByRole('alert')).toHaveTextContent('Server detail.')
      expect(input).not.toHaveAttribute('aria-invalid')
      expect(input).not.toHaveAttribute('aria-describedby')
    })
  }

  // 方法を切り替えると、別の欄に前のコードのエラーを引き継がない。
  it('drops the rejected code error when another verification method is selected', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) =>
        Promise.resolve(
          url.endsWith('/api/auth/totp')
            ? response(401, { type: 'urn:idmagic:error:invalid_totp' })
            : response(200, readyBody),
        ),
      ),
    )
    render(<TotpPage csrfToken="csrf" secondFactorMethods={['totp', 'recovery_code']} />)
    fireEvent.change(screen.getByLabelText(totpT.codeLabel), { target: { value: '000000' } })
    fireEvent.click(screen.getByRole('button', { name: totpT.verifyCode }))
    await screen.findByRole('alert')

    fireEvent.click(screen.getByRole('button', { name: totpT.methodRecoveryCode }))

    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByLabelText(totpT.recoveryLabel)).not.toHaveAttribute('aria-invalid')
  })

  //spec:covers WCAG22-STATUS: 結果と送信エラーの入れ物はライブリージョンであり、状態が変わっても
  // フォーカスは動かない。フォーカスを結果へ移す実装は、読み上げは起きても操作の文脈を
  // 奪うので、この行が禁じている側である。
  it('announces a submission failure through a live region without moving focus', async () => {
    stubGlobal(
      'fetch',
      mock((_input: RequestInfo | URL, init?: RequestInit) =>
        Promise.resolve(
          init?.method === 'POST'
            ? response(401, { error: 'invalid_credentials' })
            : response(200, readyBody),
        ),
      ),
    )
    render(<LoginPage csrfToken="csrf" returnTo="/return" />)
    const password = screen.getByLabelText(loginT.passwordLabel)
    fireEvent.change(screen.getByLabelText(loginT.usernameLabel), { target: { value: 'alice' } })
    fireEvent.change(password, { target: { value: 'wrong' } })
    ;(password as HTMLInputElement).focus()
    expect(document.activeElement).toBe(password)

    fireEvent.click(screen.getByRole('button', { name: loginT.submit }))

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent(commonT.invalidCredentials)
    // 送信の結果はフォーカスを奪わずに知らされる。
    expect(document.activeElement).toBe(password)
  })

  //spec:covers WCAG22-STATUS: 成功の通知も同じ扱いを受ける。失敗だけをライブリージョンに入れる実装は、
  // 「認証結果や送信エラーを」と 2 つ挙げているこの行の片方しか満たさない。
  it('announces a successful submission through a live region without moving focus', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) => Promise.resolve(brandingOr204(url))),
    )
    render(<ForgotPasswordPage csrfToken="csrf" />)
    const email = screen.getByLabelText(recoveryT.emailAddress)
    fireEvent.change(email, { target: { value: 'alice@example.com' } })
    ;(email as HTMLInputElement).focus()

    fireEvent.click(screen.getByRole('button', { name: recoveryT.sendResetLink }))

    const sent = await screen.findByText(recoveryT.resetSent)
    expect(enclosingLiveRegion(sent)).not.toBeNull()
    expect(document.activeElement).toBe(email)
  })
})
