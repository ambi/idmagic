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
import {
  type AgentOwner,
  agentOwner,
  ApprovalField,
  OwnerFields,
  ownerInput,
} from './AdminAgentsShared'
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
  const [owner, setOwner] = useState<AgentOwner>(agentOwner(agent))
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
  const savedOwner = agentOwner(savedProfile)
  const ownerChanged = owner.type !== savedOwner.type || owner.id !== savedOwner.id
  // 種類だけを変えて対象を選んでいない間は、所有者のいない更新を送らない。
  const ownerMissing = ownerChanged && !owner.id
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
    if (disabled || ownerMissing || (!profileChanged && !guardrails.changed)) return
    setSaving(true)
    setError('')
    try {
      if (profileChanged) {
        const updated = await updateAdminAgent(csrfToken, agent.id, {
          name: nameChanged ? data.name : undefined,
          description: descriptionChanged ? data.description : undefined,
          kind: kindChanged ? kind : undefined,
          ...(ownerChanged ? ownerInput(owner) : {}),
        })
        setSavedProfile(updated)
        setName(updated.name)
        setDescription(updated.description ?? '')
        setKind(updated.kind)
        setOwner(agentOwner(updated))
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
              <ApprovalField
                id="agent-editor-approval"
                value={kind}
                onChange={setKind}
                disabled={disabled}
              />
              <OwnerFields
                id="agent-editor-owner"
                value={owner}
                onChange={setOwner}
                ownerName={ownerName}
                help={t.ownerEditHelp}
                disabled={disabled}
              />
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
                disabled ||
                ownerMissing ||
                !data ||
                !guardrails.valid ||
                (!profileChanged && !guardrails.changed)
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
