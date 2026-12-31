import type {
  AccountSecurityResponse,
  RecoveryCodeStatus,
  TOTPEnrollmentStart,
  WebAuthnCredentialSummary,
} from '../../types'
import { describe, it, expect, beforeAll, afterAll, afterEach, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { render, screen, fireEvent, waitFor, within } from '@testing-library/react'
import { renderWithRouter as renderWithRouterBase } from '../../test/renderWithRouter'
import {
  AccountSecurityPage,
  PasskeyList,
  PasskeyRegisterForm,
  RecoveryCodesPanel,
  TotpEnrollmentForm,
  TotpRemovalForm,
} from './AccountSecurityPage'
import { accountSecurityDictionary } from './AccountSecurityPage.i18n'
import { formatAccountSecurityDateTime } from './accountSecurityPresentation'
import { commonDictionary } from '../../lib/i18n/common.i18n'

const renderWithRouter = (ui: Parameters<typeof renderWithRouterBase>[0]) =>
  renderWithRouterBase(ui)
const t = accountSecurityDictionary.en
const commonT = commonDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

// isWebAuthnSupported() は window.PublicKeyCredential の有無で判定するため、
// jsdom (未対応) でも「対応ブラウザ」の分岐をテストできるよう一時的に定義する。
beforeAll(() => {
  Object.defineProperty(window, 'PublicKeyCredential', { value: class {}, configurable: true })
})

afterAll(() => {
  delete (window as { PublicKeyCredential?: unknown }).PublicKeyCredential
})

describe('formatAccountSecurityDateTime', () => {
  it('returns the English no-record label when no value is given', () => {
    expect(formatAccountSecurityDateTime(undefined)).toBe(t.noRecord)
  })

  it('formats a valid ISO date string', () => {
    expect(formatAccountSecurityDateTime('2026-01-15T10:30:00Z')).toContain('2026')
  })
})

describe('TotpEnrollmentForm', () => {
  const enrollment: TOTPEnrollmentStart = {
    secret: 'SECRET123',
    otpauth_uri: 'otpauth://totp/test',
    account_name: 'taro',
    issuer: 'idmagic',
  }

  it('reports digit-only code changes', () => {
    const onEnrollCodeChange = mock()
    render(
      <TotpEnrollmentForm
        enrollment={enrollment}
        enrollCode=""
        busy={false}
        onConfirm={mock()}
        onCancel={mock()}
        onEnrollCodeChange={onEnrollCodeChange}
      />,
    )
    fireEvent.change(screen.getByLabelText(t.totpCode), {
      target: { value: 'ab12cd' },
    })
    expect(onEnrollCodeChange).toHaveBeenCalledWith('12')
  })

  it('disables submit until 6 digits are entered', () => {
    render(
      <TotpEnrollmentForm
        enrollment={enrollment}
        enrollCode="123"
        busy={false}
        onConfirm={mock()}
        onCancel={mock()}
        onEnrollCodeChange={mock()}
      />,
    )
    expect(screen.getByRole('button', { name: t.completeEnrollment })).toBeDisabled()
  })

  it('calls onCancel when cancel is clicked', () => {
    const onCancel = mock()
    render(
      <TotpEnrollmentForm
        enrollment={enrollment}
        enrollCode=""
        busy={false}
        onConfirm={mock()}
        onCancel={onCancel}
        onEnrollCodeChange={mock()}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: t.cancel }))
    expect(onCancel).toHaveBeenCalledTimes(1)
  })
})

describe('TotpRemovalForm', () => {
  it('disables the remove button until 6 digits are entered', () => {
    render(
      <TotpRemovalForm
        removeCode="12"
        busy={false}
        onSubmit={mock()}
        onRemoveCodeChange={mock()}
      />,
    )
    expect(screen.getByRole('button', { name: t.removeTotp })).toBeDisabled()
  })

  it('enables the remove button once 6 digits are entered', () => {
    render(
      <TotpRemovalForm
        removeCode="123456"
        busy={false}
        onSubmit={mock()}
        onRemoveCodeChange={mock()}
      />,
    )
    expect(screen.getByRole('button', { name: t.removeTotp })).toBeEnabled()
  })
})

describe('PasskeyList', () => {
  const passkey: WebAuthnCredentialSummary = {
    credential_id: 'cred-1',
    label: 'MacBook',
    transports: ['internal'],
    created_at: '2026-01-01T00:00:00Z',
  }

  it('shows an empty state when there are no passkeys', () => {
    render(<PasskeyList passkeys={[]} busy={false} onRemove={mock()} />)
    expect(screen.getByText(t.noPasskeys)).toBeInTheDocument()
  })

  it('calls onRemove with the credential id', () => {
    const onRemove = mock()
    render(<PasskeyList passkeys={[passkey]} busy={false} onRemove={onRemove} />)
    fireEvent.click(screen.getByRole('button', { name: t.remove }))
    expect(onRemove).toHaveBeenCalledWith('cred-1')
  })
})

