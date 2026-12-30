import type { TenantSignInAside } from '../types'
import { render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, mock } from 'bun:test'
import type { ReactElement } from 'react'
import { CallbackPage } from '../features/auth-flow/CallbackPage'
import { ConsentPage } from '../features/auth-flow/ConsentPage'
import { consentPageDictionary } from '../features/auth-flow/ConsentPage.i18n'
import { DevicePage } from '../features/auth-flow/DevicePage'
import { devicePageDictionary } from '../features/auth-flow/DevicePage.i18n'
import { ForgotPasswordPage } from '../features/auth-flow/ForgotPasswordPage'
import { HomePage } from '../features/auth-flow/HomePage'
import { LoginPage } from '../features/auth-flow/LoginPage'
import { MfaEnrollmentPage } from '../features/auth-flow/MfaEnrollmentPage'
import { ResetPasswordPage } from '../features/auth-flow/ResetPasswordPage'
import { StatusPage } from '../features/auth-flow/StatusPage'
import { TotpPage } from '../features/auth-flow/TotpPage'
import { LocaleProvider } from '../lib/i18n'
import { restoreGlobals, stubGlobal } from '../test/globals'
import { shellDictionary } from '../lib/i18n/shell.i18n'

const shellT = shellDictionary.en
const productAside = { title: shellT.defaultAuthAsideTitle, text: shellT.defaultAuthAsideText }
const tenantAside = { title: 'Welcome to Acme', text: 'Use your work account.' }

const pages: { name: string; page: ReactElement; fallback: { title: string; text: string } }[] = [
  { name: 'login', page: <LoginPage csrfToken="csrf" />, fallback: productAside },
  {
    name: 'consent',
    page: <ConsentPage csrfToken="csrf" clientName="Demo" scopes={['openid']} />,
    fallback: {
      title: consentPageDictionary.en.asideTitle,
      text: consentPageDictionary.en.asideText,
    },
  },
  {
    name: 'device',
    page: <DevicePage csrfToken="csrf" userCode="" />,
    fallback: {
      title: devicePageDictionary.en.asideTitle,
      text: devicePageDictionary.en.asideText,
    },
  },
  {
    name: 'second factor',
    page: <TotpPage csrfToken="csrf" secondFactorMethods={['totp']} />,
    fallback: productAside,
  },
  { name: 'MFA enrollment', page: <MfaEnrollmentPage csrfToken="csrf" />, fallback: productAside },
  {
    name: 'forgot password',
    page: <ForgotPasswordPage csrfToken="csrf" />,
    fallback: productAside,
  },
  {
    name: 'reset password',
    page: <ResetPasswordPage csrfToken="csrf" token="token" />,
    fallback: productAside,
  },
  { name: 'status', page: <StatusPage status="signed-out" />, fallback: productAside },
  { name: 'callback', page: <CallbackPage code="code" />, fallback: productAside },
  { name: 'home', page: <HomePage demoEnabled={false} />, fallback: productAside },
]

// 製品名も同じ応答で届くので、その表示をブランド設定の反映が済んだ合図に使う。
async function renderBranded(page: ReactElement, aside?: TenantSignInAside) {
  stubGlobal(
    'fetch',
    mock((url: string) =>
      Promise.resolve(
        Response.json(
          url.endsWith('/api/branding')
            ? { product_name: 'Acme ID', ...(aside ? { sign_in_aside: aside } : {}) }
            : {},
        ),
      ),
    ),
  )
  render(<LocaleProvider initialLocale="en">{page}</LocaleProvider>)
  await waitFor(() => expect(screen.getAllByText('Acme ID').length).toBeGreaterThan(0))
}

describe('AuthShell tenant aside', () => {
  beforeEach(() => {
    stubGlobal('location', { ...window.location, assign: mock() })
  })
  afterEach(() => restoreGlobals())

  for (const { name, page, fallback } of pages) {
    //spec:covers REQ-TENANCY-052: custom の見出しと本文が、認証画面の固有の文言とデフォルトの文言に優先する。
    it(`shows the tenant text on the ${name} page`, async () => {
      await renderBranded(page, { mode: 'custom', ...tenantAside })
      const aside = screen.getByRole('complementary')
      expect(aside).toHaveTextContent(tenantAside.title)
      expect(aside).toHaveTextContent(tenantAside.text)
      expect(aside).not.toHaveTextContent(fallback.title)
    })

    //spec:covers REQ-TENANCY-052: hidden では、認証画面が側面の枠を省く。
    it(`omits the aside on the ${name} page when hidden`, async () => {
      await renderBranded(page, { mode: 'hidden' })
      expect(screen.queryByRole('complementary')).toBeNull()
    })

    //spec:covers REQ-TENANCY-052: 枠の設定がなければ、同意とデバイスは固有の文言を、ほかの画面は共通のデフォルトの文言を表示する。
    it(`keeps the default text on the ${name} page without a setting`, async () => {
      await renderBranded(page)
      const aside = screen.getByRole('complementary')
      expect(aside).toHaveTextContent(fallback.title)
      expect(aside).toHaveTextContent(fallback.text)
    })
  }
})
