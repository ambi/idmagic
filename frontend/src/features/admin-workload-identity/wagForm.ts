import type { WagPolicy, WagProvider } from '../../api/wag'
import {
  codePointLength,
  formSchema,
  optionalText,
  requiredJson,
  requiredText,
  requiredUrl,
  rule,
  useFormValidation,
  when,
} from '../../lib/form'
import type { wagDictionary } from './Wag.i18n'

type Dictionary = typeof wagDictionary.en
export type WagForm = {
  name: string
  issuer: string
  profile: WagProvider['profile']
  partitionName: string
  partitionValue: string
  audienceTenant: string
  source: 'keep' | 'uri' | 'inline' | 'discover'
  jwksUri: string
  jwks: string
  policies: string
}
export function initialWagForm(provider?: WagProvider): WagForm {
  return {
    name: provider?.name ?? '',
    issuer: provider?.issuer ?? '',
    profile: provider?.profile ?? 'wag',
    partitionName: provider?.issuer_partition?.name ?? '',
    partitionValue: provider?.issuer_partition?.value ?? '',
    audienceTenant: provider?.audience_tenant ?? '',
    source: provider ? 'keep' : 'uri',
    jwksUri: provider?.jwks_uri ?? '',
    jwks: '',
    policies: provider ? JSON.stringify(provider.policies, null, 2) : '',
  }
}
function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}
function validResource(value: unknown): boolean {
  return (
    typeof value === 'string' &&
    new TextEncoder().encode(value).length <= 2048 &&
    requiredUrl({ https: true, noFragment: true }).safeParse(value).success &&
    !value.includes('?')
  )
}
function validClaim(value: unknown): boolean {
  return (
    isRecord(value) &&
    typeof value.name === 'string' &&
    value.name.trim() === value.name &&
    value.name !== 'nickname' &&
    value.name.length > 0 &&
    codePointLength(value.name) <= 100 &&
    typeof value.value === 'string' &&
    value.value.trim().length > 0 &&
    codePointLength(value.value) <= 2048
  )
}
function validScope(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    value.length > 0 &&
    value.length <= 255 &&
    /^[\x21\x23-\x5B\x5D-\x7E]+$/.test(value)
  )
}
// 既存のポリシーの id は保存した値を送り返して保つ。登録では id を指定させない (REQ-WORKLOADIDENTITY-020)。
function validPolicyID(value: unknown, creating: boolean): boolean {
  if (value === undefined) return true
  return !creating && typeof value === 'string' && value.length > 0 && value.length <= 64
}
function validPolicies(value: unknown, creating: boolean): boolean {
  return (
    Array.isArray(value) &&
    value.length > 0 &&
    value.length <= 32 &&
    value.every((policy: unknown) => {
      if (
        !isRecord(policy) ||
        !validPolicyID(policy.id, creating) ||
        !validResource(policy.resource) ||
        !Array.isArray(policy.scopes) ||
        policy.scopes.length < 1 ||
        policy.scopes.length > 32 ||
        !policy.scopes.every(validScope)
      )
        return false
      if (
        policy.default_scopes !== undefined &&
        (!Array.isArray(policy.default_scopes) ||
          policy.default_scopes.length > 32 ||
          !policy.default_scopes.every(
            (scope: unknown) => validScope(scope) && (policy.scopes as string[]).includes(scope),
          ))
      )
        return false
      return (
        policy.claims === undefined ||
        (Array.isArray(policy.claims) &&
          policy.claims.length <= 8 &&
          policy.claims.every(validClaim) &&
          new Set(policy.claims.map((claim) => claim.name)).size === policy.claims.length)
      )
    })
  )
}
export function useWagValidation(form: WagForm, creating: boolean, t: Dictionary) {
  return useFormValidation(
    formSchema({
      name: requiredText(100),
      issuer: when(
        creating,
        rule(requiredUrl({ https: true, noFragment: true }), (value) =>
          validResource(value) ? undefined : { kind: 'invalidUrl' },
        ),
      ),
      partitionName: when(
        creating,
        rule(optionalText(100), (value) =>
          value === 'aud_tenant' || value === 'nickname' ? { kind: 'invalid' } : undefined,
        ),
      ),
      partitionValue: when(
        creating,
        form.partitionName.trim() ? requiredText(2048) : optionalText(2048),
      ),
      audienceTenant: when(creating, optionalText(2048)),
      jwksUri: when(form.source === 'uri', requiredUrl({ https: true })),
      jwks: when(
        form.source === 'inline',
        rule(requiredJson(), (value) =>
          isRecord(value) &&
          Array.isArray(value.keys) &&
          value.keys.length > 0 &&
          value.keys.every(
            (key: unknown) =>
              isRecord(key) &&
              !['d', 'p', 'q', 'dp', 'dq', 'qi', 'oth', 'k'].some((name) => name in key),
          )
            ? undefined
            : { kind: 'invalid' },
        ).transform((value) => value as Record<string, unknown>),
      ),
      policies: rule(requiredJson(), (value) =>
        validPolicies(value, creating) ? undefined : { kind: 'message', text: t.invalidPolicies },
      ).transform((value) => value as WagPolicy[]),
    }),
    form,
  )
}
