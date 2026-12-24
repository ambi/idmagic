import type { ReactNode } from 'react'
import { CharacterCount } from '../../components/CharacterCount'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import type { GatewayToolRule, ResourceAccessLimit } from '../../types'
import {
  type AccessRuleProblem,
  accessRuleProblems,
  hasProblems,
  LIMIT_UNITS,
  MAX_CONDITION_EXPRESSION_CHARS,
  MAX_LIMITS,
} from './accessRuleProblems'
import type { Dictionary } from './relayForm'

const textareaClass =
  'rounded-md border border-slate-300 bg-white p-2 font-mono text-sm text-slate-900 focus:border-blue-500 focus:outline-none'

// 空の入力は項目を除く。JSON.stringify は undefined の項目を書かない。
const orUndefined = (value: string) => (value === '' ? undefined : value)

// described は欄の問題を表示する間だけ、エラー文への参照と aria-invalid を付ける。
// fieldset には aria-invalid を使えないので、群では aria-describedby だけを使う。
function described(id: string, problem: AccessRuleProblem | undefined, help?: string) {
  const ids = [help, problem ? `${id}-error` : undefined].filter(Boolean).join(' ')
  return {
    'aria-invalid': problem ? (true as const) : undefined,
    'aria-describedby': ids === '' ? undefined : ids,
  }
}

function RowError({ id, problem, t }: { id: string; problem?: AccessRuleProblem; t: Dictionary }) {
  if (!problem) return null
  return (
    <p id={`${id}-error`} className="text-xs leading-5 text-destructive">
      {t[problem]}
    </p>
  )
}

function Field({ children }: { children: ReactNode }) {
  return <div className="flex flex-col gap-1">{children}</div>
}

/**
 * AccessRuleConstraints はツール一件の条件、承認、上限を編集する。閉じておき、設定の有無だけを示す (REQ-OAUTH2-123)。
 */
