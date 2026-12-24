import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import type { ResourceAccessRule } from '../../types'
import { type Dictionary, type FormState, parseScopes } from './mcpResourceServerForm'
import { type OperationRuleProblem, operationRuleProblems } from './operationRuleProblems'

// OperationRulesFields はツール以外の操作の規則を行で編集する。編集画面だけが示し、行にない項目は保つ。
// ツールの規則は Gateway が持ち、ここには置かない (REQ-OAUTH2-064)。
export function OperationRulesFields({
  form,
  onChange,
  t,
}: {
  form: FormState
  onChange: (next: FormState) => void
  t: Dictionary
}) {
  const scopes = parseScopes(form.scopes)
  const problems = operationRuleProblems(form.accessRules, scopes)
  const save = (accessRules: ResourceAccessRule[]) => onChange({ ...form, accessRules })
  const update = (index: number, change: Partial<ResourceAccessRule>) =>
    save(form.accessRules.map((rule, at) => (at === index ? { ...rule, ...change } : rule)))
  return (
    <fieldset className="flex flex-col gap-2 md:col-span-2">
      <legend className="text-sm font-medium">{t.operationsHeading}</legend>
      <p className="text-xs leading-5 text-slate-500">{t.accessRulesHelp}</p>
      {form.accessRules.map((rule, index) => (
        // 行は内容で識別できず、並べ替えもない。
        // biome-ignore lint/suspicious/noArrayIndexKey: 位置だけが行を識別する。
        <div key={index} className="flex flex-wrap items-start gap-3 rounded-md border p-3">
          <RuleNameField
            id={`rule-type-${index}`}
            label={t.ruleResourceType}
            value={rule.resource_type}
            placeholder="document"
            problem={problems[index]?.resourceType}
            onChange={(value) => update(index, { resource_type: value })}
            t={t}
          />
          <RuleNameField
            id={`rule-relation-${index}`}
            label={t.ruleRelation}
            value={rule.relation}
            placeholder="viewer"
            problem={problems[index]?.relation}
            onChange={(value) => update(index, { relation: value })}
            t={t}
          />
          <RuleScopesField
            registered={scopes}
            selected={rule.scopes}
            problem={problems[index]?.scopes}
            onChange={(next) => update(index, { scopes: next })}
            t={t}
          />
          <Button
            type="button"
            variant="outline"
            onClick={() => save(form.accessRules.filter((_, at) => at !== index))}
          >
            {t.ruleRemove}
          </Button>
        </div>
      ))}
      <div>
        <Button
          type="button"
          variant="outline"
          onClick={() => save([...form.accessRules, { resource_type: '', relation: '', scopes }])}
        >
          {t.relationRuleAdd}
        </Button>
      </div>
    </fieldset>
  )
}

function RuleNameField({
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
  problem?: OperationRuleProblem
  onChange: (value: string) => void
  t: Dictionary
}) {
  // 空欄は必須の印と保存のボタンの無効化で示し、足したばかりの行を誤りとして示さない。
  const shown = value === '' ? undefined : problem
  return (
    <div className="flex flex-col gap-1">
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

function RuleScopesField({
  registered,
  selected,
  problem,
  onChange,
  t,
}: {
  registered: string[]
  selected: string[]
  problem?: OperationRuleProblem
  onChange: (scopes: string[]) => void
  t: Dictionary
}) {
  // 登録から外したスコープも示し、規則から外せるようにする。
  const names = [...new Set([...registered, ...selected])]
  // スコープが一つで、それを選んでいれば選ぶものがない。
  if (names.length === 1 && !problem) return null
  return (
    <fieldset className="flex flex-col gap-1">
      <legend className="text-sm font-medium">{t.ruleScopes}</legend>
      {names.length === 0 ? (
        <span className="text-xs text-slate-500">{t.ruleScopesEmpty}</span>
      ) : null}
      {names.map((name) => (
        <label key={name} className="flex items-center gap-2 text-sm">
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
      {problem && names.length > 0 ? <p className="text-xs text-red-700">{t[problem]}</p> : null}
    </fieldset>
  )
}
