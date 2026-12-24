import { parse } from 'yaml'
import { Alert } from '../../components/ui/alert'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { useDictionary } from '../../lib/i18n'
import type { McpGatewayUpstream } from '../../types'
import { adminMcpGatewaysDictionary } from './AdminMcpGatewayPages.i18n'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import type { FormState } from './mcpResourceServerForm'

type RestConfig = NonNullable<McpGatewayUpstream['rest']>

function openApiOperations(raw: string): RestConfig['tools'] {
  if (!raw.trim()) return []
  const document = parse(raw) as Record<string, unknown>
  if (!document || typeof document.openapi !== 'string' || !/^3\.[01]\./.test(document.openapi)) {
    throw new Error('Invalid OpenAPI version')
  }
  const object = (value: unknown): Record<string, unknown> => {
    if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
    return value as Record<string, unknown>
  }
  const resolve = (value: unknown) => {
    let result = object(value)
    for (let depth = 0; typeof result.$ref === 'string'; depth++) {
      if (depth === 64 || !result.$ref.startsWith('#/')) throw new Error('Invalid reference')
      let target: unknown = document
      for (const segment of result.$ref.slice(2).split('/')) {
        const key = segment.replaceAll('~1', '/').replaceAll('~0', '~')
        const parent = object(target)
        if (!Object.hasOwn(parent, key)) throw new Error('Invalid reference')
        target = parent[key]
      }
      result = object(target)
    }
    return result
  }
  const tools: RestConfig['tools'] = []
  for (const item of Object.values(object(document.paths))) {
    const path = resolve(item)
    for (const method of ['get', 'post', 'put', 'patch', 'delete', 'head', 'options']) {
      const operation = resolve(path[method])
      if (typeof operation.operationId !== 'string' || !operation.operationId) continue
      const description = operation.description ?? operation.summary ?? operation.operationId
      tools.push({
        operation_id: operation.operationId,
        name: operation.operationId,
        description: String(description),
      })
    }
  }
  return tools
}

// RestOperationsEditor は OpenAPI 文書から、ツールとして公開する操作を選ばせる。選んだ操作には規則の行を作る。
export function RestOperationsEditor({
  rest,
  form,
  onChange,
}: {
  rest: RestConfig
  form: FormState
  onChange: (value: RestConfig, rules: FormState['gatewayRules']) => void
}) {
  const t = useDictionary(adminMcpGatewaysDictionary)
  const common = useDictionary(adminMcpResourceServersDictionary)
  let operations: RestConfig['tools'] = []
  let invalid = false
  try {
    operations = openApiOperations(rest.openapi)
  } catch {
    invalid = true
  }
  function changeDocument(openapi: string) {
    const rules = { ...form.gatewayRules }
    for (const tool of rest.tools) delete rules[tool.name]
    onChange({ openapi, tools: [] }, rules)
  }
  function toggle(operation: RestConfig['tools'][number]) {
    const selected = rest.tools.find((tool) => tool.operation_id === operation.operation_id)
    const rules = { ...form.gatewayRules }
    if (selected) {
      delete rules[selected.name]
      onChange({ ...rest, tools: rest.tools.filter((tool) => tool !== selected) }, rules)
    } else {
      rules[operation.name] = { impact: 'irreversible' }
      onChange({ ...rest, tools: [...rest.tools, operation] }, rules)
    }
  }
  function edit(
    selected: RestConfig['tools'][number],
    change: Partial<RestConfig['tools'][number]>,
  ) {
    const next = { ...selected, ...change }
    const rules = { ...form.gatewayRules }
    if (next.name !== selected.name) {
      rules[next.name] = rules[selected.name]
      delete rules[selected.name]
    }
    onChange({ ...rest, tools: rest.tools.map((tool) => (tool === selected ? next : tool)) }, rules)
  }
  return (
    <fieldset className="grid gap-2">
      <Label htmlFor="rest-openapi">{t.restDocument}</Label>
      <Input
        type="file"
        accept=".json,.yaml,.yml"
        onChange={async (event) => {
          const file = event.target.files?.[0]
          if (file) changeDocument(await file.text())
        }}
      />
      <textarea
        id="rest-openapi"
        className="min-h-32 rounded-md border p-2 font-mono text-sm"
        value={rest.openapi}
        onChange={(event) => changeDocument(event.target.value)}
      />
      {invalid && <Alert variant="destructive">{t.restInvalid}</Alert>}
      <legend className="text-sm font-medium">{t.restOperations}</legend>
      {operations.map((operation, index) => {
        const selected = rest.tools.find((tool) => tool.operation_id === operation.operation_id)
        return (
          <div key={operation.operation_id} className="grid gap-2 rounded-md border p-3">
            <label className="flex items-center gap-2">
              <input type="checkbox" checked={!!selected} onChange={() => toggle(operation)} />
              {operation.operation_id}
            </label>
            {selected && (
              <>
                <Label htmlFor={`rest-name-${index}`}>{common.toolName}</Label>
                <Input
                  id={`rest-name-${index}`}
                  value={selected.name}
                  onChange={(event) => edit(selected, { name: event.target.value })}
                />
                <Label htmlFor={`rest-description-${index}`}>{t.restDescription}</Label>
                <Input
                  id={`rest-description-${index}`}
                  value={selected.description}
                  onChange={(event) => edit(selected, { description: event.target.value })}
                />
              </>
            )}
          </div>
        )
      })}
    </fieldset>
  )
}
