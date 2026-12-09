import { tenantURL } from '../../api'
import { FieldError } from '../../components/FieldError'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import {
  type FormValidation,
  formSchema,
  optionalText,
  optionalUrl,
  positiveInteger,
  requiredList,
  requiredText,
  rule,
  text,
  useFormValidation,
  when,
} from '../../lib/form'
import { LENGTH } from '../../lib/lengthLimits'
import type { WorkloadTrustBundle, WorkloadTrustBundleProfile } from '../../types'
import { type Dictionary, parseAudiences, parseInlineJwks } from './presentation'

export function listURL(): string {
  return tenantURL('/admin/workload-identity')
}

export function newURL(): string {
  return tenantURL('/admin/workload-identity/new')
}

export function detailURL(trustBundleID: string): string {
  return tenantURL(`/admin/workload-identity/${encodeURIComponent(trustBundleID)}`)
}

export function editURL(trustBundleID: string): string {
  return tenantURL(`/admin/workload-identity/${encodeURIComponent(trustBundleID)}/edit`)
}

export type BundleFormState = {
  name: string
  profile: WorkloadTrustBundleProfile
  trustDomain: string
  issuer: string
  jwksUri: string
  jwks: string
  acceptedAudiences: string
  maxTtlSeconds: string
}

export const emptyBundleForm: BundleFormState = {
  name: '',
  profile: 'oidc',
  trustDomain: '',
  issuer: '',
  jwksUri: '',
  jwks: '',
  acceptedAudiences: '',
  maxTtlSeconds: '3600',
}

// toBundleForm は既存の信頼バンドルを編集フォームへ写す。inline JWKS の本体は API が
// 返さないため、jwks は常に空から始まる (空のまま送れば現状維持になる)。
export function toBundleForm(bundle: WorkloadTrustBundle): BundleFormState {
  return {
    name: bundle.name,
    profile: bundle.profile,
    trustDomain: bundle.trust_domain,
    issuer: bundle.issuer ?? '',
    jwksUri: bundle.jwks_uri ?? '',
    jwks: '',
    acceptedAudiences: bundle.accepted_audiences.join(' '),
    maxTtlSeconds: String(bundle.max_subject_token_ttl_seconds),
  }
}

// 規則は workloadidentity/domain の WorkloadTrustBundle.Validate に従う。jwks_uri は登録時には
// 検査されないが、取得の時点で tokens_jose.ValidateJWKSURI に拒まれるので、同じ規則を先に掛ける。
function trustBundleSchema(form: BundleFormState, t: Dictionary, creating: boolean) {
  const spiffe = form.profile === 'spiffe'
  return formSchema({
    name: requiredText(LENGTH.name),
    // trust domain と issuer は更新の要求が受け付けず、編集画面では入力できないので検査しない。
    trustDomain: when(
      creating,
      rule(requiredText(DNS_NAME_LENGTH), (value) =>
        spiffe && !/^[a-z0-9._-]+$/.test(value)
          ? { kind: 'message', text: t.trustDomainInvalidError }
          : undefined,
      ),
    ),
    issuer: when(
      creating,
      rule(optionalText(), (value) => {
        if (value === undefined) return spiffe ? undefined : { kind: 'required' }
        return value.startsWith('https://')
          ? undefined
          : { kind: 'message', text: t.issuerHttpsError }
      }),
    ),
    jwksUri: optionalUrl({ https: true }),
    // 編集では空欄が「差し替えない」なので、取得元の有無は作成のときだけ確かめる。
    jwks: rule(text(), (value) => {
      if (!parseInlineJwks(value).ok) return { kind: 'message', text: t.jwksInvalidError }
      return creating && value === '' && form.jwksUri.trim() === ''
        ? { kind: 'message', text: t.jwksSourceRequiredError }
        : undefined
    }),
    acceptedAudiences: requiredList(parseAudiences),
    maxTtlSeconds: positiveInteger(),
  })
}

// LengthDNSName は DNS 名全体の上限で、trust domain がこれに従う (backend/shared/spec/length.go)。
const DNS_NAME_LENGTH = 255

export type TrustBundleValidation = FormValidation<ReturnType<typeof trustBundleSchema>>

