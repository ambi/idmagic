import { useState } from 'react'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import type { GatewayToolRule, ToolChanges } from '../../types'
import { AccessRuleConstraints } from './AccessRuleConstraints'
import type { Dictionary, ToolRules } from './relayForm'

// ToolRulesFields は公開するツールを、名前と変更度だけの行で編集する (REQ-OAUTH2-123)。
// ツールの集合と変更度の正本はこの規則であり、IdMagic はほかにツールを持たない。
export function ToolRulesFields({
  rules,
  fixedNames,
  onChange,
  t,
}: {
  rules: ToolRules
  // fixedNames は、ツールの集合を REST の操作の選択が決めることを表す。
  fixedNames: boolean
  onChange: (next: ToolRules) => void
  t: Dictionary
}) {
  const [newName, setNewName] = useState('')
  const names = Object.keys(rules).sort()
  const trimmed = newName.trim()
  const duplicate = Object.hasOwn(rules, trimmed)

  const update = (name: string, change: Partial<GatewayToolRule>) =>
    onChange({ ...rules, [name]: { ...rules[name], ...change } })
  const remove = (name: string) => {
    const next = { ...rules }
    delete next[name]
    onChange(next)
  }
  const add = () => {
    if (!trimmed || duplicate) return
    onChange({ ...rules, [trimmed]: {} })
    setNewName('')
  }

  return (
    <fieldset className="flex flex-col gap-2 md:col-span-2">
      <legend className="text-sm font-medium">{t.tools}</legend>
      <p className="text-xs leading-5 text-slate-500">{t.toolsHelp}</p>
      {names.length === 0 ? <p className="text-sm text-slate-600">{t.toolsEmpty}</p> : null}
      {names.map((name, index) => (
        <div key={name} className="flex flex-col gap-2 rounded-md border p-3">
          <div className="flex flex-wrap items-end justify-between gap-3">
            <p className="min-w-0 flex-1 self-center break-all font-mono text-sm">{name}</p>
            <ToolImpactField
              id={`tool-impact-${index}`}
              value={rules[name]?.impact}
              onChange={(impact) => update(name, { impact })}
              t={t}
            />
            {fixedNames ? null : (
              <Button
                type="button"
                variant="outline"
                aria-label={`${t.toolRemove} ${name}`}
                onClick={() => remove(name)}
              >
                {t.toolRemove}
              </Button>
            )}
          </div>
          <AccessRuleConstraints
            rule={rules[name] ?? {}}
            index={index}
            onChange={(change) => update(name, change)}
            t={t}
          />
        </div>
      ))}
      {fixedNames ? null : (
        <div className="flex flex-wrap items-end gap-2">
          <div className="flex flex-col gap-1">
            <Label htmlFor="gateway-tool-name">{t.toolName}</Label>
            <Input
              id="gateway-tool-name"
              value={newName}
              onChange={(event) => setNewName(event.target.value)}
              aria-invalid={duplicate || undefined}
              aria-describedby={duplicate ? 'gateway-tool-name-error' : undefined}
            />
          </div>
          <Button type="button" variant="outline" disabled={!trimmed || duplicate} onClick={add}>
            {t.toolAdd}
          </Button>
        </div>
      )}
      {duplicate ? (
        <p id="gateway-tool-name-error" className="text-xs text-red-700">
          {t.toolNameDuplicate}
        </p>
      ) : null}
    </fieldset>
  )
}

// ToolImpactField はツールの変更度を選ぶ。空は変更度がなく、「すべて」の段階にだけ含まれることを示す (REQ-OAUTH2-123)。
function ToolImpactField({
  id,
  value,
  onChange,
  t,
}: {
  id: string
  value: ToolChanges | undefined
  onChange: (impact: ToolChanges | undefined) => void
  t: Dictionary
}) {
  return (
    <div className="flex flex-col gap-1">
      <Label htmlFor={id}>{t.toolImpact}</Label>
      <Select
        id={id}
        value={value ?? ''}
        onValueChange={(next) => onChange(next ? (next as ToolChanges) : undefined)}
        options={[
          { value: 'none', label: t.toolImpactNone },
          { value: 'reversible', label: t.toolImpactReversible },
          { value: 'irreversible', label: t.toolImpactIrreversible },
          { value: '', label: t.toolImpactUnset },
        ]}
      />
      {value ? null : <p className="text-xs text-slate-600">{t.toolImpactUnsetHelp}</p>}
    </div>
  )
}
