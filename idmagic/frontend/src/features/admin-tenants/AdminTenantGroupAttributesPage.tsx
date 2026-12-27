import type {
  AttributeType,
  GroupAttributeDef,
  TenantGroupAttributeSchemaResponse,
} from '../../types'
import { useMemo, useState } from 'react'
import { updateTenantGroupAttributeSchema } from '../../api'
import { getTenantGroupAttributeSchema } from '../../api/admin'
import { tenantURL } from '../../api/core'
import { FieldError } from '../../components/FieldError'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { formSchema, optionalText, useFormValidation } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import { ATTRIBUTE_TYPES, attributeKey, Toggle } from './AdminTenantAttributesShared'
import { adminTenantGroupAttributesDictionary } from './AdminTenantGroupAttributesPage.i18n'
import {
  AttributeDefinitionsPage,
  AttributeEditorFrame,
  type AttributeEditorProps,
} from './AttributeDefinitions'

function normalizeAttribute(draft: GroupAttributeDef): GroupAttributeDef {
  return {
    ...draft,
    key: draft.key.trim(),
    label: draft.label?.trim() || undefined,
    multi_valued: draft.type === 'string_array',
  }
}

export function AdminTenantGroupAttributesPage({
  csrfToken,
  actorUsername,
  schema,
}: {
  csrfToken: string
  actorUsername?: string
  schema: TenantGroupAttributeSchemaResponse
}) {
  const t = useDictionary(adminTenantGroupAttributesDictionary)
  return (
    <AttributeDefinitionsPage<GroupAttributeDef>
      active="tenant-group-attributes"
      actorUsername={actorUsername}
      initial={schema.attributes}
      newHref={tenantURL('/admin/tenant/group_attributes/new')}
      t={t}
      columns={[
        { header: t.tableHeaderType, cell: (def) => def.type },
        { header: t.tableHeaderRequired, cell: (def) => (def.required ? t.yes : t.no) },
      ]}
      load={getTenantGroupAttributeSchema}
      save={(next, current) => updateTenantGroupAttributeSchema(csrfToken, next, current)}
      renderEditor={(props) => <AttributeEditorDialog {...props} isNew={false} />}
    />
  )
}

/** 追加と編集で共有するフォーム。保存できる形に整えた定義を渡す。 */
export function AttributeEditorDialog({
  initial,
  isNew,
  saving,
  onClose,
  onSubmit,
}: AttributeEditorProps<GroupAttributeDef> & { isNew: boolean }) {
  const [draft, setDraft] = useState<GroupAttributeDef>(initial)
  const t = useDictionary(adminTenantGroupAttributesDictionary)
  // 規則は groupAttributeDefSchema に従う。キーは User と同じ snake_case、ラベルは名前の上限である。
  const schema = useMemo(
    () =>
      formSchema({
        key: attributeKey(t.attributeKeyInvalidError),
        label: optionalText(LENGTH.name),
      }),
    [t],
  )
  const validation = useFormValidation(schema, { key: draft.key, label: draft.label ?? '' })

  function patch(change: Partial<GroupAttributeDef>) {
    setDraft((current) => ({ ...current, ...change }))
  }

  return (
    <AttributeEditorFrame
      title={isNew ? t.addAttributeTitle : t.editAttributeTitle}
      submitLabel={isNew ? t.add : t.save}
      saving={saving}
      validation={validation}
      t={t}
      onClose={onClose}
      onSubmit={() => onSubmit(normalizeAttribute(draft))}
    >
      <div className="grid items-start gap-4 sm:grid-cols-2">
        <div className="grid gap-1.5 sm:col-span-2">
          <Label htmlFor="group-attr-label">{t.displayNameFieldLabel}</Label>
          <Input
            id="group-attr-label"
            value={draft.label ?? ''}
            placeholder={t.displayNamePlaceholder}
            onChange={(event) => patch({ label: event.target.value })}
            {...validation.fieldProps('label')}
          />
          <FieldError form={validation} name="label" />
          <p className="text-xs text-slate-500">{t.displayNameHelp}</p>
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="group-attr-key" required>
            {t.keyFieldLabel}
          </Label>
          <Input
            id="group-attr-key"
            value={draft.key}
            placeholder="cost_center"
            className="font-mono"
            onChange={(event) => patch({ key: event.target.value })}
            {...validation.fieldProps('key')}
          />
          <FieldError form={validation} name="key" />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="group-attr-type">{t.tableHeaderType}</Label>
          <Select
            id="group-attr-type"
            value={draft.type}
            onValueChange={(next) => patch({ type: next as AttributeType })}
            options={ATTRIBUTE_TYPES.map((type) => ({ value: type, label: type }))}
          />
        </div>
      </div>
      <div className="mt-5 flex flex-wrap items-center gap-x-5 gap-y-2 border-t border-slate-100 pt-5">
        <Toggle
          id="group-attr-required"
          label={t.requiredToggle}
          checked={Boolean(draft.required)}
          onChange={(checked) => patch({ required: checked })}
        />
      </div>
    </AttributeEditorFrame>
  )
}
