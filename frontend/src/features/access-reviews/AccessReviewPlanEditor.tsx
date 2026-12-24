import { useState, type ReactNode } from 'react'
import { searchAdminGroupOptions, searchAdminUserOptions } from '../../api/admin'
import {
  createAccessReviewPlan,
  updateAccessReviewPlan,
  type AccessReviewPlan,
  type AccessReviewPlanInput,
  type ReviewDecision,
  type ReviewTargetKind,
} from '../../api/accessReviews'
import { AuthenticationAPIError, tenantURL } from '../../api/core'
import { AdminShell } from '../../components/AdminShell'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { RemoteSearchSelect, type SearchSelectOption } from '../../components/ui/combobox'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import {
  formSchema,
  integerInRange,
  requiredList,
  requiredText,
  rule,
  useFormValidation,
} from '../../lib/form'
import { useDictionary, useFormatters } from '../../lib/i18n'
import type { AdminAgent, AdminApplication } from '../../types'
import { accessReviewsDictionary } from './accessReviews.i18n'
import { planURL, type AccessReviewNames, type IdentityProps } from './accessReviewShared'

const MAX_RESOURCES = 50

function localDateTime(value: string) {
  const date = new Date(value)
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16)
}

// 候補はテナント全体から検索し、見直せない動的と上流管理のグループを除く (REQ-FRONTEND-007)。
function searchReviewableGroups(query: string, limit: number) {
  return searchAdminGroupOptions(query, limit, { manualOnly: true, localOnly: true })
}

function searchActiveUsers(query: string, limit: number) {
  return searchAdminUserOptions(query, limit, { activeOnly: true })
}

function Section({
  title,
  help,
  helpID,
  children,
}: {
  title: string
  help: string
  helpID: string
  children: ReactNode
}) {
  return (
    <fieldset
      className="grid items-start gap-4 rounded-lg border border-slate-200 p-5 sm:grid-cols-2"
      aria-describedby={helpID}
    >
      <legend className="px-1 text-base font-semibold">{title}</legend>
      <p id={helpID} className="text-sm text-slate-600 sm:col-span-2">
        {help}
      </p>
      {children}
    </fieldset>
  )
}

