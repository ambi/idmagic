import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import { AuthenticationAPIError, createAuthorizationDetailType } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { useDictionary } from '../../lib/i18n'
import { adminAuthorizationDetailTypesDictionary } from './AdminAuthorizationDetailTypesPage.i18n'
import {
  AuthorizationDetailTypeFormFields,
  emptyForm,
  listURL,
  parseSchemaObject,
  useDetailTypeValidation,
} from './AdminAuthorizationDetailTypesShared'

// AdminAuthorizationDetailTypeCreatePage は認可詳細タイプ登録の専用画面 (wi-314 T014)。
// 従来一覧画面にインライン表示していたフォームを専用ルートへ移す。
export function AdminAuthorizationDetailTypeCreatePage({
  csrfToken,
  actorUsername,
}: {
  csrfToken: string
  actorUsername?: string
}) {
  const [form, setForm] = useState(emptyForm)
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const t = useDictionary(adminAuthorizationDetailTypesDictionary)
  const validation = useDetailTypeValidation(form, t)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError('')
    const data = validation.data
    if (!data) {
      validation.revealAll()
      return
    }
    setSaving(true)
    try {
      await createAuthorizationDetailType(csrfToken, {
        type: data.type,
        description: form.description,
        display_template: data.displayTemplate,
        impact: form.impact,
        state: form.state,
        schema: parseSchemaObject(data.schemaJSON)!,
      })
      window.location.assign(listURL())
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailedError)
      setSaving(false)
    }
  }

  return (
    <AdminShell
      active="authz-detail-types"
      actorUsername={actorUsername}
      title={t.registerTypeTitle}
      description={t.pageDescription}
      actions={
        <Button variant="outline" nativeButton={false} render={<a href={listURL()} />}>
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.backToList}
        </Button>
      }
    >
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Card className="w-full admin-form p-4">
        <form className="grid gap-4 md:grid-cols-2" onSubmit={handleSubmit}>
          <AuthorizationDetailTypeFormFields
            form={form}
            validation={validation}
            onChange={setForm}
            locked={false}
            t={t}
          />
          <div className="flex gap-2.5 md:col-span-2">
            <Button type="submit" disabled={saving || !validation.data}>
              {t.register}
            </Button>
            <Button variant="outline" nativeButton={false} render={<a href={listURL()} />}>
              {t.cancel}
            </Button>
          </div>
        </form>
      </Card>
    </AdminShell>
  )
}
