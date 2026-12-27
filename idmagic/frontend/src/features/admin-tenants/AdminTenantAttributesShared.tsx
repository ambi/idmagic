import type { AttrVisibility, AttributeType, UserAttributeDef } from '../../types'
import { Select } from '@/components/ui/select'
import { useMemo } from 'react'
import { tenantURL } from '../../api'
import { FieldError } from '../../components/FieldError'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import {
  type FormValidation,
  formSchema,
  optionalText,
  requiredText,
  rule,
  useFormValidation,
} from '../../lib/form'
import { LENGTH } from '../../lib/lengthLimits'
import type { AdminTenantAttributesDictionary } from './AdminTenantAttributesPage.i18n'

export const ATTRIBUTE_TYPES: AttributeType[] = [
  'string',
  'number',
  'boolean',
  'date',
  'string_array',
]
export const VISIBILITIES: AttrVisibility[] = [
  'private',
  'self_readable',
  'admin_readable',
  'claim_exposed',
]

export function attributeTypeLabel(type: AttributeType, t: AdminTenantAttributesDictionary) {
  return {
    string: t.attributeTypeString,
    number: t.attributeTypeNumber,
    boolean: t.attributeTypeBoolean,
    date: t.attributeTypeDate,
    string_array: t.attributeTypeStringArray,
  }[type]
}

export function visibilityLabel(
  visibility: AttrVisibility,
  t: AdminTenantAttributesDictionary,
): string {
  return {
    private: t.visibilityPrivate,
    self_readable: t.visibilitySelfReadable,
    admin_readable: t.visibilityAdminReadable,
    claim_exposed: t.visibilityClaimExposed,
  }[visibility]
}

export function newAttribute(): UserAttributeDef {
  return {
    key: '',
    label: '',
    type: 'string',
    multi_valued: false,
    required: false,
    editable_by_user: false,
    unique: false,
    visibility: 'admin_readable',
    pii: true,
  }
}

export function normalizeAttribute(draft: UserAttributeDef): UserAttributeDef {
  return {
    ...draft,
    key: draft.key.trim(),
    label: draft.label?.trim() || undefined,
    multi_valued: draft.type === 'string_array',
    // 一意にできるのは単一の値の文字列だけなので、ほかの型へ変えたら外す。
    unique: draft.type === 'string' && Boolean(draft.unique),
    case_insensitive:
      draft.type === 'string' && draft.unique && draft.case_insensitive ? true : undefined,
    claim_name: draft.claim_name?.trim() || undefined,
    oidc_scope: draft.oidc_scope?.trim() || undefined,
  }
}

// User と Group のカスタム属性のキーは、サーバーの attrKeyPattern と groupAttrKeyPattern と同じく、
// 英小文字で始まる 63 文字以内の snake_case である。
const ATTRIBUTE_KEY = /^[a-z][a-z0-9_]{0,62}$/

export function attributeKey(message: string) {
  return rule(requiredText(), (value) =>
    ATTRIBUTE_KEY.test(value) ? undefined : { kind: 'message', text: message },
  )
}

// 上限は userAttributeDefSchema に従う。ラベルと claim 名は名前、scope は語彙的な識別子の区分である。
function attributeSchema(t: AdminTenantAttributesDictionary) {
  return formSchema({
    key: attributeKey(t.attributeKeyInvalidError),
    label: optionalText(LENGTH.name),
    claim_name: optionalText(LENGTH.name),
    oidc_scope: optionalText(LENGTH.handle),
  })
}

export type AttributeValidation = FormValidation<ReturnType<typeof attributeSchema>>

export function useAttributeValidation(
  draft: UserAttributeDef,
  t: AdminTenantAttributesDictionary,
): AttributeValidation {
  const schema = useMemo(() => attributeSchema(t), [t])
  return useFormValidation(schema, {
    key: draft.key,
    label: draft.label ?? '',
    claim_name: draft.claim_name ?? '',
    oidc_scope: draft.oidc_scope ?? '',
  })
}

export function listURL(): string {
  return tenantURL('/admin/tenant/attributes')
}

export function newURL(): string {
  return tenantURL('/admin/tenant/attributes/new')
}