describe('PasskeyRegisterForm', () => {
  it('reports label changes', () => {
    const onLabelChange = mock()
    render(
      <PasskeyRegisterForm
        passkeyLabel=""
        busy={false}
        onLabelChange={onLabelChange}
        onRegister={mock()}
      />,
    )
    fireEvent.change(screen.getByLabelText(t.passkeyName), {
      target: { value: 'My Key' },
    })
    expect(onLabelChange).toHaveBeenCalledWith('My Key')
  })

  it('calls onRegister when the button is clicked', () => {
    const onRegister = mock()
    render(
      <PasskeyRegisterForm
        passkeyLabel="My Key"
        busy={false}
        onLabelChange={mock()}
        onRegister={onRegister}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: t.registerPasskey }))
    expect(onRegister).toHaveBeenCalledTimes(1)
  })
})

describe('RecoveryCodesPanel', () => {
  const emptyRecovery: RecoveryCodeStatus = { total: 0, remaining: 0 }
  const activeRecovery: RecoveryCodeStatus = { total: 8, remaining: 5 }

  it('shows the Generate label when there are no codes yet', () => {
    render(
      <RecoveryCodesPanel
        recovery={emptyRecovery}
        generatedCodes={null}
        busy={false}
        onGenerate={mock()}
        onRevoke={mock()}
      />,
    )
    expect(screen.getByRole('button', { name: t.generate })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: t.revokeAll })).not.toBeInTheDocument()
  })

  it('shows the Regenerate label and revoke button once codes exist', () => {
    render(
      <RecoveryCodesPanel
        recovery={activeRecovery}
        generatedCodes={null}
        busy={false}
        onGenerate={mock()}
        onRevoke={mock()}
      />,
    )
    expect(screen.getByRole('button', { name: t.regenerate })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.revokeAll })).toBeInTheDocument()
  })

  it('renders generated codes when present', () => {
    render(
      <RecoveryCodesPanel
        recovery={activeRecovery}
        generatedCodes={['aaaa-bbbb', 'cccc-dddd']}
        busy={false}
        onGenerate={mock()}
        onRevoke={mock()}
      />,
    )
    expect(screen.getByText('aaaa-bbbb')).toBeInTheDocument()
    expect(screen.getByText('cccc-dddd')).toBeInTheDocument()
  })

  it('calls onRevoke when the revoke button is clicked', () => {
    const onRevoke = mock()
    render(
      <RecoveryCodesPanel
        recovery={activeRecovery}
        generatedCodes={null}
        busy={false}
        onGenerate={mock()}
        onRevoke={onRevoke}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: t.revokeAll }))
    expect(onRevoke).toHaveBeenCalledTimes(1)
  })
})

