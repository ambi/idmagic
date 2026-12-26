import { IconPencil, IconPlus, IconTrash, IconX } from '@tabler/icons-react'
import { type ReactNode, useState } from 'react'
import { AuthenticationAPIError } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import type { AdminNavKey } from '../../lib/adminNav'
import { useDictionary } from '../../lib/i18n'
import { commonDictionary } from '../../lib/i18n/common.i18n'

type AttributeDefinition = { key: string; label?: string }

type AttributeDefinitionsText = {
  addAttribute: string
  customAttributesDescription: string
  customAttributesHeading: string
  delete: string
  deleteAttributeAria: string
  deletedNotice: string
  edit: string
  editAttributeAria: string
  noCustomAttributesNotice: string
  pageDescription: string
  pageTitle: string
  saveFailedError: string
  tableHeaderAttribute: string
  updatedNotice: string
}

export type AttributeEditorProps<D> = {
  initial: D
  saving: boolean
  onClose: () => void
  onSubmit: (draft: D) => void
}

/** User と Group のカスタム属性の定義を一覧にし、編集と削除をする画面。 */
export function AttributeDefinitionsPage<D extends AttributeDefinition>({
  active,
  actorUsername,
  initial,
  newHref,
  t,
  columns,
  load,
  save,
  errorMessage,
  renderEditor,
  children,
}: {
  active: AdminNavKey
  actorUsername?: string
  initial: D[]
  newHref: string
  t: AttributeDefinitionsText
  columns: { header: string; cell: (definition: D) => ReactNode }[]
  load: () => Promise<{ attributes: D[] }>
  /** 定義の一覧を全置換で保存し、サーバーが正規化した一覧を返す。 */
  save: (next: D[], current: D[]) => Promise<{ attributes: D[] }>
  /** 保存の失敗のうち、画面が独自の文言を持つものを訳す。 */
  errorMessage?: (cause: AuthenticationAPIError) => string | undefined
  renderEditor: (props: AttributeEditorProps<D>) => ReactNode
  children?: ReactNode
}) {
  const [attributes, setAttributes] = useState<D[]>(initial)
  const [editingIndex, setEditingIndex] = useState<number | null>(null)
  const [deleteKey, setDeleteKey] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const common = useDictionary(commonDictionary)

  async function persist(next: D[], success: string) {
    setSaving(true)
    setError('')
    setNotice('')
    try {
      const result = await save(next, attributes)
      setAttributes(result.attributes)
      setNotice(success)
      return true
    } catch (cause) {
      setError(
        cause instanceof AuthenticationAPIError
          ? (errorMessage?.(cause) ?? cause.message)
          : t.saveFailedError,
      )
      return false
    } finally {
      setSaving(false)
    }
  }

  async function handleSubmit(draft: D, index: number) {
    const next = attributes.map((definition, i) => (i === index ? draft : definition))
    if (await persist(next, t.updatedNotice)) setEditingIndex(null)
  }

  async function handleDelete(key: string) {
    const next = attributes.filter((definition) => definition.key !== key)
    if (await persist(next, t.deletedNotice)) setDeleteKey(null)
  }

  return (
    <AdminShell
      active={active}
      actorUsername={actorUsername}
      title={t.pageTitle}
      description={t.pageDescription}
      list={{
        total: attributes.length,
        displayed: attributes.length,
        busy: saving || editingIndex !== null,
        onRefresh: async () => setAttributes((await load()).attributes),
      }}
      actions={
        <Button nativeButton={false} render={<a href={newHref} />}>
          <IconPlus size={16} stroke={1.8} aria-hidden="true" />
          <span className="ml-1">{t.addAttribute}</span>
        </Button>
      }
    >
      <div className="grid gap-6">
        {error ? <Alert variant="destructive">{error}</Alert> : null}
        <Toast message={notice} onDismiss={() => setNotice('')} />

        <Card className="overflow-hidden">
          <div className="border-b border-slate-200 p-5">
            <h2 className="text-base font-semibold text-slate-900">{t.customAttributesHeading}</h2>
            <p className="mt-1 text-sm text-slate-600">{t.customAttributesDescription}</p>
          </div>
          {attributes.length === 0 ? (
            <p className="px-5 py-10 text-center text-sm text-slate-500">
              {t.noCustomAttributesNotice}
            </p>
          ) : (
            <table className="w-full text-sm">
              <thead className="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
                <tr>
                  <th className="px-5 py-3">{t.tableHeaderAttribute}</th>
                  {columns.map((column) => (
                    <th key={column.header} className="px-5 py-3">
                      {column.header}
                    </th>
                  ))}
                  <th className="px-5 py-3" />
                </tr>
              </thead>
              <tbody>
                {attributes.map((definition, index) => (
                  <tr key={definition.key} className="border-t border-slate-100">
                    <td className="px-5 py-3">
                      <div className="text-slate-800">{definition.label || definition.key}</div>
                      {definition.label ? (
                        <div className="font-mono text-xs text-slate-500">{definition.key}</div>
                      ) : null}
                    </td>
                    {columns.map((column) => (
                      <td key={column.header} className="px-5 py-3 text-slate-600">
                        {column.cell(definition)}
                      </td>
                    ))}
                    <td className="px-5 py-3">
                      <div className="flex justify-end gap-2">
                        <Button
                          variant="outline"
                          aria-label={t.editAttributeAria.replace('{key}', definition.key)}
                          disabled={saving}
                          onClick={() => setEditingIndex(index)}
                        >
                          <IconPencil size={15} aria-hidden="true" />
                          {t.edit}
                        </Button>
                        <Button
                          variant="destructive"
                          aria-label={t.deleteAttributeAria.replace('{key}', definition.key)}
                          disabled={saving}
                          onClick={() => setDeleteKey(definition.key)}
                        >
                          <IconTrash size={15} aria-hidden="true" />
                          {t.delete}
                        </Button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Card>

        {children}
      </div>

      {editingIndex !== null
        ? renderEditor({
            initial: attributes[editingIndex]!,
            saving,
            onClose: () => setEditingIndex(null),
            onSubmit: (draft) => void handleSubmit(draft, editingIndex),
          })
        : null}
      {deleteKey ? (
        <ConfirmActionDialog
          title={t.deleteAttributeAria.replace('{key}', deleteKey)}
          target={deleteKey}
          description={common.deleteResourceDescription}
          confirmLabel={t.deleteAttributeAria.replace('{key}', deleteKey)}
          busy={saving}
          error={error}
          onClose={() => setDeleteKey(null)}
          onConfirm={() => void handleDelete(deleteKey)}
        />
      ) : null}
    </AdminShell>
  )
}

/** 属性の編集フォームの枠。検証を通った入力だけを送信する。 */
export function AttributeEditorFrame({
  title,
  submitLabel,
  saving,
  validation,
  t,
  onClose,
  onSubmit,
  children,
}: {
  title: string
  submitLabel: string
  saving: boolean
  validation: { data: unknown; revealAll: () => void }
  t: { cancel: string; close: string; saving: string }
  onClose: () => void
  onSubmit: () => void
  children: ReactNode
}) {
  return (
    <section className="admin-form" aria-labelledby="attribute-editor-title">
      <Card className="flex w-full flex-col overflow-hidden">
        <div className="flex items-start justify-between border-b border-slate-200 px-6 py-5">
          <h2 id="attribute-editor-title" className="text-xl font-semibold">
            {title}
          </h2>
          <Button variant="ghost" className="px-2.5" onClick={onClose} aria-label={t.close}>
            <IconX size={18} aria-hidden="true" />
          </Button>
        </div>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            if (validation.data) onSubmit()
            else validation.revealAll()
          }}
          className="flex min-h-0 flex-1 flex-col"
        >
          <div className="min-h-0 flex-1 overflow-y-auto p-6">{children}</div>
          <div className="flex justify-end gap-2 border-t border-slate-200 bg-slate-50 px-6 py-4">
            <Button type="button" variant="outline" onClick={onClose}>
              {t.cancel}
            </Button>
            <Button type="submit" disabled={saving || !validation.data}>
              {saving ? t.saving : submitLabel}
            </Button>
          </div>
        </form>
      </Card>
    </section>
  )
}
