import { describe, expect, it, mock } from 'bun:test'
import { fireEvent, render, screen } from '@testing-library/react'
import { signInRiskRuleDictionary } from '../../components/SignInRiskRuleFields.i18n'
import { LocaleProvider } from '../../lib/i18n'
import type { SignInRule } from '../../types'
import { DefaultPolicyFormPresentation } from './AdminSignInPolicyPage'
import { adminSignInPolicyDictionary } from './AdminSignInPolicyPage.i18n'

const t = adminSignInPolicyDictionary.en
const risk = signInRiskRuleDictionary.en

const baseRule: SignInRule = {
  rule_id: 'base',
  name: 'tenant-default',
  enabled: true,
  required_authn: { strength: 'password' },
  condition: {},
}

const riskRule: SignInRule = {
  rule_id: 'risk',
  name: 'sign-in-risk',
  enabled: true,
  required_authn: { strength: 'mfa' },
  condition: { min_sign_in_risk: 'high' },
}

describe('DefaultPolicyFormPresentation with a sign-in risk rule', () => {
  //spec:covers REQ-APPLICATION-009: リスクの規則は基本の規則の編集で失われない。
  it('keeps the risk rule when the base rule is saved', () => {
    const onSubmit = mock().mockResolvedValue(undefined)
    render(
      <LocaleProvider initialLocale="en">
        <DefaultPolicyFormPresentation
          rule={baseRule}
          riskRule={riskRule}
          onCancel={mock()}
          onSubmit={onSubmit}
          saving={false}
        />
      </LocaleProvider>,
    )

    expect(screen.getByLabelText(risk.actionLabel)).toHaveTextContent(risk.actionMfa)
    expect(screen.getByLabelText(risk.minimumLabel)).toHaveTextContent(risk.levelHigh)
    const form = screen.getByRole('button', { name: t.save }).closest('form')
    if (!form) throw new Error('form not found')
    fireEvent.submit(form)

    expect(onSubmit).toHaveBeenCalledTimes(1)
    const [rules] = onSubmit.mock.calls[0] as [SignInRule[]]
    expect(rules).toHaveLength(2)
    expect(rules[0].condition.min_sign_in_risk).toBeUndefined()
    expect(rules[1]).toEqual({
      rule_id: 'risk',
      name: 'sign-in-risk',
      enabled: true,
      required_authn: { strength: 'mfa' },
      condition: { min_sign_in_risk: 'high' },
    })
  })

  it('saves only the base rule when no risk rule is configured', () => {
    const onSubmit = mock().mockResolvedValue(undefined)
    render(
      <LocaleProvider initialLocale="en">
        <DefaultPolicyFormPresentation
          rule={baseRule}
          onCancel={mock()}
          onSubmit={onSubmit}
          saving={false}
        />
      </LocaleProvider>,
    )

    expect(screen.getByLabelText(risk.actionLabel)).toHaveTextContent(risk.actionOff)
    const form = screen.getByRole('button', { name: t.save }).closest('form')
    if (!form) throw new Error('form not found')
    fireEvent.submit(form)

    const [rules] = onSubmit.mock.calls[0] as [SignInRule[]]
    expect(rules).toHaveLength(1)
  })
})
