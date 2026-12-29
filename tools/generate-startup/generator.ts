type Condition = { key: string; equals?: string; notEmpty?: true }
type Field = {
  key: string
  parser: string
  default?: string | number | boolean | string[]
  defaultFrom?: string
  allowed?: string[]
  allowedFrom?: 'registry'
  min?: number
  max?: number
  description: string
  requiredWhen?: Condition[]
  constraint?: string
  atMost?: string
}
type Section = {
  name: string
  title?: string
  processes?: string
  summary?: string
  includes?: string[]
  fields: Field[]
}
export type Configuration = { version: number; sections: Section[] }
export type Priorities = {
  version: number
  enabledKey: string
  classes: { name: string; stage: string; limitKey: string; behavior: string }[]
  rules: { path: string; exact?: boolean; class: string }[]
}

const parsers: Record<string, string> = {
  String: 'string',
  URL: 'string',
  Secret: 'Secret',
  Bool: 'bool',
  PositiveInt: 'int',
  NonNegativeInt: 'int',
  NonNegativeInt32: 'int32',
  NonNegativeUint32: 'uint32',
  FloatRange: 'float64',
  PositiveDuration: 'time.Duration',
  Enum: 'string',
  EnumFold: 'string',
  OptionalEnum: 'string',
  OptionalEnumFold: 'string',
  RequiredEnumFold: 'string',
  RequiredSecret: 'Secret',
  StringList: '[]string',
  EnumList: '[]string',
}
const quote = (value: string) => JSON.stringify(value)
const goList = (values: string[]) => `[]string{${values.map(quote).join(', ')}}`

