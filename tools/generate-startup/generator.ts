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
  validator?: string
  validateWhen?: Condition[]
  constraint?: string
  atMost?: string
  zeroDefaultBy?: { key: string; values: Record<string, number> }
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

const parsers: Record<string, { type: string; label: string; constraint?: string }> = {
  String: { type: 'string', label: 'string' },
  URL: { type: 'string', label: 'url' },
  Secret: { type: 'Secret', label: 'secret' },
  Bool: { type: 'bool', label: 'boolean' },
  PositiveInt: { type: 'int', label: 'integer', constraint: '> 0' },
  NonNegativeInt: { type: 'int', label: 'integer', constraint: '>= 0' },
  NonNegativeInt32: { type: 'int32', label: 'integer', constraint: '>= 0' },
  NonNegativeUint32: { type: 'uint32', label: 'integer', constraint: '>= 0' },
  FloatRange: { type: 'float64', label: 'number' },
  PositiveDuration: { type: 'time.Duration', label: 'duration', constraint: '> 0' },
  Enum: { type: 'string', label: 'enum' },
  EnumFold: { type: 'string', label: 'enum' },
  OptionalEnum: { type: 'string', label: 'enum' },
  OptionalEnumFold: { type: 'string', label: 'enum' },
  RequiredEnumFold: { type: 'string', label: 'enum' },
  StringList: { type: '[]string', label: 'list' },
  EnumList: { type: '[]string', label: 'enum list' },
}
const validators: Record<string, string> = {
  openbaoKeyPrefix: 'string',
  locale: 'string',
  trustedProxies: '[]string',
  entraRealmDiscovery: 'string',
}
const validatorResults: Record<string, string> = {
  trustedProxies: '[]netip.Prefix',
  entraRealmDiscovery: 'wsfedports.EntraRealmDiscovery',
}
const validatorFunctions: Record<string, string> = {
  trustedProxies: 'loadTrustedProxies',
  entraRealmDiscovery: 'loadEntraRealmDiscovery',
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
function seconds(value: unknown): number {
  if (typeof value !== 'string') throw new Error('duration default must be a string')
  const match = /^(\d+)(s|m|h)$/.exec(value)
  if (!match) throw new Error(`unsupported duration default ${value}; use integer s, m, or h`)
  const count = Number(match[1]) * ({ s: 1, m: 60, h: 3600 }[match[2] ?? ''] ?? 0)
  if (!Number.isSafeInteger(count) || count <= 0)
    throw new Error(`invalid duration default ${value}`)
  return count
}
function durationText(value: string): string {
  const count = seconds(value)
  const hours = Math.floor(count / 3600)
  const minutes = Math.floor((count % 3600) / 60)
  return `${hours ? `${hours}h` : ''}${hours || minutes ? `${minutes}m` : ''}${count % 60}s`
}
function conditions(value: unknown, fields: Map<string, Field>, where: string) {
  if (value === undefined) return
  array(value, where)
  if (!value.length) throw new Error(`${where}: empty condition`)
  for (const item of value) {
    object(item, ['key', 'equals', 'notEmpty'], where)
    text(item.key, where)
    const target = fields.get(item.key)
    if (
      !target ||
      parsers[target.parser]?.type !== 'string' ||
      (target.validator && validatorResults[target.validator])
    )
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
          'validator',
          'validateWhen',
          'constraint',
          'atMost',
          'zeroDefaultBy',
        ],
        section.name,
      )
      text(raw.key, section.name)
      text(raw.parser, raw.key)
      text(raw.description, raw.key)
      for (const property of ['defaultFrom', 'validator', 'constraint', 'atMost']) {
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
      if (
        field.parser === 'Secret' &&
        (field.default !== undefined || field.defaultFrom || field.validator)
      )
        throw new Error(`${field.key}: secrets must not declare defaults or value validators`)
      if (
        ['OptionalEnum', 'OptionalEnumFold', 'RequiredEnumFold'].includes(field.parser) &&
        (field.default !== undefined || field.defaultFrom !== undefined)
      ) {
        throw new Error(`${field.key}: this parser has no default`)
      }
      if (field.defaultFrom) {
        const dependency = fields.get(field.defaultFrom)
        if (
          field.default !== undefined ||
          !dependency ||
          dependency.parser !== field.parser ||
          dependency.zeroDefaultBy ||
          (dependency.validator && validatorResults[dependency.validator])
        )
          throw new Error(`${field.key}: invalid defaultFrom ${field.defaultFrom}`)
      } else if (
        !['Secret', 'OptionalEnum', 'OptionalEnumFold', 'RequiredEnumFold'].includes(field.parser)
      ) {
        if (parser.type === 'time.Duration') seconds(field.default)
        else if (parser.type === '[]string') {
          array(field.default, field.key)
          for (const item of field.default) text(item, field.key)
        } else if (['int', 'int32', 'uint32', 'float64'].includes(parser.type)) {
          if (typeof field.default !== 'number' || !Number.isFinite(field.default))
            throw new Error(`${field.key}: invalid numeric default`)
          if (parser.type !== 'float64' && !Number.isSafeInteger(field.default))
            throw new Error(`${field.key}: expected integer default`)
          if (
            (field.parser === 'PositiveInt' && field.default <= 0) ||
            (field.parser.startsWith('NonNegative') && field.default < 0)
          )
            throw new Error(`${field.key}: default outside range`)
          if (
            (parser.type === 'int32' && field.default > 2147483647) ||
            (parser.type === 'uint32' && field.default > 4294967295)
          )
            throw new Error(`${field.key}: default overflows`)
        } else if (typeof field.default !== (parser.type === 'bool' ? 'boolean' : 'string'))
          throw new Error(`${field.key}: invalid default type`)
      }
      if (field.allowed && field.default !== undefined) {
        for (const value of Array.isArray(field.default) ? field.default : [field.default]) {
          if (typeof value !== 'string' || !field.allowed.includes(value))
            throw new Error(`${field.key}: default not in allowed values`)
        }
      }
      if (field.parser === 'FloatRange') {
        if (
          typeof field.min !== 'number' ||
          typeof field.max !== 'number' ||
          !Number.isFinite(field.min) ||
          !Number.isFinite(field.max) ||
          field.min > field.max ||
          Number(field.default) < field.min ||
          Number(field.default) > field.max
        )
          throw new Error(`${field.key}: invalid range`)
      } else if (field.min !== undefined || field.max !== undefined)
        throw new Error(`${field.key}: range requires FloatRange`)
      if (field.validator && validators[field.validator] !== parser.type)
        throw new Error(`${field.key}: unknown or incompatible validator ${field.validator}`)
      if (field.validateWhen && !field.validator)
        throw new Error(`${field.key}: validateWhen requires validator`)
      fields.set(field.key, field)
    }
    for (const field of fields.values()) {
      conditions(field.requiredWhen, fields, field.key)
      conditions(field.validateWhen, fields, field.key)
      if (
        field.requiredWhen &&
        !['string', 'Secret', '[]string'].includes(parsers[field.parser]?.type ?? '')
      )
        throw new Error(`${field.key}: requiredWhen needs a string, secret, or list`)
      if (
        field.atMost &&
        (parsers[field.parser]?.type !== 'int' ||
          parsers[fields.get(field.atMost)?.parser ?? '']?.type !== 'int')
      )
        throw new Error(`${field.key}: unknown or incompatible upper bound ${field.atMost}`)
      if (field.zeroDefaultBy) {
        object(field.zeroDefaultBy, ['key', 'values'], field.key)
        const selector = fields.get(field.zeroDefaultBy.key)
        if (
          field.parser !== 'NonNegativeInt' ||
          !selector?.allowed ||
          typeof field.zeroDefaultBy.values !== 'object'
        )
          throw new Error(`${field.key}: invalid zeroDefaultBy`)
        const entries = Object.entries(field.zeroDefaultBy.values)
        if (
          entries.length !== selector.allowed.length ||
          entries.some(
            ([key, value]) =>
              !selector.allowed?.includes(key) || !Number.isSafeInteger(value) || value <= 0,
          )
        )
          throw new Error(`${field.key}: incomplete zeroDefaultBy`)
      }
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
  if (field.parser === 'PositiveDuration') return `${seconds(field.default)} * time.Second`
  if (Array.isArray(field.default)) return field.default.length ? goList(field.default) : 'nil'
  return JSON.stringify(field.default)
}
function fieldDefault(field: Field): string {
  if (field.defaultFrom) return `参照: ${field.defaultFrom}`
  if (field.default === undefined) return ''
  if (Array.isArray(field.default)) return field.default.join(',')
  if (field.parser === 'PositiveDuration') return durationText(String(field.default))
  return String(field.default)
}
function metadata(field: Field): string {
  const parser = parsers[field.parser]
  const constraint =
    field.constraint ??
    (field.parser === 'FloatRange' ? `${field.min}..${field.max}` : (parser?.constraint ?? ''))
  const allowed = field.allowedFrom
    ? 'registry'
    : goList(field.allowed ?? (field.parser === 'Bool' ? ['true', 'false'] : []))
  return `{Key: ${quote(field.key)}, Type: ${quote(parser?.label ?? '')}, Default: ${quote(fieldDefault(field))}, Constraint: ${quote(constraint)}, Allowed: ${allowed}, Required: ${field.parser === 'RequiredEnumFold'}, RequiredWhen: ${quote(field.requiredWhen ? conditionText(field.requiredWhen) : '')}, Secret: ${field.parser === 'Secret'}}`
}
export function renderConfiguration(schema: Configuration, priorities?: Priorities): string {
  const imports = new Set<string>()
  if (priorities)
    imports.add('httpsupport "github.com/ambi/idmagic/backend/shared/http/support_http"')
  for (const field of schema.sections.flatMap((section) => section.fields)) {
    if (field.parser === 'PositiveDuration') imports.add('"time"')
    if (field.validator === 'trustedProxies') imports.add('"net/netip"')
    if (field.validator === 'entraRealmDiscovery')
      imports.add('wsfedports "github.com/ambi/idmagic/backend/wsfederation/ports"')
  }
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
    for (const field of section.fields)
      out.push(
        `${field.key} ${(field.validator && validatorResults[field.validator]) || parsers[field.parser]?.type}`,
      )
    out.push(
      '}',
      '',
      `func loadDeclared${section.name}(l *ConfigLoader${parameter}) declared${section.name}Values {`,
      `var values declared${section.name}Values`,
    )
    for (const field of section.fields) {
      const args = [quote(field.key)]
      if (
        !['Secret', 'OptionalEnum', 'OptionalEnumFold', 'RequiredEnumFold'].includes(field.parser)
      )
        args.push(fallback(field))
      if (field.allowedFrom) args.push('registry...')
      else if (field.allowed) args.push(...field.allowed.map(quote))
      if (field.parser === 'FloatRange') args.push(String(field.min), String(field.max))
      const destination =
        field.validator && validatorResults[field.validator]
          ? `raw${field.key} :=`
          : `values.${field.key} =`
      out.push(`${destination} l.${field.parser}(${args.join(', ')})`)
      if (field.constraint) out.push(`l.constrain(${quote(field.key)}, ${quote(field.constraint)})`)
    }
    for (const field of section.fields) {
      if (field.requiredWhen) {
        const type = parsers[field.parser]?.type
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
      if (field.validator) {
        if (field.validateWhen) out.push(`if ${conditionCode(field.validateWhen)} {`)
        const convert = validatorResults[field.validator] !== undefined
        const functionName =
          validatorFunctions[field.validator] ??
          `validateDeclared${field.validator[0]?.toUpperCase()}${field.validator.slice(1)}`
        out.push(
          `${convert ? `values.${field.key} = ` : ''}${functionName}(l, ${quote(field.key)}, ${convert ? `raw${field.key}` : `values.${field.key}`})`,
        )
        if (field.validateWhen) out.push('}')
      }
      if (field.atMost)
        out.push(
          `l.Require(${quote(field.key)}, values.${field.key} <= values.${field.atMost}, ${quote(`must not exceed ${field.atMost}`)})`,
        )
      if (field.zeroDefaultBy) {
        out.push(`if values.${field.key} == 0 { switch values.${field.zeroDefaultBy.key} {`)
        for (const [key, value] of Object.entries(field.zeroDefaultBy.values))
          out.push(`case ${quote(key)}: values.${field.key} = ${value}`)
        out.push('} }')
      }
    }
    out.push('return values', '}', '')
    const registryParameter = section.fields.some((field) => field.allowedFrom)
      ? 'registry []string'
      : ''
    out.push(
      `func declared${section.name}Fields(${registryParameter}) []ConfigField { return []ConfigField{`,
    )
    for (const field of section.fields) out.push(`${metadata(field)},`)
    out.push('} }', '')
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
    'import support "github.com/ambi/idmagic/backend/shared/http/support_http"',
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
