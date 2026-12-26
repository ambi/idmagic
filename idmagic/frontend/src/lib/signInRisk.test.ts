import { describe, expect, it } from 'bun:test'
import type { SignInRule } from '../types'
import {
  preservedRules,
  type RiskSettings,
  riskRulesFrom,
  riskRulesWeakerThanDefault,
  riskSettingsOf,
  splitSignInRules,
} from './signInRisk'

const base: SignInRule = {
  rule_id: 'base',
  name: 'tenant-default',
  enabled: true,
  required_authn: { strength: 'mfa' },
  condition: {},
}

const off: RiskSettings = {
  signIn: { action: 'off', minimum: 'medium' },
  user: { action: 'off', minimum: 'high' },
}

type Level = 'low' | 'medium' | 'high'

function signInRule(minimum: Level, block: boolean): SignInRule {
  return riskRulesFrom({ ...off, signIn: { action: block ? 'block' : 'mfa', minimum } }, [])[0]
}

function userRule(minimum: Level, block: boolean): SignInRule {
  return riskRulesFrom(
    { ...off, user: { action: block ? 'block' : 'password_change', minimum } },
    [],
  )[0]
}

describe('risk rules', () => {
  it('splits the base rule from the other rules regardless of order', () => {
    const risk = signInRule('medium', false)
    const user = userRule('high', false)
    expect(splitSignInRules([risk, base, user])).toEqual({ base, rest: [risk, user] })
    expect(splitSignInRules(undefined)).toEqual({ base: undefined, rest: [] })
  })

  //spec:covers REQ-APPLICATION-009: block_access はリスクの条件を持つ規則だけに、require_password_change は min_user_risk と MFA を持つ規則だけに指定し、登録の方針を持たない。
  it('builds rules that the server accepts', () => {
    expect(signInRule('high', true)).toEqual({
      rule_id: '',
      name: 'sign-in-risk',
      enabled: true,
      required_authn: { strength: 'password' },
      condition: { min_sign_in_risk: 'high' },
      block_access: true,
    })
    expect(userRule('medium', false)).toEqual({
      rule_id: '',
      name: 'user-risk',
      enabled: true,
      required_authn: { strength: 'mfa' },
      condition: { min_user_risk: 'medium' },
      require_password_change: true,
    })
    expect(riskRulesFrom(off, [])).toEqual([])
  })

  it('round-trips stored rules through the editable settings', () => {
    const stored = [
      { ...signInRule('low', true), rule_id: 's' },
      { ...userRule('medium', false), rule_id: 'u' },
    ]
    expect(riskSettingsOf(stored)).toEqual({
      signIn: { action: 'block', minimum: 'low' },
      user: { action: 'password_change', minimum: 'medium' },
    })
    expect(riskRulesFrom(riskSettingsOf(stored), stored)).toEqual(stored)
    expect(riskSettingsOf([])).toEqual(off)
  })

  //spec:covers REQ-APPLICATION-009: 編集欄で表せない規則は、保存しても条件と処置を失わない。
  it('keeps the rules that the form cannot express', () => {
    const combined = {
      ...signInRule('high', true),
      rule_id: 'combined',
      condition: { min_sign_in_risk: 'high', min_user_risk: 'low' },
    } as SignInRule
    const disabled = { ...userRule('high', false), rule_id: 'disabled', enabled: false }
    const network = {
      ...signInRule('low', true),
      rule_id: 'network',
      condition: { min_sign_in_risk: 'low', network_allow_cidrs: ['10.0.0.0/8'] },
    } as SignInRule
    const rest = [combined, disabled, network, userRule('high', true)]
    expect(preservedRules(rest)).toEqual([combined, disabled, network])
    expect(riskRulesFrom({ ...riskSettingsOf(rest), user: off.user }, rest)).toEqual([
      combined,
      disabled,
      network,
    ])
  })

  //spec:covers REQ-APPLICATION-010: 弱さは二つのリスクの水準の組ごとに、なし < MFA < パスワードの変更 < ブロックで比べる。
  it('compares the action at each pair of risk levels', () => {
    const defaults = [base, signInRule('high', true)]
    expect(riskRulesWeakerThanDefault([signInRule('medium', true)], defaults)).toBe(false)
    expect(riskRulesWeakerThanDefault([signInRule('low', false)], defaults)).toBe(true)
    expect(riskRulesWeakerThanDefault([], defaults)).toBe(true)
    expect(riskRulesWeakerThanDefault([signInRule('high', false)], [base])).toBe(false)

    const userDefaults = [base, userRule('medium', false)]
    expect(riskRulesWeakerThanDefault([userRule('low', true)], userDefaults)).toBe(false)
    expect(riskRulesWeakerThanDefault([userRule('high', false)], userDefaults)).toBe(true)
    expect(riskRulesWeakerThanDefault([signInRule('low', true)], userDefaults)).toBe(true)
    const mfaOnly = { ...userRule('medium', false), require_password_change: undefined }
    expect(riskRulesWeakerThanDefault([mfaOnly], userDefaults)).toBe(true)
  })
})
