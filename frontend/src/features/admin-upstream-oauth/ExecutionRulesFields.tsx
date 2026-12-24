import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import type { UpstreamOAuthExecutionRule } from '../../types'
import type { adminUpstreamOAuthDictionary } from './AdminUpstreamOAuthPage.i18n'
import { type ExecutionRuleProblem, executionRuleProblems } from './executionRuleProblems'

type Dictionary = (typeof adminUpstreamOAuthDictionary)['en']

const METHODS = ['GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE']

// 規則の ID は監査の記録で規則を指す。画面で作る規則には、使っていない番号を付ける。
function newRuleID(rules: UpstreamOAuthExecutionRule[]): string {
  let number = rules.length + 1
  while (rules.some((rule) => rule.id === `rule-${number}`)) number++
  return `rule-${number}`
}

// ExecutionRulesFields は、保管したトークンで呼べる API の規則を行で編集する (REQ-UPSTREAMOAUTH-019)。
export function ExecutionRulesFields({
  rules,
  allowedScopes,
  onChange,
  t,
}: {
  rules: UpstreamOAuthExecutionRule[]
  allowedScopes: string[]
  onChange: (rules: UpstreamOAuthExecutionRule[]) => void
  t: Dictionary
}) {
  const problems = executionRuleProblems(rules, allowedScopes)
  const update = (id: string, change: Partial<UpstreamOAuthExecutionRule>) =>
    onChange(rules.map((rule) => (rule.id === id ? { ...rule, ...change } : rule)))
  return (
    <fieldset className="grid gap-3 md:col-span-2">
      <legend className="text-sm font-medium">{t.rules}</legend>
      <p className="text-xs leading-5 text-slate-500">{t.rulesHelp}</p>
      {rules.length === 0 ? <p className="text-sm text-slate-600">{t.rulesEmpty}</p> : null}
      {rules.map((rule, index) => (
        <div key={rule.id} className="grid items-start gap-3 rounded-md border p-3 md:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor={`rule-method-${index}`}>{t.ruleMethod}</Label>
            <Select
              id={`rule-method-${index}`}
              value={rule.method}
              onValueChange={(method) => update(rule.id, { method })}
              options={METHODS.map((method) => ({ value: method, label: method }))}
            />
          </div>
          <RuleTextField
            id={`rule-origin-${index}`}
            label={t.ruleOrigin}
            value={rule.origin}
            placeholder="https://api.example.com"
            problem={problems[index]?.origin}
            onChange={(origin) => update(rule.id, { origin })}
            t={t}
          />
          <RuleTextField
            id={`rule-path-${index}`}
            label={t.rulePath}
            value={rule.path_prefix}
            placeholder="/v1/events"
            problem={problems[index]?.path}
            onChange={(path_prefix) => update(rule.id, { path_prefix })}
            t={t}
          />
          <RuleScopes
            allowed={allowedScopes}
            selected={rule.required_scopes}
            problem={problems[index]?.scopes}
            onChange={(required_scopes) => update(rule.id, { required_scopes })}
            t={t}
          />
          <div className="md:col-span-2">
            <Button
              type="button"
              variant="outline"
              aria-label={`${t.ruleRemove}: ${rule.id}`}
              onClick={() => onChange(rules.filter((item) => item.id !== rule.id))}
            >
              {t.ruleRemove}
            </Button>
          </div>
        </div>
      ))}
      <div>
        <Button
          type="button"
          variant="outline"
          onClick={() =>
            onChange([
              ...rules,
              {
                id: newRuleID(rules),
                method: 'GET',
                origin: '',
                path_prefix: '',
                required_scopes: [],
              },
            ])
          }
        >
          {t.ruleAdd}
        </Button>
      </div>
    </fieldset>
  )
}

function RuleTextField({
  id,
  label,
  value,
  placeholder,
  problem,
  onChange,
  t,
}: {
  id: string
  label: string
  value: string
  placeholder: string
  problem?: ExecutionRuleProblem
  onChange: (value: string) => void
  t: Dictionary
}) {
  // 空欄は必須の印と登録のボタンの無効化で示し、足したばかりの行を誤りとして示さない。
  const shown = value === '' ? undefined : problem
  return (
    <div className="grid gap-1.5">
      <Label htmlFor={id} required>
        {label}
      </Label>
      <Input
        id={id}
        value={value}
        placeholder={placeholder}
        required
        aria-invalid={shown ? true : undefined}
        aria-describedby={shown ? `${id}-error` : undefined}
        onChange={(event) => onChange(event.target.value)}
      />
      {shown ? (
        <p id={`${id}-error`} className="text-xs text-red-700">
          {t[shown]}
        </p>
      ) : null}
    </div>
  )
}

function RuleScopes({
  allowed,
  selected,
  problem,
  onChange,
  t,
}: {
  allowed: string[]
  selected: string[]
  problem?: ExecutionRuleProblem
  onChange: (scopes: string[]) => void
  t: Dictionary
}) {
  // 許可から外したスコープも示し、規則から外せるようにする。
  const names = [...new Set([...allowed, ...selected])]
  return (
    <fieldset className="grid gap-1.5">
      <legend className="text-sm font-medium">{t.ruleScopes}</legend>
      {names.length === 0 ? (
        <span className="text-xs text-slate-500">{t.ruleScopesEmpty}</span>
      ) : null}
      {names.map((name) => (
        <label key={name} className="flex items-center gap-2 break-all text-sm">
          <input
            type="checkbox"
            checked={selected.includes(name)}
            onChange={(event) =>
              onChange(
                event.target.checked
                  ? [...selected, name]
                  : selected.filter((item) => item !== name),
              )
            }
          />
          <code className="text-xs">{name}</code>
        </label>
      ))}
      {problem ? <p className="text-xs text-red-700">{t[problem]}</p> : null}
    </fieldset>
  )
}
