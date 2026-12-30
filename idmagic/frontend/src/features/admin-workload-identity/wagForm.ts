import type { JWKS, WagProviderResponse } from '../../types'
import {
  formSchema,
  optionalText,
  requiredJson,
  requiredText,
  requiredUrl,
  rule,
  useFormValidation,
  when,
} from '../../lib/form'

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
