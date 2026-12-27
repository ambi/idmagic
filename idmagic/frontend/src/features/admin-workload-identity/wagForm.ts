import type { JWKS, WagClaimMatch, WagProviderResponse } from '../../types'
import type { WagAgentLinkTarget } from '../../api/wag'
import {
  codePointLength,
  formSchema,
  optionalText,
  requiredJson,
  requiredText,
  requiredUrl,
  rule,
  text,
  useFormValidation,
  when,
} from '../../lib/form'
import type { wagDictionary } from './Wag.i18n'

type Dictionary = typeof wagDictionary.en
export type WagForm = {
  name: string
  issuer: string
  partitionName: string
  partitionValue: string
  audienceTenant: string
  identityClaim: string
  source: 'keep' | 'uri' | 'inline' | 'discover'
  jwksUri: string
  jwks: string
}
export function initialWagForm(provider?: WagProviderResponse): WagForm {
  return {
    name: provider?.name ?? '',
    issuer: provider?.issuer ?? '',
    partitionName: provider?.issuer_partition?.name ?? '',
    partitionValue: provider?.issuer_partition?.value ?? '',
    audienceTenant: provider?.audience_tenant ?? '',
    identityClaim: provider?.identity_claim ?? '',
    source: provider ? 'keep' : 'uri',
    jwksUri: provider?.jwks_uri ?? '',
    jwks: '',
  }
}
function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}
function validIssuer(value: string): boolean {
  return new TextEncoder().encode(value).length <= 2048 && !value.includes('?')
}

// 個体を識別しないか、別の用途が決まっているクレームは、識別クレームにできない (REQ-WORKLOADIDENTITY-020)。
const NOT_IDENTITY_CLAIMS = ['iss', 'aud', 'jti', 'scope', 'aud_tenant', 'nickname']

// useWagValidation は発行元の入力を検査する。creating は登録の画面、generic は汎用の WAG かどうかである。
export function useWagValidation(form: WagForm, creating: boolean, generic: boolean) {
  return useFormValidation(
    formSchema({
      name: requiredText(100),
      issuer: when(
        creating,
        rule(requiredUrl({ https: true, noFragment: true }), (value) =>
          validIssuer(value) ? undefined : { kind: 'invalidUrl' },
        ),
      ),
      partitionName: when(
        creating && generic,
        rule(optionalText(100), (value) =>
          value === 'aud_tenant' || value === 'nickname' ? { kind: 'invalid' } : undefined,
        ),
      ),
      partitionValue: when(
        creating && generic,
        form.partitionName.trim() ? requiredText(2048) : optionalText(2048),
      ),
      audienceTenant: when(creating, optionalText(2048)),
      identityClaim: when(
        creating && generic,
        rule(optionalText(100), (value) =>
          value !== undefined &&
          (NOT_IDENTITY_CLAIMS.includes(value) || value === form.partitionName.trim())
            ? { kind: 'invalid' }
            : undefined,
        ),
      ),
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
        ).transform((value) => value as JWKS),
      ),
    }),
    form,
  )
}

export type WagLinkForm = {
  counterpart: string
  kind: 'subject' | 'claims'
  subject: string
  claims: string
}
export const emptyWagLinkForm: WagLinkForm = {
  counterpart: '',
  kind: 'subject',
  subject: '',
  claims: '',
}

const NOT_CONDITION_CLAIMS = ['nickname', 'iss', 'aud', 'jti', 'scope']

// parseWagClaims は、一行に一つの「クレーム名=値」を条件に変える。値は空白も含めて完全一致で比べるので、
// 値の前後を削らない。空の入力は、発行元のすべての個体を指す空の条件になる。
export function parseWagClaims(input: string): WagClaimMatch[] | undefined {
  const claims: WagClaimMatch[] = []
  for (const line of input.split(/\r?\n/)) {
    if (line.trim() === '') continue
    const at = line.indexOf('=')
    const name = line.slice(0, at).trim()
    const value = line.slice(at + 1)
    if (
      at < 0 ||
      name === '' ||
      codePointLength(name) > 100 ||
      value.trim() === '' ||
      codePointLength(value) > 2048 ||
      NOT_CONDITION_CLAIMS.includes(name) ||
      claims.some((claim) => claim.name === name)
    )
      return undefined
    claims.push({ name, value })
  }
  return claims.length <= 8 ? claims : undefined
}

export const isEveryIndividual = (form: WagLinkForm) =>
  form.kind === 'claims' && parseWagClaims(form.claims)?.length === 0

export function useWagLinkValidation(form: WagLinkForm, t: Dictionary) {
  return useFormValidation(
    formSchema({
      counterpart: requiredText(),
      subject: when(form.kind === 'subject', requiredText(1024)),
      claims: when(
        form.kind === 'claims',
        rule(text(), (value) =>
          parseWagClaims(value) ? undefined : { kind: 'message', text: t.invalidConditions },
        ),
      ),
    }),
    { counterpart: form.counterpart, subject: form.subject, claims: form.claims },
  )
}

export function wagLinkTarget(form: WagLinkForm): WagAgentLinkTarget {
  return form.kind === 'subject'
    ? { subject: form.subject.trim() }
    : { claims: parseWagClaims(form.claims) ?? [] }
}