describe('AccountSecurityPage', () => {
  const security: AccountSecurityResponse = {
    totp_enrolled: false,
    factors: [],
    webauthn_credentials: [],
    recovery_codes: { total: 0, remaining: 0 },
  }
  const enrollment: TOTPEnrollmentStart = {
    secret: 'SECRET123',
    otpauth_uri: 'otpauth://totp/test',
    account_name: 'taro',
    issuer: 'idmagic',
  }

  afterEach(() => restoreGlobals())

  describe('MFA enforcement warning', () => {
    const enforcementStart = '2026-10-01T00:00:00Z'
    const warningText = t.mfaEnforcementWarning.replace(
      '{date}',
      formatAccountSecurityDateTime(enforcementStart, 'en'),
    )

    it('warns an unenrolled user of the enforcement date and asks them to enroll', async () => {
      await renderWithRouterBase(
        <AccountSecurityPage
          csrfToken="csrf"
          username="taro"
          isAdmin={false}
          security={{ ...security, mfa_enforcement_start_at: enforcementStart }}
        />,
      )
      expect(screen.getByText(t.mfaEnforcementTitle)).toBeInTheDocument()
      expect(screen.getByText(warningText)).toBeInTheDocument()
    })

    it('shows no warning when the response carries no enforcement date', async () => {
      await renderWithRouterBase(
        <AccountSecurityPage
          csrfToken="csrf"
          username="taro"
          isAdmin={false}
          security={security}
        />,
      )
      expect(screen.queryByText(t.mfaEnforcementTitle)).not.toBeInTheDocument()
    })

    it('removes the warning once the user enrolls an authenticator app', async () => {
      stubGlobal(
        'fetch',
        mock((url: string) => {
          if (url.includes('/mfa/totp/enroll/start'))
            return Promise.resolve(response(200, enrollment))
          if (url.includes('/mfa/totp/enroll/confirm')) return Promise.resolve(response(204))
          throw new Error(`unexpected fetch ${url}`)
        }),
      )
      await renderWithRouterBase(
        <AccountSecurityPage
          csrfToken="csrf"
          username="taro"
          isAdmin={false}
          security={{ ...security, mfa_enforcement_start_at: enforcementStart }}
        />,
      )
      fireEvent.click(screen.getByRole('button', { name: t.setUpTotp }))
      fireEvent.change(await screen.findByLabelText(t.totpCode), {
        target: { value: '123456' },
      })
      fireEvent.click(screen.getByRole('button', { name: t.completeEnrollment }))

      expect(await screen.findByText(t.totpEnrolled)).toBeInTheDocument()
      expect(screen.queryByText(t.mfaEnforcementTitle)).not.toBeInTheDocument()
    })
  })

  //spec:covers WCAG22-STATUS: TOTP の登録結果を status で通知する。
  it('enrolls a TOTP factor and shows a success notice', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/mfa/totp/enroll/start'))
          return Promise.resolve(response(200, enrollment))
        if (url.includes('/mfa/totp/enroll/confirm')) return Promise.resolve(response(204))
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouterBase(
      <AccountSecurityPage csrfToken="csrf" username="taro" isAdmin={false} security={security} />,
    )
    fireEvent.click(screen.getByRole('button', { name: t.setUpTotp }))
    fireEvent.change(await screen.findByLabelText(t.totpCode), {
      target: { value: '123456' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.completeEnrollment }))

    expect(await screen.findByRole('status')).toHaveTextContent(t.totpEnrolled)
    expect(screen.getByText(t.configured)).toBeInTheDocument()
  })

  // 登録と解除の確認コードの欄は、同じ規則でエラーを示す。
  const codeForms = [
    {
      name: 'enrollment',
      enrolled: false,
      endpoint: '/mfa/totp/enroll/confirm',
      label: t.totpCode,
      submit: t.completeEnrollment,
      failed: t.totpEnrollFailed,
    },
    {
      name: 'removal',
      enrolled: true,
      endpoint: '/mfa/totp/remove',
      label: t.removalCode,
      submit: t.removeTotp,
      failed: t.totpRemoveFailed,
    },
  ]

  for (const form of codeForms) {
    const submitCode = async (answer: () => Promise<unknown>) => {
      stubGlobal(
        'fetch',
        mock((url: string) => {
          if (url.includes('/mfa/totp/enroll/start'))
            return Promise.resolve(response(200, enrollment))
          if (url.includes(form.endpoint)) return answer()
          throw new Error(`unexpected fetch ${url}`)
        }),
      )
      await renderWithRouter(
        <AccountSecurityPage
          csrfToken="csrf"
          username="taro"
          isAdmin={false}
          security={{ ...security, totp_enrolled: form.enrolled }}
        />,
      )
      if (!form.enrolled) fireEvent.click(screen.getByRole('button', { name: t.setUpTotp }))
      const input = await screen.findByLabelText(form.label)
      fireEvent.change(input, { target: { value: '000000' } })
      fireEvent.click(screen.getByRole('button', { name: form.submit }))
      return input
    }
    const invalidTotp = () =>
      Promise.resolve(
        response(400, {
          type: 'urn:idmagic:error:invalid_totp',
          detail: 'Check the authentication code.',
        }),
      )

    //spec:covers WCAG22-LABELS-ERRORS, WCAG22-STATUS: 拒否された確認コードの欄を不正と示し、直し方を欄の説明と一つの alert で伝え、入力を残すこと
    it(`ties a rejected code to the ${form.name} code field`, async () => {
      const input = await submitCode(invalidTotp)

      expect(await screen.findByRole('alert')).toHaveTextContent(commonT.totpCodeInvalid)
      expect(input).toBeInvalid()
      expect(input).toHaveAccessibleDescription(commonT.totpCodeInvalid)
      expect(input).toHaveValue('000000')
      expect(screen.getByRole('button', { name: form.submit })).toBeEnabled()
    })

    //spec:covers WCAG22-LABELS-ERRORS: 確認コードを直し始めたら、前のコードのエラーを欄から外すこと
    it(`clears the rejected code error when the ${form.name} code is edited`, async () => {
      const input = await submitCode(invalidTotp)
      await screen.findByRole('alert')

      fireEvent.change(input, { target: { value: '00000' } })

      expect(input).not.toHaveAttribute('aria-invalid')
      expect(input).not.toHaveAttribute('aria-describedby')
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    })

    const otherFailures = [
      {
        cause: 'a lost connection',
        answer: () => Promise.reject(new TypeError('Failed to fetch')),
        message: form.failed,
      },
      {
        cause: 'a rate limit',
        answer: () => Promise.resolve(response(429, { type: 'urn:idmagic:error:rate_limited' })),
        message: commonT.rateLimited,
      },
    ]
    for (const { cause, answer, message } of otherFailures) {
      //spec:covers WCAG22-LABELS-ERRORS, WCAG22-STATUS: コード以外の失敗は alert で伝え、確認コードの欄を不正と示さないこと
      it(`does not blame the ${form.name} code field for ${cause}`, async () => {
        const input = await submitCode(answer)

        expect(await screen.findByRole('alert')).toHaveTextContent(message)
        expect(input).not.toHaveAttribute('aria-invalid')
        expect(input).not.toHaveAttribute('aria-describedby')
      })
    }
  }

  it('leaves the removal code field valid when step-up re-authentication is cancelled', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/mfa/totp/remove'))
          return Promise.resolve(response(403, { type: 'urn:idmagic:error:step_up_required' }))
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(
      <AccountSecurityPage
        csrfToken="csrf"
        username="taro"
        isAdmin={false}
        security={{ ...security, totp_enrolled: true }}
      />,
    )
    fireEvent.change(screen.getByLabelText(t.removalCode), { target: { value: '123456' } })
    fireEvent.click(screen.getByRole('button', { name: t.removeTotp }))
    const dialog = await screen.findByRole('dialog')
    fireEvent.click(within(dialog).getByRole('button', { name: commonT.cancel }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByLabelText(t.removalCode)).not.toHaveAttribute('aria-invalid')
    expect(screen.getByLabelText(t.removalCode)).toHaveValue('123456')
  })

  it('keeps existing recovery codes when step-up re-authentication is cancelled', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/step-up/start')) {
          return Promise.resolve(response(200, { methods: ['password'] }))
        }
        if (url.includes('/mfa/recovery-codes/generate')) {
          return Promise.resolve(
            response(403, { message: 'Reauthentication is required', error: 'step_up_required' }),
          )
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(
      <AccountSecurityPage csrfToken="csrf" username="taro" isAdmin={false} security={security} />,
    )
    fireEvent.click(screen.getByRole('button', { name: t.generate }))

    const dialog = await screen.findByRole('dialog')
    fireEvent.click(within(dialog).getByRole('button', { name: commonT.cancel }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.generate })).toBeInTheDocument()
  })

  it('lists and removes a linked external identity', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) =>
        Promise.resolve(
          url.includes('/api/account/v1/linked-identities') ? response(204) : response(200, {}),
        ),
      ),
    )
    await renderWithRouter(
      <AccountSecurityPage
        csrfToken="csrf"
        username="taro"
        isAdmin={false}
        security={security}
        linkedIdentities={[
          {
            tenant_id: 'tenant-1',
            provider_id: 'contoso',
            local_user_id: 'user-taro',
            linked_at: '2026-07-27T10:00:00Z',
          },
        ]}
      />,
    )

    expect(screen.getByText('contoso')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Unlink contoso' }))

    expect(await screen.findByText(t.noLinkedIdentities)).toBeInTheDocument()
    expect(fetch).toHaveBeenCalledWith(
      expect.stringContaining('/api/account/v1/linked-identities/contoso'),
      expect.objectContaining({ method: 'DELETE' }),
    )
  })

  // テナントが信頼済みデバイスを無効にしている間は節ごと出さない。
  it('hides the remembered-devices section when the tenant disables the feature', async () => {
    stubGlobal('fetch', mock().mockResolvedValue(response(200, {})))
    await renderWithRouter(
      <AccountSecurityPage
        csrfToken="csrf"
        username="taro"
        isAdmin={false}
        security={security}
        trustedDevices={{ devices: [], max_age_seconds: 0 }}
      />,
    )

    expect(screen.queryByText(t.trustedDevices)).not.toBeInTheDocument()
  })

  it('lists remembered devices with their masked label and marks the current browser', async () => {
    stubGlobal('fetch', mock().mockResolvedValue(response(200, {})))
    await renderWithRouter(
      <AccountSecurityPage
        csrfToken="csrf"
        username="taro"
        isAdmin={false}
        security={security}
        trustedDevices={{
          devices: [
            {
              id: 'device-1',
              current: true,
              label: 'Chrome / macOS',
              created_at: '2026-08-01T10:00:00Z',
              last_used_at: '2026-08-10T10:00:00Z',
              expires_at: '2026-09-01T10:00:00Z',
            },
          ],
          max_age_seconds: 2592000,
        }}
      />,
    )

    expect(screen.getByText(t.trustedDevices)).toBeInTheDocument()
    expect(screen.getByText('Chrome / macOS')).toBeInTheDocument()
    expect(screen.getByText(t.trustedDeviceCurrent)).toBeInTheDocument()
  })

  // 取り消しは step-up 済みで成立し、一覧から消える。
  it('revokes a remembered device and drops it from the list', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) =>
        Promise.resolve(url.includes('/trusted-devices/') ? response(204) : response(200, {})),
      ),
    )
    await renderWithRouter(
      <AccountSecurityPage
        csrfToken="csrf"
        username="taro"
        isAdmin={false}
        security={security}
        trustedDevices={{
          devices: [
            {
              id: 'device-1',
              current: false,
              label: 'Firefox / Linux',
              created_at: '2026-08-01T10:00:00Z',
              last_used_at: '2026-08-10T10:00:00Z',
              expires_at: '2026-09-01T10:00:00Z',
            },
          ],
          max_age_seconds: 2592000,
        }}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: t.trustedDeviceRevoke }))

    expect(await screen.findByText(t.trustedDeviceEmpty)).toBeInTheDocument()
    expect(fetch).toHaveBeenCalledWith(
      expect.stringContaining('/api/account/v1/trusted-devices/device-1/revoke'),
      expect.objectContaining({ method: 'POST' }),
    )
  })
})

