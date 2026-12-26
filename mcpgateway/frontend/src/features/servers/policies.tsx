import { useRef, useState } from 'react'
import type { LimitUnit, ListedTool } from '../../api'
import { ErrorArea } from '../../components/alert'
import { Check, Details, Field, Item } from '../../components/form'
import { Badge, Mono, Muted } from '../../components/page'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { useConsole, useOperation } from '../../console'
import { toolHint } from '../../lib/tools'
import { type LimitDraft, newLimit, newPolicy, type PolicyDraft } from './draft'

/** ToolPolicies は、ツールを取得するか名前で加え、ツールごとのポリシーを編集させる。 */
export function ToolPolicies({
  policies,
  onChange,
  declared,
  loadTools,
}: {
  policies: PolicyDraft[]
  onChange: (policies: PolicyDraft[]) => void
  /** declared は、MCP サーバーのスコープである。 */
  declared: string[]
  loadTools: () => Promise<{ tools: ListedTool[]; complete: boolean }>
}) {
  const { t } = useConsole()
  const { run } = useOperation()
  const [failure, setFailure] = useState<string>()
  const [result, setResult] = useState<string>()
  const [name, setName] = useState('')
  const nameInput = useRef<HTMLInputElement>(null)

  /** add は、まだ並んでいないツールだけを加え、その数を返す。 */
  const add = (tools: ListedTool[]) => {
    const listed = new Set(policies.map((policy) => policy.tool.name))
    const added = tools.filter((tool) => tool.name && !listed.has(tool.name))
    onChange([...policies, ...added.map((tool) => newPolicy(tool))])
    return added.length
  }
  const fetchAll = () => {
    setResult(undefined)
    return run(async () => {
      const listed = await loadTools()
      const count = add(listed.tools)
      const added =
        count === 0
          ? t('Every tool is already listed.', 'すべてのツールが、すでに並んでいます。')
          : t(`Added ${count} tools.`, `${count} 件のツールを加えました。`)
      const incomplete = t(
        ' The list is incomplete; other tools may exist.',
        '一覧は途中までで、ほかにもツールがある可能性があります。',
      )
      setResult(listed.complete ? added : added + incomplete)
    }, setFailure)
  }
  const addNamed = () => {
    add([{ name: name.trim() }])
    setName('')
    nameInput.current?.focus()
  }
  return (
    <div className="flex flex-col gap-4">
      <div>
        <Button onClick={fetchAll}>{t('Get the tools', 'ツールを取得')}</Button>
      </div>
      <ErrorArea message={failure} />
      <div role="status" className="empty:hidden">
        {result && <Muted>{result}</Muted>}
      </div>
      {policies.map((policy) => (
        <Policy
          key={policy.tool.name}
          policy={policy}
          declared={declared}
          onChange={(next) => onChange(policies.map((other) => (other === policy ? next : other)))}
          onRemove={() => onChange(policies.filter((other) => other !== policy))}
        />
      ))}
      <Details summary={t('Enter a tool name yourself', 'ツール名を手で入力する')}>
        <Input
          ref={nameInput}
          maxLength={128}
          aria-label={t('Tool name', 'ツール名')}
          placeholder={t('Tool name', 'ツール名')}
          value={name}
          onChange={(event) => setName(event.target.value)}
          onKeyDown={(event) => {
            // 変換の確定の Enter では加えない。
            if (event.key !== 'Enter' || event.nativeEvent.isComposing) return
            event.preventDefault()
            addNamed()
          }}
        />
        <div>
          <Button size="sm" onClick={addNamed}>
            {t('Add', '追加')}
          </Button>
        </div>
      </Details>
    </div>
  )
}