export function AccessRuleConstraints({
  rule,
  index,
  onChange,
  t,
}: {
  rule: GatewayToolRule
  index: number
  onChange: (change: Partial<GatewayToolRule>) => void
  t: Dictionary
}) {
  const problems = accessRuleProblems(rule)
  const { impact: _impact, ...constraints } = rule
  const configured = Object.values(constraints).some(Boolean)
  const limits = rule.limits ?? []
  const id = (name: string) => `rule-${name}-${index}`
  const setLimit = (position: number, change: Partial<ResourceAccessLimit>) =>
    onChange({
      limits: limits.map((limit, at) => (at === position ? { ...limit, ...change } : limit)),
    })
  const unitLabel = {
    agent: t.ruleLimitByAgent,
    user: t.ruleLimitByUser,
  }
  return (
    <details className="w-full text-sm">
      <summary className="cursor-pointer text-slate-600">
        {t.ruleConstraints}
        {hasProblems(problems) ? (
          <span className="ml-2 text-destructive">{t.ruleConstraintsInvalid}</span>
        ) : configured ? (
          <span className="ml-2 text-slate-500">{t.ruleConstraintsConfigured}</span>
        ) : null}
      </summary>
      <div className="mt-2 flex flex-col gap-3">
        <label className="flex items-center gap-2 text-sm">
          <input
            id={id('approval')}
            type="checkbox"
            checked={rule.require_approval === true}
            onChange={(event) => onChange({ require_approval: event.target.checked || undefined })}
          />
          {t.ruleApproval}
        </label>
        <fieldset className="flex flex-col gap-2" aria-describedby={id('condition-help')}>
          <legend className="text-sm font-medium">{t.ruleCondition}</legend>
          <p id={id('condition-help')} className="text-xs leading-5 text-slate-500">
            {t.ruleConditionHelp}
          </p>
          <Field>
            <Label htmlFor={id('deny-when')}>{t.ruleDenyWhen}</Label>
            <textarea
              id={id('deny-when')}
              rows={2}
              className={textareaClass}
              value={rule.deny_when ?? ''}
              onChange={(event) => onChange({ deny_when: orUndefined(event.target.value) })}
              {...described(id('deny-when'), problems.denyWhen)}
            />
            <RowError id={id('deny-when')} problem={problems.denyWhen} t={t} />
            <CharacterCount
              value={rule.deny_when ?? ''}
              max={MAX_CONDITION_EXPRESSION_CHARS}
              trim={false}
            />
          </Field>
          <Field>
            <Label htmlFor={id('require-approval-when')}>{t.ruleRequireApprovalWhen}</Label>
            <textarea
              id={id('require-approval-when')}
              rows={2}
              className={textareaClass}
              value={rule.require_approval_when ?? ''}
              onChange={(event) =>
                onChange({ require_approval_when: orUndefined(event.target.value) })
              }
              {...described(id('require-approval-when'), problems.requireApprovalWhen)}
            />
            <CharacterCount
              value={rule.require_approval_when ?? ''}
              max={MAX_CONDITION_EXPRESSION_CHARS}
              trim={false}
            />
            <RowError
              id={id('require-approval-when')}
              problem={problems.requireApprovalWhen}
              t={t}
            />
          </Field>
        </fieldset>
        <fieldset
          className="flex flex-col gap-2"
          aria-describedby={
            described(id('limits'), problems.limitsGroup, id('limits-help'))['aria-describedby']
          }
        >
          <legend className="text-sm font-medium">{t.ruleLimits}</legend>
          <p id={id('limits-help')} className="text-xs leading-5 text-slate-500">
            {t.ruleLimitsHelp}
          </p>
          <RowError id={id('limits')} problem={problems.limitsGroup} t={t} />
          {limits.map((limit, position) => {
            const limitID = (name: string) => `rule-limit-${name}-${index}-${position}`
            const problem = problems.limits[position] ?? {}
            return (
              // 上限は内容で識別できず、並べ替えもない。
              // biome-ignore lint/suspicious/noArrayIndexKey: 位置だけが上限を識別する。
              <div key={position} className="flex flex-wrap items-end gap-3">
                <Field>
                  <Label htmlFor={limitID('max')} required>
                    {t.ruleLimitMaxRequests}
                  </Label>
                  <Input
                    id={limitID('max')}
                    type="number"
                    inputMode="numeric"
                    className="w-40"
                    value={String(limit.max_requests)}
                    required
                    onChange={(event) =>
                      setLimit(position, { max_requests: Number(event.target.value) })
                    }
                    {...described(limitID('max'), problem.maxRequests)}
                  />
                  <RowError id={limitID('max')} problem={problem.maxRequests} t={t} />
                </Field>
                <Field>
                  <Label htmlFor={limitID('window')} required>
                    {t.ruleLimitWindowSeconds}
                  </Label>
                  <Input
                    id={limitID('window')}
                    type="number"
                    inputMode="numeric"
                    className="w-40"
                    value={String(limit.window_seconds)}
                    required
                    onChange={(event) =>
                      setLimit(position, { window_seconds: Number(event.target.value) })
                    }
                    {...described(limitID('window'), problem.windowSeconds)}
                  />
                  <RowError id={limitID('window')} problem={problem.windowSeconds} t={t} />
                </Field>
                <fieldset className="flex flex-wrap items-center gap-3">
                  <legend className="text-sm">{t.ruleLimitBy}</legend>
                  {LIMIT_UNITS.map((unit) => (
                    <label key={unit} className="flex items-center gap-2 text-sm">
                      <input
                        type="checkbox"
                        checked={limit.by?.includes(unit) ?? false}
                        onChange={(event) => {
                          const by = (limit.by ?? []).filter((item) => item !== unit)
                          if (event.target.checked) by.push(unit)
                          setLimit(position, { by: by.length > 0 ? by : undefined })
                        }}
                      />
                      {unitLabel[unit]}
                    </label>
                  ))}
                </fieldset>
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => {
                    const next = limits.filter((_, at) => at !== position)
                    onChange({ limits: next.length > 0 ? next : undefined })
                  }}
                >
                  {t.ruleLimitRemove}
                </Button>
              </div>
            )
          })}
          {limits.length < MAX_LIMITS ? (
            <div>
              <Button
                type="button"
                variant="outline"
                onClick={() =>
                  onChange({ limits: [...limits, { max_requests: 100, window_seconds: 3600 }] })
                }
              >
                {t.ruleLimitAdd}
              </Button>
            </div>
          ) : null}
        </fieldset>
      </div>
    </details>
  )
}