function object(
  value: unknown,
  allowed: string[],
  where: string,
): asserts value is Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value))
    throw new Error(`${where}: expected object`)
  for (const key of Object.keys(value)) {
    if (!allowed.includes(key)) throw new Error(`${where}: unknown property ${key}`)
  }
}
function text(value: unknown, where: string): asserts value is string {
  if (typeof value !== 'string' || !value) throw new Error(`${where}: expected nonempty string`)
}
function array(value: unknown, where: string): asserts value is unknown[] {
  if (!Array.isArray(value)) throw new Error(`${where}: expected array`)
}
function strings(value: unknown, where: string): asserts value is string[] {
  array(value, where)
  for (const item of value) text(item, where)
}
function conditions(value: unknown, fields: Map<string, Field>, where: string) {
  if (value === undefined) return
  array(value, where)
  if (!value.length) throw new Error(`${where}: empty condition`)
  for (const item of value) {
    object(item, ['key', 'equals', 'notEmpty'], where)
    text(item.key, where)
    const target = fields.get(item.key)
    if (!target || parsers[target.parser] !== 'string')
      throw new Error(`${where}: unknown or non-string condition key ${item.key}`)
    if ((item.equals === undefined) === (item.notEmpty === undefined))
      throw new Error(`${where}: choose equals or notEmpty`)
    if (item.equals !== undefined) {
      text(item.equals, where)
      if (target.allowed && !target.allowed.includes(item.equals))
        throw new Error(`${where}: unknown enum value ${item.equals}`)
    } else if (item.notEmpty !== true) throw new Error(`${where}: notEmpty must be true`)
  }
}
export function parseConfiguration(input: unknown): Configuration {
  object(input, ['version', 'sections'], 'configuration')
  if (input.version !== 1) throw new Error('unsupported configuration version')
  array(input.sections, 'sections')
  if (!input.sections.length) throw new Error('sections must not be empty')
  const names = new Set<string>()
  const descriptions = new Map<string, string>()
  for (const section of input.sections) {
    object(section, ['name', 'title', 'processes', 'summary', 'includes', 'fields'], 'section')
    text(section.name, 'section.name')
    if (!/^[A-Z][A-Za-z]+$/.test(section.name) || names.has(section.name))
      throw new Error(`duplicate or invalid section ${section.name}`)
    names.add(section.name)
    if (section.title !== undefined) {
      text(section.title, section.name)
      text(section.processes, section.name)
      text(section.summary, section.name)
    }
    if (section.includes !== undefined) strings(section.includes, section.name)
    array(section.fields, section.name)
    if (!section.fields.length) throw new Error(`${section.name}: no fields`)
    const fields = new Map<string, Field>()
    for (const raw of section.fields) {
      object(
        raw,
        [
          'key',
          'parser',
          'default',
          'defaultFrom',
          'allowed',
          'allowedFrom',
          'min',
          'max',
          'description',
          'requiredWhen',
          'constraint',
          'atMost',
        ],
        section.name,
      )
      text(raw.key, section.name)
      text(raw.parser, raw.key)
      text(raw.description, raw.key)
      for (const property of ['defaultFrom', 'constraint', 'atMost']) {
        if (raw[property] !== undefined) text(raw[property], `${raw.key}.${property}`)
      }
      if (!/^[A-Z][A-Z0-9_]*$/.test(raw.key) || fields.has(raw.key))
        throw new Error(`duplicate or invalid key ${raw.key}`)
      const parser = parsers[raw.parser]
      if (!parser) throw new Error(`${raw.key}: unknown parser ${raw.parser}`)
      if (descriptions.has(raw.key) && descriptions.get(raw.key) !== raw.description)
        throw new Error(`${raw.key}: conflicting descriptions`)
      descriptions.set(raw.key, raw.description)
      const field = raw as Field
      if (field.allowed !== undefined) {
        strings(field.allowed, field.key)
        if (!field.allowed.length || new Set(field.allowed).size !== field.allowed.length)
          throw new Error(`${field.key}: invalid allowed values`)
      }
      if (
        field.allowedFrom !== undefined &&
        (field.allowedFrom !== 'registry' || section.name !== 'Features')
      )
        throw new Error(`${field.key}: unknown allowedFrom`)
      if (field.parser.startsWith('Enum') || field.parser.includes('Enum')) {
        if ((field.allowed === undefined) === (field.allowedFrom === undefined))
          throw new Error(`${field.key}: declare allowed or allowedFrom`)
      } else if (field.allowed || field.allowedFrom)
        throw new Error(`${field.key}: allowed values require an enum parser`)
      if (parsers[field.parser] === 'Secret' && (field.default !== undefined || field.defaultFrom))
        throw new Error(`${field.key}: secrets must not declare defaults or value validators`)
      if (
        ['OptionalEnum', 'OptionalEnumFold', 'RequiredEnumFold'].includes(field.parser) &&
        (field.default !== undefined || field.defaultFrom !== undefined)
      ) {
        throw new Error(`${field.key}: this parser has no default`)
      }
      if (field.defaultFrom) {
        const dependency = fields.get(field.defaultFrom)
        if (field.default !== undefined || !dependency || dependency.parser !== field.parser)
          throw new Error(`${field.key}: invalid defaultFrom ${field.defaultFrom}`)
      } else if (
        ![
          'Secret',
          'RequiredSecret',
          'OptionalEnum',
          'OptionalEnumFold',
          'RequiredEnumFold',
        ].includes(field.parser)
      ) {
        if (parser === '[]string') {
          array(field.default, field.key)
          for (const item of field.default) text(item, field.key)
        } else if (['int', 'int32', 'uint32', 'float64'].includes(parser)) {
          if (typeof field.default !== 'number' || !Number.isFinite(field.default))
            throw new Error(`${field.key}: invalid numeric default`)
          if (parser !== 'float64' && !Number.isSafeInteger(field.default))
            throw new Error(`${field.key}: expected integer default`)
          if (
            (parser === 'int32' && field.default > 2147483647) ||
            (parser === 'uint32' && field.default > 4294967295)
          )
            throw new Error(`${field.key}: default overflows`)
        } else if (typeof field.default !== (parser === 'bool' ? 'boolean' : 'string'))
          throw new Error(`${field.key}: invalid default type`)
      }
      if (field.parser === 'FloatRange') {
        if (
          typeof field.min !== 'number' ||
          typeof field.max !== 'number' ||
          !Number.isFinite(field.min) ||
          !Number.isFinite(field.max)
        )
          throw new Error(`${field.key}: invalid range`)
      } else if (field.min !== undefined || field.max !== undefined)
        throw new Error(`${field.key}: range requires FloatRange`)
      fields.set(field.key, field)
    }
    for (const field of fields.values()) {
      conditions(field.requiredWhen, fields, field.key)
      if (
        field.requiredWhen &&
        !['string', 'Secret', '[]string'].includes(parsers[field.parser] ?? '')
      )
        throw new Error(`${field.key}: requiredWhen needs a string, secret, or list`)
      if (
        field.atMost &&
        (parsers[field.parser] !== 'int' ||
          parsers[fields.get(field.atMost)?.parser ?? ''] !== 'int')
      )
        throw new Error(`${field.key}: unknown or incompatible upper bound ${field.atMost}`)
    }
  }
  const schema = input as Configuration
  const byName = new Map(schema.sections.map((section) => [section.name, section]))
  const walk = (section: Section, ancestors: Set<string>): string[] => {
    if (ancestors.has(section.name)) throw new Error(`cyclic section ${section.name}`)
    const visited = new Set([...ancestors, section.name])
    const keys = section.fields.map((field) => field.key)
    for (const name of section.includes ?? []) {
      const included = byName.get(name)
      if (!included) throw new Error(`unknown included section ${name}`)
      keys.push(...walk(included, visited))
    }
    if (new Set(keys).size !== keys.length)
      throw new Error(`duplicate included key in ${section.name}`)
    return keys
  }
  for (const section of schema.sections) walk(section, new Set())
  return schema
}
function conditionText(items: Condition[]): string {
  return items
    .map((item) => (item.notEmpty ? `${item.key} != ""` : `${item.key}=${item.equals}`))
    .join(' && ')
}
function conditionCode(items: Condition[]): string {
  return items
    .map(
      (item) => `values.${item.key} ${item.notEmpty ? '!= ""' : `== ${quote(item.equals ?? '')}`}`,
    )
    .join(' && ')
}
function fallback(field: Field): string {
  if (field.defaultFrom) return `values.${field.defaultFrom}`
  if (field.parser === 'PositiveDuration')
    return `mustConfigDuration(${quote(String(field.default))})`
  if (Array.isArray(field.default)) return field.default.length ? goList(field.default) : 'nil'
  return JSON.stringify(field.default)
}
function parserCall(field: Field, defaultValue = fallback(field)): string {
  const args = [quote(field.key)]
  if (
    !['Secret', 'RequiredSecret', 'OptionalEnum', 'OptionalEnumFold', 'RequiredEnumFold'].includes(
      field.parser,
    )
  )
    args.push(defaultValue)
  if (field.allowedFrom) args.push('registry...')
  else if (field.allowed) args.push(...field.allowed.map(quote))
  if (field.parser === 'FloatRange') args.push(String(field.min), String(field.max))
  return `l.${field.parser}(${args.join(', ')})`
}
export function renderConfiguration(schema: Configuration, priorities?: Priorities): string {
  const imports = new Set<string>()
  if (priorities)
    imports.add('httpsupport "github.com/ambi/idmagic/idmagic/shared/http/support_http"')
  if (
    schema.sections.some((section) =>
      section.fields.some((field) => field.parser === 'PositiveDuration'),
    )
  )
    imports.add('"time"')
  const groups = [
    [...imports]
      .filter((item) => item.startsWith('"'))
      .sort()
      .join('\n'),
    [...imports]
      .filter((item) => !item.startsWith('"'))
      .sort()
      .join('\n'),
  ].filter(Boolean)
  const out = ['package bootstrap', ...(imports.size ? [`import (${groups.join('\n\n')})`] : [])]
  for (const section of schema.sections) {
    const parameter = section.name === 'Features' ? ', registry []string' : ''
    out.push(`type declared${section.name}Values struct {`)
    for (const field of section.fields) out.push(`${field.key} ${parsers[field.parser]}`)
    out.push(
      '}',
      '',
      `func loadDeclared${section.name}(l *ConfigLoader${parameter}) declared${section.name}Values {`,
      `var values declared${section.name}Values`,
    )
    for (const field of section.fields) {
      out.push(`values.${field.key} = ${parserCall(field)}`)
      if (field.constraint) out.push(`l.constrain(${quote(field.key)}, ${quote(field.constraint)})`)
    }
    for (const field of section.fields) {
      if (field.requiredWhen) {
        const type = parsers[field.parser]
        const present =
          type === 'Secret'
            ? `!values.${field.key}.Empty()`
            : type === '[]string'
              ? `len(values.${field.key}) > 0`
              : `values.${field.key} != ""`
        out.push(
          `l.RequiredWhen(${quote(field.key)}, ${quote(conditionText(field.requiredWhen))})`,
          `if ${conditionCode(field.requiredWhen)} { l.Require(${quote(field.key)}, ${present}, ${quote(`is required when ${conditionText(field.requiredWhen)}`)}) }`,
        )
      }
      if (field.atMost)
        out.push(
          `l.Require(${quote(field.key)}, values.${field.key} <= values.${field.atMost}, ${quote(`must not exceed ${field.atMost}`)})`,
        )
    }
    out.push('return values', '}', '')
    const registryParameter = section.fields.some((field) => field.allowedFrom)
      ? 'registry []string'
      : ''
    out.push(
      `func declared${section.name}Fields(${registryParameter}) []ConfigField {`,
      'fields := []ConfigField{',
    )
    const fields = new Map(section.fields.map((field) => [field.key, field]))
    const defaultValue = (field: Field): string =>
      field.defaultFrom ? defaultValue(fields.get(field.defaultFrom)!) : fallback(field)
    for (const field of section.fields) {
      out.push(
        `mustDescribeConfigField(func(l *ConfigLoader) {`,
        parserCall(field, defaultValue(field)),
      )
      if (field.constraint) out.push(`l.constrain(${quote(field.key)}, ${quote(field.constraint)})`)
      if (field.requiredWhen)
        out.push(`l.RequiredWhen(${quote(field.key)}, ${quote(conditionText(field.requiredWhen))})`)
      out.push(
        `}, ${quote(field.parser === 'RequiredEnumFold' ? field.allowed![0]! : field.parser === 'RequiredSecret' ? 'described' : '')}),`,
      )
    }
    out.push('}')
    for (const [index, field] of section.fields.entries()) {
      if (field.defaultFrom)
        out.push(`fields[${index}].Default = ${quote(`参照: ${field.defaultFrom}`)}`)
    }
    out.push('return fields', '}', '')
  }
  out.push('func declaredConfigDescriptions() map[string]string { return map[string]string{')
  const descriptions = new Map(
    schema.sections.flatMap((section) =>
      section.fields.map((field) => [field.key, field.description] as const),
    ),
  )
  for (const [key, description] of descriptions) out.push(`${quote(key)}: ${quote(description)},`)
  out.push(
    '} }',
    '',
    'func declaredConfigReferenceSections() []configReferenceSection {',
    'registry := make([]string, 0)',
    'for _, feature := range ProductFeatureRegistry() { registry = append(registry, string(feature.ID)) }',
    'return []configReferenceSection{',
  )
  const byName = new Map(schema.sections.map((section) => [section.name, section]))
  const referenceFields = (section: Section): string => {
    const registryArgument = section.fields.some((field) => field.allowedFrom) ? 'registry' : ''
    let fields = `declared${section.name}Fields(${registryArgument})`
    for (const name of section.includes ?? []) {
      fields = `append(${fields}, ${referenceFields(byName.get(name)!)}...)`
    }
    return fields
  }
  for (const section of schema.sections.filter((item) => item.title)) {
    const fields = referenceFields(section)
    out.push(
      `{Title: ${quote(section.title ?? '')}, Processes: ${quote(section.processes ?? '')}, Summary: ${quote(section.summary ?? '')}, Fields: ${fields}},`,
    )
  }
  out.push('}', '}', '')
  if (priorities) {
    const budgetFields: Record<string, string> = {
      management_bulk: 'ManagementBulkLimit',
      management: 'ManagementLimit',
      interactive_auth: 'MaxConcurrent',
    }
    out.push(
      'func loadDeclaredAdmissionBudget(values declaredAPIValues) httpsupport.AdmissionBudget {',
      'return httpsupport.AdmissionBudget{',
      `Enabled: values.${priorities.enabledKey},`,
    )
    for (const item of priorities.classes) {
      if (item.limitKey) out.push(`${budgetFields[item.name]}: values.${item.limitKey},`)
    }
    out.push('}', '}')
  }
  return `${out.join('\n')}\n`
}
export function parsePriorities(input: unknown, configuration: Configuration): Priorities {
  object(input, ['version', 'enabledKey', 'classes', 'rules'], 'priorities')
  if (input.version !== 1) throw new Error('unsupported priority version')
  array(input.classes, 'classes')
  array(input.rules, 'rules')
  if (!input.classes.length || !input.rules.length)
    throw new Error('classes and rules must not be empty')
  const fields = new Map(
    configuration.sections
      .find((section) => section.name === 'API')
      ?.fields.map((field) => [field.key, field]),
  )
  text(input.enabledKey, 'enabledKey')
  if (fields.get(input.enabledKey)?.parser !== 'Bool')
    throw new Error(`unknown or nonboolean enabled key ${input.enabledKey}`)
  const names = new Set<string>()
  for (const item of input.classes) {
    object(item, ['name', 'stage', 'limitKey', 'behavior'], 'class')
    text(item.name, 'class.name')
    text(item.stage, item.name)
    text(item.behavior, item.name)
    if (
      !['management_bulk', 'management', 'interactive_auth', 'infrastructure'].includes(
        item.name,
      ) ||
      names.has(item.name)
    )
      throw new Error(`unknown or duplicate priority class ${item.name}`)
    names.add(item.name)
    if (item.name === 'infrastructure') {
      if (item.limitKey !== '' || item.stage !== '—')
        throw new Error('infrastructure must not have a limit')
    } else if (
      typeof item.limitKey !== 'string' ||
      fields.get(item.limitKey)?.parser !== 'PositiveInt'
    )
      throw new Error(`${item.name}: unknown or nonpositive-integer limit key ${item.limitKey}`)
  }
  if (names.size !== 4) throw new Error('all priority classes must be declared')
  const priorities = input as Priorities
  const limits = new Map(priorities.classes.map((item) => [item.name, item.limitKey]))
  for (const [lower, upper] of [
    ['management_bulk', 'management'],
    ['management', 'interactive_auth'],
  ]) {
    const key = limits.get(lower ?? '') ?? ''
    if (fields.get(key)?.atMost !== limits.get(upper ?? ''))
      throw new Error(`${key}: priority limit must not exceed ${limits.get(upper ?? '')}`)
  }
  const paths = new Set<string>()
  for (const rule of input.rules) {
    object(rule, ['path', 'exact', 'class'], 'rule')
    text(rule.path, 'rule.path')
    text(rule.class, rule.path)
    if (
      !rule.path.startsWith('/') ||
      rule.path.includes('//') ||
      (rule.path !== '/' && rule.path.endsWith('/')) ||
      paths.has(rule.path)
    )
      throw new Error(`duplicate or invalid rule path ${rule.path}`)
    if (!names.has(rule.class) || (rule.exact !== undefined && typeof rule.exact !== 'boolean'))
      throw new Error(`invalid rule ${rule.path}`)
    paths.add(rule.path)
  }
  return input as Priorities
}
export function renderPriorities(schema: Priorities): string {
  const out = [
    'package server_http',
    'import support "github.com/ambi/idmagic/idmagic/shared/http/support_http"',
    'var declaredRouteClassRules = []routeClassRule{',
  ]
  for (const rule of schema.rules)
    out.push(
      `{path: ${quote(rule.path)}, exact: ${rule.exact === true}, class: support.PriorityClass(${quote(rule.class)})},`,
    )
  out.push(
    '}',
    '',
    'var declaredReferenceClasses = []struct { class support.PriorityClass; stage string; limitKey string; behavior string }{',
  )
  for (const item of schema.classes)
    out.push(
      `{class: support.PriorityClass(${quote(item.name)}), stage: ${quote(item.stage)}, limitKey: ${quote(item.limitKey ? `\`${item.limitKey}\`` : '—')}, behavior: ${quote(item.behavior)}},`,
    )
  out.push('}')
  return `${out.join('\n')}\n`
}