/** 信頼バンドルのフォームを検査する。`creating` は新規作成の画面かどうかである。 */
export function useTrustBundleValidation(
  form: BundleFormState,
  t: Dictionary,
  creating: boolean,
): TrustBundleValidation {
  const schema = trustBundleSchema(form, t, creating)
  return useFormValidation(schema, {
    name: form.name,
    trustDomain: form.trustDomain,
    issuer: form.issuer,
    jwksUri: form.jwksUri,
    jwks: form.jwks,
    acceptedAudiences: form.acceptedAudiences,
    maxTtlSeconds: form.maxTtlSeconds,
  })
}

// EnabledStatusBadge は enabled/disabled の二状態を出す。信頼バンドルとバインディングは
// 同じライフサイクルの形をしているので、片方に名前を寄せず状態そのものを名前にする。
export function EnabledStatusBadge({
  status,
  t,
}: {
  status: 'enabled' | 'disabled'
  t: Dictionary
}) {
  return (
    <span
      className={
        status === 'enabled'
          ? 'rounded-full bg-emerald-50 px-2 py-0.5 text-[0.68rem] font-bold text-emerald-700'
          : 'rounded-full bg-slate-100 px-2 py-0.5 text-[0.68rem] font-bold text-slate-500'
      }
    >
      {status === 'enabled' ? t.statusEnabled : t.statusDisabled}
    </span>
  )
}

