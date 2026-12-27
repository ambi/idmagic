import type { TenantUserAttributeSchemaResponse, UserAttributeDef } from '../../types'
import { useState } from 'react'
import { updateTenantUserAttributeSchema } from '../../api'
import { getTenantUserAttributeSchema } from '../../api/admin'
import { Card } from '../../components/ui/card'
import { useDictionary, useLocale } from '../../lib/i18n'
import { attributeDisplayName } from '../../lib/utils'
import { adminTenantAttributesDictionary } from './AdminTenantAttributesPage.i18n'
import {
  AttributeFormFields,
  attributeTypeLabel,
  newURL,
  normalizeAttribute,
  useAttributeValidation,
  visibilityLabel,
} from './AdminTenantAttributesShared'
import {
  AttributeDefinitionsPage,
  AttributeEditorFrame,
  type AttributeEditorProps,
} from './AttributeDefinitions'

export function AdminTenantAttributesPage({
  csrfToken,
  actorUsername,
  schema,
}: {
  csrfToken: string
  actorUsername?: string
  schema: TenantUserAttributeSchemaResponse
}) {
  const t = useDictionary(adminTenantAttributesDictionary)
  return (
    <AttributeDefinitionsPage<UserAttributeDef>
      active="tenant-attributes"
      actorUsername={actorUsername}
      initial={schema.attributes}
      newHref={newURL()}
      t={t}
      columns={[
        { header: t.tableHeaderType, cell: (def) => attributeTypeLabel(def.type, t) },
        { header: t.tableHeaderVisibility, cell: (def) => visibilityLabel(def.visibility, t) },
        {
          header: t.tableHeaderSelfEditable,
          cell: (def) => (def.editable_by_user ? t.yes : t.no),
        },
      ]}
      load={getTenantUserAttributeSchema}
      save={(next, current) => updateTenantUserAttributeSchema(csrfToken, next, current)}
      errorMessage={(cause) =>
        cause.code === 'attribute_values_not_unique' ? t.valuesNotUniqueError : undefined
      }
      renderEditor={(props) => <AttributeEditorDialog {...props} />}
    >
      <BuiltinReference builtin={schema.builtin} />
    </AttributeDefinitionsPage>
  )
}

function AttributeEditorDialog({
  initial,
  saving,
  onClose,
  onSubmit,
}: AttributeEditorProps<UserAttributeDef>) {
  const [draft, setDraft] = useState<UserAttributeDef>(initial)
  const t = useDictionary(adminTenantAttributesDictionary)
  const validation = useAttributeValidation(draft, t)
  return (
    <AttributeEditorFrame
      title={t.editAttributeTitle}
      submitLabel={t.save}
      saving={saving}
      validation={validation}
      t={t}
      onClose={onClose}
      onSubmit={() => onSubmit(normalizeAttribute(draft))}
    >
      <AttributeFormFields
        draft={draft}
        validation={validation}
        onChange={(change) => setDraft((current) => ({ ...current, ...change }))}
        t={t}
      />
    </AttributeEditorFrame>
  )
}

function BuiltinReference({ builtin }: { builtin: UserAttributeDef[] }) {
  const t = useDictionary(adminTenantAttributesDictionary)
  const { locale } = useLocale()
  return (
    <Card className="p-6">
      <h2 className="text-base font-semibold text-slate-900">{t.builtinAttributesHeading}</h2>
      <p className="mt-1 text-sm text-slate-600">{t.builtinAttributesDescription}</p>
      <div className="mt-4 overflow-x-auto">
        <table className="w-full border-collapse text-sm">
          <thead>
            <tr className="border-b border-slate-200 text-left text-xs uppercase tracking-wide text-slate-500">
              <th className="py-2 pr-4 font-medium">{t.displayNameFieldLabel}</th>
              <th className="py-2 pr-4 font-medium">{t.keyFieldLabel}</th>
              <th className="py-2 pr-4 font-medium">{t.tableHeaderType}</th>
              <th className="py-2 pr-4 font-medium">{t.tableHeaderVisibility}</th>
              <th className="py-2 pr-4 font-medium">{t.tableHeaderScope}</th>
            </tr>
          </thead>
          <tbody>
            {builtin.map((def) => (
              <tr key={def.key} className="border-b border-slate-100">
                <td className="py-2 pr-4 text-slate-800">{attributeDisplayName(def, locale)}</td>
                <td className="py-2 pr-4 font-mono text-slate-600">{def.key}</td>
                <td className="py-2 pr-4 text-slate-600">{attributeTypeLabel(def.type, t)}</td>
                <td className="py-2 pr-4 text-slate-600">{visibilityLabel(def.visibility, t)}</td>
                <td className="py-2 pr-4 font-mono text-slate-500">{def.oidc_scope ?? '—'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Card>
  )
}