export function Toggle({
  id,
  label,
  checked,
  onChange,
}: {
  id: string
  label: string
  checked: boolean
  onChange: (next: boolean) => void
}) {
  return (
    <label htmlFor={id} className="inline-flex items-center gap-2 text-sm text-slate-700">
      <input
        id={id}
        type="checkbox"
        checked={checked}
        onChange={(event) => onChange(event.target.checked)}
        className="h-4 w-4 rounded border-slate-300"
      />
      {label}
    </label>
  )
}

// AttributeFormFields は作成/編集で共有するフォーム本体。
export function AttributeFormFields({
  draft,
  validation,
  onChange,
  t,
}: {
  draft: UserAttributeDef
  validation: AttributeValidation
  onChange: (change: Partial<UserAttributeDef>) => void
  t: AdminTenantAttributesDictionary
}) {
  return (
    <>
      <div className="grid items-start gap-4 sm:grid-cols-2">
        <div className="grid gap-1.5 sm:col-span-2">
          <Label htmlFor="attr-label">{t.displayNameFieldLabel}</Label>
          <Input
            id="attr-label"
            value={draft.label ?? ''}
            placeholder={t.displayNamePlaceholder}
            onChange={(event) => onChange({ label: event.target.value })}
            {...validation.fieldProps('label')}
          />
          <FieldError form={validation} name="label" />
          <p className="text-xs text-slate-500">{t.displayNameHelp}</p>
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="attr-key" required>
            {t.keyFieldLabel}
          </Label>
          <Input
            id="attr-key"
            value={draft.key}
            placeholder="region"
            className="font-mono"
            onChange={(event) => onChange({ key: event.target.value })}
            {...validation.fieldProps('key')}
          />
          <FieldError form={validation} name="key" />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="attr-type">{t.tableHeaderType}</Label>
          <Select
            id="attr-type"
            value={draft.type}
            onValueChange={(next) => onChange({ type: next as AttributeType })}
            options={ATTRIBUTE_TYPES.map((type) => ({
              value: type,
              label: attributeTypeLabel(type, t),
            }))}
          />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="attr-visibility">{t.tableHeaderVisibility}</Label>
          <Select
            id="attr-visibility"
            value={draft.visibility}
            onValueChange={(next) => onChange({ visibility: next as AttrVisibility })}
            options={VISIBILITIES.map((v) => ({ value: v, label: visibilityLabel(v, t) }))}
          />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="attr-claim">{t.claimNameFieldLabel}</Label>
          <Input
            id="attr-claim"
            value={draft.claim_name ?? ''}
            placeholder={t.claimNamePlaceholder}
            className="font-mono"
            onChange={(event) => onChange({ claim_name: event.target.value })}
            {...validation.fieldProps('claim_name')}
          />
          <FieldError form={validation} name="claim_name" />
        </div>
        <div className="grid gap-1.5 sm:col-span-2">
          <Label htmlFor="attr-scope">{t.oidcScopeFieldLabel}</Label>
          <Input
            id="attr-scope"
            value={draft.oidc_scope ?? ''}
            placeholder={t.oidcScopePlaceholder}
            className="font-mono"
            onChange={(event) => onChange({ oidc_scope: event.target.value })}
            {...validation.fieldProps('oidc_scope')}
          />
          <FieldError form={validation} name="oidc_scope" />
        </div>
      </div>
      <div className="mt-5 flex flex-wrap items-center gap-x-5 gap-y-2 border-t border-slate-100 pt-5">
        <Toggle
          id="attr-required"
          label={t.requiredToggle}
          checked={Boolean(draft.required)}
          onChange={(checked) => onChange({ required: checked })}
        />
        <Toggle
          id="attr-editable"
          label={t.editableByUserToggle}
          checked={Boolean(draft.editable_by_user)}
          onChange={(checked) => onChange({ editable_by_user: checked })}
        />
        {draft.type === 'string' ? (
          <Toggle
            id="attr-unique"
            label={t.uniqueToggle}
            checked={Boolean(draft.unique)}
            onChange={(checked) => onChange({ unique: checked })}
          />
        ) : null}
        {draft.type === 'string' && draft.unique ? (
          <Toggle
            id="attr-case-insensitive"
            label={t.caseInsensitiveToggle}
            checked={Boolean(draft.case_insensitive)}
            onChange={(checked) => onChange({ case_insensitive: checked })}
          />
        ) : null}
        <Toggle
          id="attr-pii"
          label={t.piiToggle}
          checked={Boolean(draft.pii)}
          onChange={(checked) => onChange({ pii: checked })}
        />
      </div>
    </>
  )
}