function Policy({
  policy,
  declared,
  onChange,
  onRemove,
}: {
  policy: PolicyDraft
  declared: string[]
  onChange: (policy: PolicyDraft) => void
  onRemove: () => void
}) {
  const { t, session } = useConsole()
  const { approval } = session.features
  const { tool, scopes, limits } = policy
  const change = (next: Partial<PolicyDraft>) => onChange({ ...policy, ...next })
  const hint = toolHint(tool, t)
  return (
    <Item>
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <div>
          <h3 className="font-mono text-[0.8125rem] font-semibold wrap-anywhere">{tool.name}</h3>
          {tool.title && <Muted>{tool.title}</Muted>}
        </div>
        <div className="flex items-center gap-2">
          {hint && <Badge tone={tool.destructive_hint ? 'bad' : 'neutral'}>{hint}</Badge>}
          <Button variant="destructive" size="sm" onClick={onRemove}>
            {t('Remove', '取り除く')}
          </Button>
        </div>
      </div>
      <fieldset className="min-w-0">
        <legend className="mb-1.5 font-medium">{t('Required scopes', '必要なスコープ')}</legend>
        <div className="flex flex-wrap gap-x-5 gap-y-1.5">
          {declared.map((scope) => (
            <Check
              key={scope}
              label={<Mono>{scope}</Mono>}
              checked={scopes.includes(scope)}
              onChange={(checked) =>
                change({
                  scopes: checked ? [...scopes, scope] : scopes.filter((other) => other !== scope),
                })
              }
            />
          ))}
        </div>
        {declared.length === 0 && (
          <Muted>
            {t(
              'Enter the scopes above to choose from them.',
              '上の「スコープ」に入力すると、ここから選べます。',
            )}
          </Muted>
        )}
        {scopes.length === 0 && (
          <Muted>
            {t(
              'None selected: every scope of this MCP server is required.',
              '選ばなければ、この MCP サーバーのすべてのスコープを求めます。',
            )}
          </Muted>
        )}
      </fieldset>
      <Details
        open={Boolean(
          policy.denyWhen || policy.requireApproval || policy.requireApprovalWhen || limits.length,
        )}
        summary={
          approval
            ? t('Conditions, approval and limits', '条件、承認、回数の上限')
            : t('Conditions and limits', '条件と回数の上限')
        }
      >
        <Field
          label={t('Deny when', '拒否する条件')}
          hint={t(
            'A CEL expression. Calls for which it is true are refused.',
            'CEL の式です。真になる呼び出しを拒否します。',
          )}
        >
          {(control) => (
            <Input
              {...control}
              placeholder={'arguments.document_id == "handbook"'}
              value={policy.denyWhen}
              onChange={(event) => change({ denyWhen: event.target.value })}
            />
          )}
        </Field>
        {approval && (
          <>
            <Check
              label={t('Always require approval by a person', '常に人の承認を求める')}
              checked={policy.requireApproval}
              onChange={(requireApproval) => change({ requireApproval })}
            />
            <Field
              label={t('Require approval when', '承認を求める条件')}
              hint={t(
                'A CEL expression. Calls for which it is true need approval by a person.',
                'CEL の式です。真になる呼び出しに、人の承認を求めます。',
              )}
            >
              {(control) => (
                <Input
                  {...control}
                  placeholder="arguments.amount > 10000"
                  value={policy.requireApprovalWhen}
                  onChange={(event) => change({ requireApprovalWhen: event.target.value })}
                />
              )}
            </Field>
          </>
        )}
        <Limits limits={limits} onChange={(next) => change({ limits: next })} />
      </Details>
    </Item>
  )
}

function Limits({
  limits,
  onChange,
}: {
  limits: LimitDraft[]
  onChange: (limits: LimitDraft[]) => void
}) {
  const { t, session } = useConsole()
  // 加えた行の最初の欄へフォーカスを移す。保存済みの行を開いたときは移さない。
  const [added, setAdded] = useState<string>()
  const add = () => {
    const limit = newLimit()
    setAdded(limit.key)
    onChange([...limits, limit])
  }
  return (
    <fieldset className="flex min-w-0 flex-col gap-4">
      <legend className="mb-1.5 font-medium">{t('Limits on calls', '回数の上限')}</legend>
      {limits.map((limit) => {
        const change = (next: Partial<LimitDraft>) =>
          onChange(limits.map((other) => (other === limit ? { ...limit, ...next } : other)))
        const countBy = (unit: LimitUnit, label: string) => (
          <Check
            label={label}
            checked={limit.by.includes(unit)}
            onChange={(checked) =>
              change({
                by: (['user', 'agent'] as const).filter((other) =>
                  other === unit ? checked : limit.by.includes(other),
                ),
              })
            }
          />
        )
        return (
          <Item key={limit.key} className="bg-muted">
            <div className="grid grid-cols-[repeat(auto-fit,minmax(12rem,1fr))] gap-x-4 gap-y-3">
              <Field label={t('Calls', '回数')}>
                {(control) => (
                  <Input
                    {...control}
                    autoFocus={limit.key === added}
                    type="number"
                    min={1}
                    required
                    value={limit.calls}
                    onChange={(event) => change({ calls: event.target.value })}
                  />
                )}
              </Field>
              <Field label={t('Within (seconds)', '期間（秒）')}>
                {(control) => (
                  <Input
                    {...control}
                    type="number"
                    min={1}
                    required
                    value={limit.seconds}
                    onChange={(event) => change({ seconds: event.target.value })}
                  />
                )}
              </Field>
            </div>
            <div className="flex flex-wrap gap-x-5 gap-y-1.5">
              {countBy('user', t('Count each user separately', 'ユーザーごとに数える'))}
              {session.features.agent &&
                countBy('agent', t('Count each agent separately', 'エージェントごとに数える'))}
            </div>
            <div>
              <Button
                variant="destructive"
                size="sm"
                onClick={() => onChange(limits.filter((other) => other !== limit))}
              >
                {t('Remove', '取り除く')}
              </Button>
            </div>
          </Item>
        )
      })}
      <div>
        <Button size="sm" onClick={add}>
          {t('Add a limit', '上限を追加')}
        </Button>
      </div>
    </fieldset>
  )
}
