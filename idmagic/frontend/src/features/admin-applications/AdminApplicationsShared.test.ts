import type { AdminApplicationResponse, SignInRule } from '../../types'
import { describe, expect, it } from 'bun:test'
import { AuthenticationAPIError } from '../../api'
import { signInRiskRuleDictionary } from '../../components/SignInRiskRuleFields.i18n'
import { adminApplicationsDictionary } from './AdminApplicationsPage.i18n'
import {
  appRuleFromInputs,
  initials,
  kindLabel,
  messageOf,
  parseList,
  signInRuleWeakerThanDefault,
  summarizeSignInRule,
} from './AdminApplicationsShared'

const t = adminApplicationsDictionary.en
const riskText = signInRiskRuleDictionary.en

function rule(overrides: Partial<SignInRule> = {}): SignInRule {
  return {
    rule_id: 'r1',
    name: 'r1',
    enabled: true,
    required_authn: { strength: 'password' },
    condition: {},
    ...overrides,
  }
}

describe('kindLabel', () => {
  //spec:covers REQ-FRONTEND-006: Entra の realm を持つ WS-Federation のアプリを Microsoft Entra ID と示し、ほかの WS-Federation のアプリは WS-Federation のまま示すこと。
  it('names the Entra domain federation application Microsoft Entra ID', () => {
    const app = (wtrealm: string) =>
      ({
        id: 'a',
        name: 'a',
        kind: 'federated',
        status: 'active',
        protocol: { type: 'wsfed', wtrealm },
      }) as AdminApplicationResponse
    expect(kindLabel(app('urn:federation:MicrosoftOnline'), t)).toBe(t.entraIdKindLabel)
    expect(kindLabel(app('urn:example:rp'), t)).toBe(t.wsfedTypeLabel)
  })
})

describe('messageOf', () => {
  it('uses the API error message when the cause is an AuthenticationAPIError', () => {
    expect(messageOf(new AuthenticationAPIError('nope'), 'fallback')).toBe('nope')
  })

  it('falls back for any other cause', () => {
    expect(messageOf(new Error('boom'), 'fallback')).toBe('fallback')
    expect(messageOf('boom', 'fallback')).toBe('fallback')
  })
})

describe('parseList', () => {
  it('splits on whitespace and commas and de-duplicates', () => {
    expect(parseList('a, b\nb   c,a')).toEqual(['a', 'b', 'c'])
  })

  it('returns an empty array for blank input', () => {
    expect(parseList('   ')).toEqual([])
  })
})

describe('initials', () => {
  it('takes the first two characters uppercased', () => {
    expect(initials('acme corp')).toBe('AC')
  })

  it('falls back to ?? for blank input', () => {
    expect(initials('   ')).toBe('??')
  })
})

describe('summarizeSignInRule', () => {
  it('summarizes strength only when no condition is set', () => {
    expect(summarizeSignInRule(rule(), t, riskText)).toBe(t.strengthPasswordLabel)
  })

  //spec:covers REQ-APPLICATION-009: リスクの規則は認証強度ではなく、対象の水準と処置で要約する。
  it('summarizes a sign-in risk rule by its level and action', () => {
    const summary = summarizeSignInRule(
      rule({ condition: { min_sign_in_risk: 'high' }, block_access: true }),
      t,
      riskText,
    )
    expect(summary).toBe('Sign-in risk High only: Block')
    expect(
      summarizeSignInRule(
        rule({
          required_authn: { strength: 'mfa' },
          condition: { min_sign_in_risk: 'low', min_user_risk: 'medium' },
          require_password_change: true,
        }),
        t,
        riskText,
      ),
    ).toBe(
      'Sign-in risk Low and above and User risk Medium and above: Require a password change after a second factor',
    )
  })

  it('appends reauth and network conditions when present', () => {
    const summary = summarizeSignInRule(
      rule({
        required_authn: { strength: 'mfa' },
        condition: { reauth_max_age_seconds: 300, network_allow_cidrs: ['10.0.0.0/8'] },
      }),
      t,
      riskText,
    )
    expect(summary).toBe(
      [
        t.strengthMfaLabel,
        t.reauthSuffix.replace('{seconds}', '300'),
        t.allowedNetworkPrefix.replace('{cidrs}', '10.0.0.0/8'),
      ].join(' / '),
    )
  })
})

describe('appRuleFromInputs', () => {
  it('parses reauth seconds and CIDR lines into a SignInRule', () => {
    const result = appRuleFromInputs('mfa', '600', '10.0.0.0/8\n192.168.1.0/24')
    expect(result.required_authn.strength).toBe('mfa')
    expect(result.condition.reauth_max_age_seconds).toBe(600)
    expect(result.condition.network_allow_cidrs).toEqual(['10.0.0.0/8', '192.168.1.0/24'])
  })

  it('omits reauth and CIDRs when inputs are blank or non-positive', () => {
    const result = appRuleFromInputs('password', '  ', '')
    expect(result.condition.reauth_max_age_seconds).toBeUndefined()
    expect(result.condition.network_allow_cidrs).toBeUndefined()
  })

  it('treats a non-positive reauth value as unset', () => {
    const result = appRuleFromInputs('password', '0', '')
    expect(result.condition.reauth_max_age_seconds).toBeUndefined()
  })
})

describe('signInRuleWeakerThanDefault', () => {
  it('is false when there is no enabled default rule', () => {
    expect(signInRuleWeakerThanDefault(rule(), [])).toBe(false)
    expect(signInRuleWeakerThanDefault(rule(), [rule({ enabled: false })])).toBe(false)
  })

  it('is true when default requires MFA but the app rule does not', () => {
    const defaults = [rule({ required_authn: { strength: 'mfa' } })]
    expect(
      signInRuleWeakerThanDefault(rule({ required_authn: { strength: 'password' } }), defaults),
    ).toBe(true)
  })

  it('is true when the app allows a longer reauth window than the default', () => {
    const defaults = [rule({ condition: { reauth_max_age_seconds: 300 } })]
    const appRule = rule({ condition: { reauth_max_age_seconds: 3600 } })
    expect(signInRuleWeakerThanDefault(appRule, defaults)).toBe(true)
  })

  it('is true when the app allows a network the default does not', () => {
    const defaults = [rule({ condition: { network_allow_cidrs: ['10.0.0.0/8'] } })]
    const appRule = rule({ condition: { network_allow_cidrs: ['0.0.0.0/0'] } })
    expect(signInRuleWeakerThanDefault(appRule, defaults)).toBe(true)
  })

  it('is false when the app rule matches or is stricter than the default', () => {
    const defaults = [
      rule({
        required_authn: { strength: 'mfa' },
        condition: { reauth_max_age_seconds: 3600, network_allow_cidrs: ['10.0.0.0/8'] },
      }),
    ]
    const appRule = rule({
      required_authn: { strength: 'mfa' },
      condition: { reauth_max_age_seconds: 300, network_allow_cidrs: ['10.0.0.0/8'] },
    })
    expect(signInRuleWeakerThanDefault(appRule, defaults)).toBe(false)
  })
})
