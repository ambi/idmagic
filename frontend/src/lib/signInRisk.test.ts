import { describe, expect, it } from 'bun:test'
import type { SignInRule } from '../types'
import {
  riskRuleFrom,
  riskRulesWeakerThanDefault,
  riskSettingOf,
  splitSignInRules,
} from './signInRisk'

const base: SignInRule = {
  rule_id: 'base',
  name: 'tenant-default',
  enabled: true,
  required_authn: { strength: 'mfa' },
  condition: {},
}

function rule(minimum: 'low' | 'medium' | 'high', block: boolean): SignInRule {
  return riskRuleFrom({ action: block ? 'block' : 'mfa', minimum }, 'r') as SignInRule
}

describe('sign-in risk rules', () => {
  it('splits the base rule from the risk rule regardless of order', () => {
    const risk = rule('medium', false)
    expect(splitSignInRules([risk, base])).toEqual({ base, risk })
    expect(splitSignInRules(undefined)).toEqual({ base: undefined, risk: undefined })
  })

  //spec:covers REQ-APPLICATION-009: block_access は min_sign_in_risk を持つ規則だけに指定でき、登録の方針を持たない。
  it('builds a blocking rule without an enrollment policy', () => {
    expect(riskRuleFrom({ action: 'block', minimum: 'high' }, undefined)).toEqual({
      rule_id: '',
      name: 'sign-in-risk',
      enabled: true,
      required_authn: { strength: 'password' },
      condition: { min_sign_in_risk: 'high' },
      block_access: true,
    })
    expect(riskRuleFrom({ action: 'off', minimum: 'high' }, 'r')).toBeUndefined()
  })

  it('round-trips a stored rule through the editable setting', () => {
    expect(riskSettingOf(rule('low', true))).toEqual({ action: 'block', minimum: 'low' })
    expect(riskSettingOf(undefined)).toEqual({ action: 'off', minimum: 'medium' })
    expect(riskSettingOf({ ...rule('high', false), enabled: false }).action).toBe('off')
  })

  //spec:covers REQ-APPLICATION-010: 弱さはリスクの水準ごとに、なし < MFA < ブロックで比べる。
  it('compares the action at each risk level', () => {
    const defaults = [base, rule('high', true)]
    expect(riskRulesWeakerThanDefault([rule('medium', true)], defaults)).toBe(false)
    expect(riskRulesWeakerThanDefault([rule('low', false)], defaults)).toBe(true)
    expect(riskRulesWeakerThanDefault([], defaults)).toBe(true)
    expect(riskRulesWeakerThanDefault([rule('high', false)], [base])).toBe(false)
  })
})