export function AccessReviewPlanEditor({
  csrfToken,
  actorUsername,
  initial,
  agents,
  applications,
  names = {},
}: IdentityProps & {
  initial?: AccessReviewPlan
  agents: AdminAgent[]
  applications: AdminApplication[]
  names?: AccessReviewNames
}) {
  const t = useDictionary(accessReviewsDictionary)
  const { formatDateTime } = useFormatters()
  const [name, setName] = useState(initial?.name ?? '')
  const [kind, setKind] = useState<ReviewTargetKind>(initial?.target_kind ?? 'group_membership')
  const [resources, setResources] = useState(initial?.resource_ids ?? [])
  const [reviewer, setReviewer] = useState(initial?.reviewer_id ?? '')
  const [fallback, setFallback] = useState(initial?.fallback_reviewer_id ?? '')
  // 選んだ対象と担当者の表示名。読み込み時に引いた名前に、この画面で選んだ名前を足す。
  const [labels, setLabels] = useState<AccessReviewNames>(names)
  const [decision, setDecision] = useState<ReviewDecision>(initial?.default_decision ?? 'retain')
  const [starts, setStarts] = useState(
    localDateTime(initial?.starts_at ?? new Date().toISOString()),
  )
  const [duration, setDuration] = useState(String(initial?.duration_days ?? 14))
  const [recurrence, setRecurrence] = useState(String(initial?.recurrence_days ?? 0))
  const [enabled, setEnabled] = useState(initial?.enabled ?? true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [confirming, setConfirming] = useState(false)
  const schema = formSchema({
    name: requiredText(200),
    reviewer: requiredText(),
    fallback: requiredText(),
    resources: rule(
      requiredList((value) => value.split('\n').filter(Boolean)),
      (ids) => (ids.length > MAX_RESOURCES ? { kind: 'tooMany', max: MAX_RESOURCES } : undefined),
    ),
    starts: rule(requiredText(), (value) =>
      Number.isNaN(Date.parse(value)) ? { kind: 'dateTime' } : undefined,
    ),
    duration: integerInRange(1, 90, { required: true }),
    recurrence: rule(integerInRange(0, 365, { required: true }), (value) =>
      value !== undefined && value > 0 && value < Number(duration)
        ? { kind: 'message', text: t.repeatError }
        : undefined,
    ),
  })
  const validation = useFormValidation(schema, {
    name,
    reviewer: kind === 'agent' ? fallback : reviewer,
    fallback,
    resources: resources.join('\n'),
    starts,
    duration,
    recurrence,
  })
  const catalog = kind === 'agent' ? agents : kind === 'application_assignment' ? applications : []
  const labelOf = (id: string) =>
    labels[id] ?? catalog.find((resource) => resource.id === id)?.name ?? id
  const choose =
    (setter: (id: string) => void) => (id: string, option: SearchSelectOption | null) => {
      setter(id)
      if (option) setLabels((current) => ({ ...current, [option.value]: option.label }))
    }
  const optionOf = (id: string) => (id ? { value: id, label: labelOf(id) } : undefined)
  const searchUnselectedGroups = async (query: string, limit: number) =>
    (await searchReviewableGroups(query, limit)).filter(
      (option) => !resources.includes(option.value),
    )

  async function persist() {
    const data = validation.data
    if (!data) {
      validation.revealAll()
      return
    }
    setBusy(true)
    setError('')
    const input: AccessReviewPlanInput = {
      name: data.name,
      target_kind: kind,
      resource_ids: data.resources,
      reviewer_id: kind === 'agent' ? undefined : reviewer,
      fallback_reviewer_id: fallback,
      default_decision: decision,
      starts_at:
        initial && starts === localDateTime(initial.starts_at)
          ? initial.starts_at
          : new Date(starts).toISOString(),
      duration_days: data.duration ?? 14,
      recurrence_days: data.recurrence ?? 0,
      enabled,
    }
    try {
      const plan = initial
        ? await updateAccessReviewPlan(csrfToken, initial, input)
        : await createAccessReviewPlan(csrfToken, input)
      window.location.assign(`${planURL(plan.id)}?saved=1`)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.failed)
      setConfirming(false)
      setBusy(false)
    }
  }

  const summary: [string, string][] = [
    [t.name, name.trim()],
    [t.kind, t[kind]],
    [t.resources, resources.map(labelOf).join(', ')],
    [t.reviewer, kind === 'agent' ? t.ownerHelp : labelOf(reviewer)],
    [t.fallback, labelOf(fallback)],
    [t.starts, Number.isNaN(Date.parse(starts)) ? starts : formatDateTime(starts)],
    [t.duration, duration],
    [t.recurrence, recurrence],
    [t.defaultDecision, t[decision]],
    [t.enabled, enabled ? t.enabledYes : t.enabledNo],
  ]

  return (
    <AdminShell
      active="access-reviews"
      actorUsername={actorUsername}
      title={initial ? t.editTitle : t.createTitle}
      description={t.listIntro}
    >
      <form
        className="grid max-w-4xl gap-6"
        onSubmit={(event) => {
          event.preventDefault()
          if (!validation.data) {
            validation.revealAll()
            return
          }
          setError('')
          setConfirming(true)
        }}
      >
        {error && <Alert variant="destructive">{error}</Alert>}
        <Section title={t.sectionTarget} help={t.sectionTargetHelp} helpID="review-section-target">
          <div>
            <Label htmlFor="review-name" required>
              {t.name}
            </Label>
            <Input
              id="review-name"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              {...validation.fieldProps('name')}
            />
            <FieldError form={validation} name="name" />
          </div>
          <div>
            <Label htmlFor="review-kind" required>
              {t.kind}
            </Label>
            <Select
              id="review-kind"
              value={kind}
              onValueChange={(next) => {
                setKind(next as ReviewTargetKind)
                setResources([])
              }}
              options={(['group_membership', 'application_assignment', 'agent'] as const).map(
                (value) => ({ value, label: t[value] }),
              )}
            />
          </div>
          <div className="grid gap-2 sm:col-span-2" {...validation.fieldProps('resources')}>
            <Label htmlFor="review-resources" required>
              {t.resources}
            </Label>
            <p id="review-target-help" className="text-sm text-slate-600">
              {kind === 'agent'
                ? t.ownerHelp
                : kind === 'group_membership'
                  ? t.groupHelp
                  : t.appHelp}
            </p>
            {kind === 'group_membership' ? (
              <>
                <RemoteSearchSelect
                  id="review-resources"
                  value=""
                  onValueChange={choose((id) => {
                    if (id && !resources.includes(id)) setResources([...resources, id])
                  })}
                  search={searchUnselectedGroups}
                  placeholder={t.searchGroups}
                  emptyMessage={t.noSearchResults}
                  aria-label={t.resources}
                  disabled={resources.length >= MAX_RESOURCES}
                />
                {resources.length === 0 ? (
                  <p className="text-sm">{t.noSelectedResources}</p>
                ) : (
                  <ul className="grid gap-2">
                    {resources.map((id) => (
                      <li
                        key={id}
                        className="flex items-center justify-between rounded-md border border-slate-200 bg-slate-50 px-3 py-2 text-sm"
                      >
                        <span>{labelOf(id)}</span>
                        <Button
                          type="button"
                          variant="outline"
                          className="h-8 px-2 text-xs"
                          onClick={() => setResources(resources.filter((item) => item !== id))}
                        >
                          {t.removeResource.replace('{name}', labelOf(id))}
                        </Button>
                      </li>
                    ))}
                  </ul>
                )}
              </>
            ) : catalog.length === 0 ? (
              <p>{t.noResources}</p>
            ) : (
              <div
                id="review-resources"
                className="grid max-h-64 gap-2 overflow-auto sm:grid-cols-2"
              >
                {catalog.map((choice) => (
                  <label className="flex items-center gap-2" key={choice.id}>
                    <input
                      type="checkbox"
                      value={choice.id}
                      checked={resources.includes(choice.id)}
                      onChange={(e) =>
                        setResources((current) =>
                          e.target.checked
                            ? [...current, choice.id]
                            : current.filter((id) => id !== choice.id),
                        )
                      }
                    />
                    {choice.name}
                  </label>
                ))}
              </div>
            )}
            <FieldError form={validation} name="resources" />
          </div>
        </Section>
        <Section
          title={t.sectionReviewers}
          help={t.sectionReviewersHelp}
          helpID="review-section-reviewers"
        >
          {kind !== 'agent' && (
            <div>
              <Label htmlFor="review-reviewer" required>
                {t.reviewer}
              </Label>
              <RemoteSearchSelect
                id="review-reviewer"
                value={reviewer}
                selectedOption={optionOf(reviewer)}
                onValueChange={choose(setReviewer)}
                search={searchActiveUsers}
                placeholder={t.searchUsers}
                emptyMessage={t.noSearchResults}
                aria-label={t.reviewer}
              />
              <FieldError form={validation} name="reviewer" />
            </div>
          )}
          <div>
            <Label htmlFor="review-fallback" required>
              {t.fallback}
            </Label>
            <RemoteSearchSelect
              id="review-fallback"
              value={fallback}
              selectedOption={optionOf(fallback)}
              onValueChange={choose(setFallback)}
              search={searchActiveUsers}
              placeholder={t.searchUsers}
              emptyMessage={t.noSearchResults}
              aria-label={t.fallback}
            />
            <FieldError form={validation} name="fallback" />
          </div>
        </Section>
        <Section
          title={t.sectionSchedule}
          help={t.sectionScheduleHelp}
          helpID="review-section-schedule"
        >
          <div>
            <Label htmlFor="review-start" required>
              {t.starts}
            </Label>
            <Input
              id="review-start"
              type="datetime-local"
              required
              value={starts}
              onChange={(e) => setStarts(e.target.value)}
              {...validation.fieldProps('starts')}
            />
            <FieldError form={validation} name="starts" />
          </div>
          <div>
            <Label htmlFor="review-duration" required>
              {t.duration}
            </Label>
            <Input
              id="review-duration"
              type="number"
              min={1}
              max={90}
              required
              value={duration}
              onChange={(e) => setDuration(e.target.value)}
              {...validation.fieldProps('duration')}
            />
            <FieldError form={validation} name="duration" />
          </div>
          <div>
            <Label htmlFor="review-recurrence" required>
              {t.recurrence}
            </Label>
            <Input
              id="review-recurrence"
              type="number"
              min={0}
              max={365}
              required
              value={recurrence}
              onChange={(e) => setRecurrence(e.target.value)}
              {...validation.fieldProps('recurrence')}
            />
            <FieldError form={validation} name="recurrence" />
          </div>
        </Section>
        <Section
          title={t.sectionOutcome}
          help={t.sectionOutcomeHelp}
          helpID="review-section-outcome"
        >
          <div>
            <Label htmlFor="review-default" required>
              {t.defaultDecision}
            </Label>
            <Select
              id="review-default"
              value={decision}
              onValueChange={(next) => setDecision(next as ReviewDecision)}
              options={[
                { value: 'retain', label: t.retain },
                { value: 'revoke', label: t.revoke },
              ]}
            />
          </div>
          <label className="flex items-center gap-2 self-end">
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => setEnabled(e.target.checked)}
            />
            {t.enabled}
          </label>
        </Section>
        <div className="flex gap-3">
          <Button type="submit" disabled={busy || !validation.data}>
            {busy ? t.saving : t.save}
          </Button>
          <Button
            variant="outline"
            nativeButton={false}
            render={<a href={initial ? planURL(initial.id) : tenantURL('/admin/access-reviews')} />}
          >
            {t.cancel}
          </Button>
        </div>
      </form>
      {confirming && (
        <ConfirmActionDialog
          title={decision === 'revoke' ? t.confirmCreateTitle : t.confirmSaveTitle}
          target={name.trim()}
          description={decision === 'revoke' ? t.confirmCreate : t.confirmSaveSummary}
          details={
            <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-sm">
              {summary.map(([label, value]) => (
                <div className="contents" key={label}>
                  <dt className="text-slate-600">{label}</dt>
                  <dd className="break-all">{value}</dd>
                </div>
              ))}
            </dl>
          }
          confirmLabel={t.confirmSaveButton}
          confirmVariant={decision === 'revoke' ? 'destructive' : 'default'}
          busy={busy}
          onClose={() => setConfirming(false)}
          onConfirm={() => void persist()}
        />
      )}
    </AdminShell>
  )
}
