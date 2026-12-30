import type { WagAgentLinkTarget } from '../api/wag'
import {
  codePointLength,
  formSchema,
  requiredText,
  rule,
  text,
  useFormValidation,
  when,
} from '../lib/form'
import type { WagClaimMatch } from '../types'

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

export function useWagLinkValidation(form: WagLinkForm, t: { invalidConditions: string }) {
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