// TrustBundleFormFields は登録/編集で共有するフォーム本体。profile、issuer、trust_domain は
// 更新リクエストが受け付けないため、編集時は locked にして入力できないことを示す。
// spiffe では、Okta の SPIFFE の信頼ドメインと同じく、トラストドメインとバンドルの URL を主な入力にし、
// 省ける発行者、貼り付けるバンドル、最大有効期間を詳細設定へ寄せる。
export function TrustBundleFormFields({
  form,
  validation,
  onChange,
  locked,
  t,
}: {
  form: BundleFormState
  validation: TrustBundleValidation
  onChange: (next: BundleFormState) => void
  locked: boolean
  t: Dictionary
}) {
  const spiffe = form.profile === 'spiffe'
  const help = (text: string) => <p className="text-xs leading-5 text-slate-500">{text}</p>
  const issuer = (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor="issuer" required={!spiffe} optional={spiffe}>
        {t.issuerLabel}
      </Label>
      <Input
        id="issuer"
        type="url"
        value={form.issuer}
        disabled={locked}
        placeholder={t.issuerPlaceholder}
        onChange={(event) => onChange({ ...form, issuer: event.target.value })}
        required={!spiffe}
        {...validation.fieldProps('issuer')}
      />
      <FieldError form={validation} name="issuer" />
      {help(spiffe ? t.issuerSpiffeHelp : t.issuerHelp)}
    </div>
  )
  const jwks = (
    <div className="flex flex-col gap-1.5 md:col-span-2">
      <Label htmlFor="jwks">{spiffe ? t.spiffeBundleJsonLabel : t.jwksLabel}</Label>
      <textarea
        id="jwks"
        value={form.jwks}
        rows={4}
        placeholder={t.jwksPlaceholder}
        onChange={(event) => onChange({ ...form, jwks: event.target.value })}
        className="rounded-md border border-slate-300 bg-white p-2 font-mono text-xs text-slate-900 focus:border-blue-500 focus:outline-none"
        {...validation.fieldProps('jwks')}
      />
      <FieldError form={validation} name="jwks" />
      {help(spiffe ? t.spiffeBundleJsonHelp : t.jwksHelp)}
    </div>
  )
  const maxTtl = (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor="max_ttl" required>
        {t.maxTtlLabel}
      </Label>
      <Input
        id="max_ttl"
        type="number"
        min={1}
        value={form.maxTtlSeconds}
        onChange={(event) => onChange({ ...form, maxTtlSeconds: event.target.value })}
        required
        {...validation.fieldProps('maxTtlSeconds')}
      />
      <FieldError form={validation} name="maxTtlSeconds" />
      {help(t.maxTtlHelp)}
    </div>
  )
  return (
    <>
      <div className="flex flex-col gap-1.5 md:col-span-2">
        <Label htmlFor="profile" required>
          {t.profileLabel}
        </Label>
        <Select
          id="profile"
          value={form.profile}
          disabled={locked}
          aria-label={t.profileLabel}
          options={[
            { value: 'oidc', label: t.profileOidc },
            { value: 'spiffe', label: t.profileSpiffe },
          ]}
          onValueChange={(value) =>
            onChange({ ...form, profile: value as WorkloadTrustBundleProfile })
          }
        />
        {help(spiffe ? t.profileSpiffeHelp : t.profileOidcHelp)}
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="name" required>
          {t.nameLabel}
        </Label>
        <Input
          id="name"
          value={form.name}
          onChange={(event) => onChange({ ...form, name: event.target.value })}
          required
          {...validation.fieldProps('name')}
        />
        <FieldError form={validation} name="name" />
        {help(t.nameHelp)}
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="trust_domain" required>
          {t.trustDomainLabel}
        </Label>
        <Input
          id="trust_domain"
          value={form.trustDomain}
          disabled={locked}
          placeholder={t.trustDomainPlaceholder}
          onChange={(event) => onChange({ ...form, trustDomain: event.target.value })}
          required
          {...validation.fieldProps('trustDomain')}
        />
        <FieldError form={validation} name="trustDomain" />
        {help(spiffe ? t.trustDomainSpiffeHelp : t.trustDomainHelp)}
      </div>
      {spiffe ? null : issuer}
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="jwks_uri">{spiffe ? t.spiffeBundleUrlLabel : t.jwksUriLabel}</Label>
        <Input
          id="jwks_uri"
          type="url"
          value={form.jwksUri}
          placeholder={spiffe ? t.spiffeBundleUrlPlaceholder : t.jwksUriPlaceholder}
          onChange={(event) => onChange({ ...form, jwksUri: event.target.value })}
          {...validation.fieldProps('jwksUri')}
        />
        <FieldError form={validation} name="jwksUri" />
        {help(spiffe ? t.spiffeBundleUrlHelp : t.jwksUriHelp)}
      </div>
      {spiffe ? null : jwks}
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="accepted_audiences" required>
          {t.acceptedAudiencesLabel}
        </Label>
        <Input
          id="accepted_audiences"
          value={form.acceptedAudiences}
          placeholder={t.acceptedAudiencesPlaceholder}
          onChange={(event) => onChange({ ...form, acceptedAudiences: event.target.value })}
          required
          {...validation.fieldProps('acceptedAudiences')}
        />
        <FieldError form={validation} name="acceptedAudiences" />
        {help(spiffe ? t.acceptedAudiencesSpiffeHelp : t.acceptedAudiencesHelp)}
      </div>
      {spiffe ? (
        // 入力の誤りは詳細設定の中にもあり得るので、閉じたままでも欄のエラーで送信を止める。
        <details className="md:col-span-2" open={Boolean(form.issuer || form.jwks)}>
          <summary className="cursor-pointer text-sm font-medium">{t.advancedSettings}</summary>
          <div className="mt-3 grid gap-4 md:grid-cols-2">
            {issuer}
            {maxTtl}
            {jwks}
          </div>
        </details>
      ) : (
        maxTtl
      )}
    </>
  )
}

// ConfirmDialog は破壊的操作の前に影響範囲を読ませる。信頼バンドルの削除はバインディングを
// カスケードで消すため、message には件数を埋めた文を渡すこと (presentation.bundleConfirmation)。
export function ConfirmDialog({
  title,
  message,
  confirmLabel,
  cancelLabel,
  onCancel,
  onConfirm,
  busy,
}: {
  title: string
  message: string
  confirmLabel: string
  cancelLabel: string
  onCancel: () => void
  onConfirm: () => void
  busy: boolean
}) {
  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={title}
      className="fixed inset-0 z-40 flex items-center justify-center bg-slate-900/40 px-4"
    >
      <Card className="w-full max-w-md p-6">
        <h2 className="text-base font-semibold text-slate-900">{title}</h2>
        <p className="mt-3 text-sm leading-6 text-slate-600">{message}</p>
        <div className="mt-5 flex justify-end gap-2">
          <Button variant="outline" onClick={onCancel} disabled={busy}>
            {cancelLabel}
          </Button>
          <Button onClick={onConfirm} disabled={busy} className="bg-rose-600 hover:bg-rose-700">
            {confirmLabel}
          </Button>
        </div>
      </Card>
    </div>
  )
}
