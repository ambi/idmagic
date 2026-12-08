import { Select } from '@/components/ui/select'
import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import { AuthenticationAPIError, tenantURL, updateAdminAgent } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { CharacterCount } from '../../components/CharacterCount'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { formSchema, requiredText, text, useFormValidation } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'

const editAgentSchema = formSchema({
  name: requiredText(LENGTH.name),
  description: text(LENGTH.description),
})
import type { AdminAgent } from '../../types'
import { AgentGuardrailFields, useAgentGuardrailDraft } from './AgentGuardrailPanel'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { OwnerSelect } from './AdminAgentsShared'
import { returnToAgent } from './agentNavigation'

export function AdminAgentEditPage({
  csrfToken,
  actorUsername,
  agent,
  ownerName,
}: {
  csrfToken: string
  actorUsername?: string
  agent: AdminAgent
  // 現在の所有者の名前。所有者を引けなければ省き、ID のまま表示する。
  ownerName?: string
}) {
  const detailPath = tenantURL(`/admin/agents/${encodeURIComponent(agent.id)}`)
  const [name, setName] = useState(agent.name)
  const [description, setDescription] = useState(agent.description ?? '')
  const [kind, setKind] = useState<AdminAgent['kind']>(agent.kind)
  const [ownerSub, setOwnerSub] = useState(agent.owner_user_id)
  const [savedProfile, setSavedProfile] = useState(agent)
  const [partialSave, setPartialSave] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const t = useDictionary(adminAgentsDictionary)
  const guardrails = useAgentGuardrailDraft(agent.id, csrfToken)

  const form = useFormValidation(editAgentSchema, { name, description })
  const data = form.data
  const nameChanged = data !== undefined && data.name !== savedProfile.name
  const descriptionChanged =
    data !== undefined && data.description !== (savedProfile.description ?? '')
  const kindChanged = kind !== savedProfile.kind
  const ownerChanged = ownerSub.trim() !== savedProfile.owner_user_id
  const profileChanged = nameChanged || descriptionChanged || kindChanged || ownerChanged
  const killed = agent.status === 'killed'
  const disabled = killed || saving

  async function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!data || !guardrails.valid) {
      form.revealAll()
      guardrails.checks.revealAll()
      return
    }
    if (disabled || (!profileChanged && !guardrails.changed)) return
    setSaving(true)
    setError('')
    try {
      if (profileChanged) {
        const updated = await updateAdminAgent(csrfToken, agent.id, {
          name: nameChanged ? data.name : undefined,
          description: descriptionChanged ? data.description : undefined,
          kind: kindChanged ? kind : undefined,
          owner_user_id: ownerChanged ? ownerSub.trim() : undefined,
        })
        setSavedProfile(updated)
        setName(updated.name)
        setDescription(updated.description ?? '')
        setKind(updated.kind)
        setOwnerSub(updated.owner_user_id)
      }
      if (await guardrails.save()) returnToAgent(agent.id, t.agentUpdatedNotice)
      else if (profileChanged) setPartialSave(true)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.agentUpdateFailedError)
    } finally {
      setSaving(false)
    }
  }

  return (
    <AdminShell
      active="agents"
      actorUsername={actorUsername}
      title={t.editAgentHeading}
      description={agent.name}
      actions={
        <Button variant="outline" nativeButton={false} render={<a href={detailPath} />}>
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.agentDetail}
        </Button>
      }
    >
      <Card className="w-full admin-form overflow-hidden">
        <form onSubmit={handleSubmit} className="flex flex-col">
          <div className="grid gap-6 p-6">
            <section className="grid gap-4">
              <h3 className="text-xs font-bold uppercase tracking-normal text-slate-400">
                {t.basicInfoHeading}
              </h3>
              {error ? <Alert variant="destructive">{error}</Alert> : null}
              {partialSave ? (
                <Alert variant="destructive">{t.profileSavedGuardrailFailed}</Alert>
              ) : null}
              <div className="grid gap-1.5">
                <Label htmlFor="agent-editor-name" required>
                  {t.agentNameLabel}
                </Label>
                <Input
                  id="agent-editor-name"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  required
                  disabled={disabled}
                  {...form.fieldProps('name')}
                />
                <FieldError form={form} name="name" />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="agent-editor-description">{t.descriptionLabel}</Label>
                <Input
                  id="agent-editor-description"
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  disabled={disabled}
                  {...form.fieldProps('description')}
                />
                <CharacterCount value={description} max={LENGTH.description} />
                <FieldError form={form} name="description" />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="agent-editor-kind">{t.kindLabel}</Label>
                <Select
                  id="agent-editor-kind"
                  value={kind}
                  onValueChange={(next) => setKind(next as AdminAgent['kind'])}
                  disabled={disabled}
                  options={[
                    { value: 'autonomous', label: t.kindAutonomousOption },
                    { value: 'supervised', label: t.kindSupervisedOption },
                  ]}
                />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="agent-editor-owner">{t.ownerSubLabel}</Label>
                <OwnerSelect
                  id="agent-editor-owner"
                  value={ownerSub}
                  onChange={setOwnerSub}
                  ownerName={ownerName}
                  disabled={disabled}
                />
                <p className="text-xs text-slate-500">{t.ownerEditHelp}</p>
              </div>
            </section>
            <AgentGuardrailFields
              draft={guardrails}
              agentName={savedProfile.name}
              disabled={disabled}
            />
          </div>
          <div className="flex justify-end gap-2 border-t border-slate-200 bg-slate-50 px-6 py-4">
            <Button variant="outline" nativeButton={false} render={<a href={detailPath} />}>
              {t.cancel}
            </Button>
            <Button
              type="submit"
              disabled={
                disabled || !data || !guardrails.valid || (!profileChanged && !guardrails.changed)
              }
            >
              {saving ? t.saving : t.save}
            </Button>
          </div>
        </form>
      </Card>
    </AdminShell>
  )
}