describe('AccountSecurityPage notification preferences', () => {
  const security: AccountSecurityResponse = {
    totp_enrolled: false,
    factors: [],
    webauthn_credentials: [],
    recovery_codes: { total: 0, remaining: 0 },
  }
  const preferences = {
    categories: [
      { category: 'new_device_sign_in' as const, mandatory: false, enabled: true },
      { category: 'credential_change' as const, mandatory: true, enabled: true },
      { category: 'session_revoked' as const, mandatory: false, enabled: false },
    ],
  }

  afterEach(() => restoreGlobals())

  //spec:covers REQ-AUTHENTICATION-033: 必須の種別はトグルを操作できず、常に通知であることを示す。
  it('locks the toggle for categories the user cannot turn off', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, {}))),
    )
    await renderWithRouter(
      <AccountSecurityPage
        csrfToken="csrf"
        username="taro"
        isAdmin={false}
        security={security}
        notificationPreferences={preferences}
      />,
    )

    expect(screen.getByText(t.notifications)).toBeInTheDocument()
    expect(
      screen.getByRole('checkbox', { name: t.notificationCategoryCredentialChange }),
    ).toBeDisabled()
    expect(screen.getByText(t.notificationMandatory)).toBeInTheDocument()
    expect(
      screen.getByRole('checkbox', { name: t.notificationCategoryNewDeviceSignIn }),
    ).not.toBeDisabled()
    expect(
      screen.getByRole('checkbox', { name: t.notificationCategorySessionRevoked }),
    ).not.toBeChecked()
  })

  //spec:covers REQ-AUTHENTICATION-034: 停止は「止める種別」の集合として送り、既存の停止を保つ。
  it('sends the whole disabled set when a category is turned off', async () => {
    stubGlobal(
      'fetch',
      mock(() =>
        Promise.resolve(
          response(200, {
            categories: [
              { category: 'new_device_sign_in', mandatory: false, enabled: false },
              { category: 'credential_change', mandatory: true, enabled: true },
              { category: 'session_revoked', mandatory: false, enabled: false },
            ],
          }),
        ),
      ),
    )
    await renderWithRouter(
      <AccountSecurityPage
        csrfToken="csrf"
        username="taro"
        isAdmin={false}
        security={security}
        notificationPreferences={preferences}
      />,
    )

    fireEvent.click(screen.getByRole('checkbox', { name: t.notificationCategoryNewDeviceSignIn }))

    expect(await screen.findByText(t.notificationUpdated)).toBeInTheDocument()
    expect(fetch).toHaveBeenCalledWith(
      expect.stringContaining('/api/account/v1/notification-preferences'),
      expect.objectContaining({
        method: 'PUT',
        body: JSON.stringify({ disabled_categories: ['new_device_sign_in', 'session_revoked'] }),
      }),
    )
    expect(
      screen.getByRole('checkbox', { name: t.notificationCategoryNewDeviceSignIn }),
    ).not.toBeChecked()
  })
})
