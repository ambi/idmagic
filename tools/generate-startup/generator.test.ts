import { describe, expect, test } from 'bun:test'
import {
  parseConfiguration,
  parsePriorities,
  renderConfiguration,
  renderPriorities,
} from './generator.ts'

const configurationInput = Bun.YAML.parse(`
version: 1
sections:
  - name: API
    fields:
      - {key: ADDR, parser: String, default: ':8080', description: 待ち受け。}
      - {key: ADMISSION_CONTROL_ENABLED, parser: Bool, default: true, description: 有効化。}
      - {key: ADMISSION_MAX_CONCURRENT_REQUESTS, parser: PositiveInt, default: 256, description: 全体。}
      - {key: ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS, parser: PositiveInt, default: 192, atMost: ADMISSION_MAX_CONCURRENT_REQUESTS, description: 管理。}
      - {key: ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS, parser: PositiveInt, default: 128, atMost: ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS, description: 一括処理。}
  - name: Seed
    fields:
      - {key: SEED_ENVIRONMENT, parser: OptionalEnum, allowed: [development, production], description: 環境。}
      - {key: SEED_PROFILE, parser: OptionalEnum, allowed: [bootstrap, demo], description: プロファイル。}
      - {key: SEED_FIRST_PARTY_REDIRECT_URIS, parser: StringList, default: [], requiredWhen: [{key: SEED_ENVIRONMENT, equals: production}, {key: SEED_PROFILE, equals: bootstrap}], description: リダイレクト URI。}
`)
const prioritiesInput = Bun.YAML.parse(`
version: 1
enabledKey: ADMISSION_CONTROL_ENABLED
classes:
  - {name: management_bulk, stage: '3', limitKey: ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS, behavior: 最初。}
  - {name: management, stage: '4', limitKey: ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS, behavior: 次。}
  - {name: interactive_auth, stage: '5', limitKey: ADMISSION_MAX_CONCURRENT_REQUESTS, behavior: 最後。}
  - {name: infrastructure, stage: '—', limitKey: '', behavior: 拒否しない。}
rules:
  - {path: /health, exact: true, class: infrastructure}
  - {path: /api/admin/v1/audit-events, exact: true, class: management_bulk}
  - {path: /api/admin/v1, class: management}
`)
const configuration = parseConfiguration(configurationInput)

function probe() {
  return {
    version: 1,
    sections: [
      {
        name: 'Probe',
        title: '試験',
        processes: 'probe',
        summary: '試験用。',
        fields: [
          {
            key: 'MODE',
            parser: 'Enum',
            default: 'local',
            allowed: ['local', 'remote'],
            description: '方式。',
          },
          {
            key: 'ENDPOINT',
            parser: 'URL',
            default: '',
            requiredWhen: [{ key: 'MODE', equals: 'remote' }],
            description: '接続先。',
          },
        ],
      },
    ],
  }
}

describe('起動時設定の宣言', () => {
  test('同じ条件を検証と文書へ導く', () => {
    const source = renderConfiguration(parseConfiguration(probe()))
    expect(source).toContain('if values.MODE == "remote"')
    expect(source).toContain('values.ENDPOINT != ""')
    expect(source.split('l.RequiredWhen("ENDPOINT", "MODE=remote")').length - 1).toBe(2)
    expect(source).toContain('Fields: declaredProbeFields()')
  })
  test('宣言の変更が型付きの読み込みと表示へ反映される', () => {
    const input = probe()
    input.sections[0]!.fields[0]!.default = 'remote'
    const source = renderConfiguration(parseConfiguration(input))
    expect(source.split('l.Enum("MODE", "remote", "local", "remote")').length - 1).toBe(2)
    expect(source).toContain('mustDescribeConfigField(func(l *ConfigLoader)')
  })
  test('未知のキーと列挙値を条件から参照できない', () => {
    for (const condition of [
      { key: 'GONE', equals: 'remote' },
      { key: 'MODE', equals: 'invalid' },
    ]) {
      const input = probe()
      input.sections[0]!.fields[1]!.requiredWhen = [condition]
      expect(() => parseConfiguration(input)).toThrow()
    }
  })
  test('欠落した説明、未知の型、未知の属性を拒否する', () => {
    for (const patch of [{ description: '' }, { parser: 'Typo' }, { defualt: 'remote' }]) {
      const input = probe()
      Object.assign(input.sections[0]!.fields[0]!, patch)
      expect(() => parseConfiguration(input)).toThrow()
    }
  })
  test('シークレットのデフォルトを拒否する', () => {
    const input = probe()
    Object.assign(input.sections[0]!.fields[0]!, { parser: 'Secret' })
    expect(() => parseConfiguration(input)).toThrow()
  })
  test('重複したキーと参照の循環を拒否する', () => {
    const input = probe()
    input.sections[0]!.fields.push(input.sections[0]!.fields[0]!)
    expect(() => parseConfiguration(input)).toThrow('duplicate')
    expect(() =>
      parseConfiguration({
        version: 1,
        sections: [{ ...probe().sections[0], includes: ['Probe'] }],
      }),
    ).toThrow('cyclic')
  })
  test('存在しないデフォルトの参照を拒否する', () => {
    const input = probe()
    Object.assign(input.sections[0]!.fields[1]!, { defaultFrom: 'MISSING' })
    expect(() => parseConfiguration(input)).toThrow('defaultFrom')
  })
  test('デフォルトを使わないパーサーへのデフォルト指定を拒否する', () => {
    const input = probe()
    input.sections[0]!.fields[0]!.parser = 'OptionalEnum'
    expect(() => parseConfiguration(input)).toThrow('no default')
  })
  test('Go の型に収まらないデフォルトを拒否する', () => {
    for (const field of [
      { parser: 'Bool', default: 'false' },
      { parser: 'PositiveInt', default: 'zero' },
      { parser: 'NonNegativeInt32', default: 2147483648 },
      { parser: 'PositiveDuration', default: 1 },
    ]) {
      expect(() =>
        parseConfiguration({
          version: 1,
          sections: [{ name: 'Probe', fields: [{ key: 'VALUE', description: '値。', ...field }] }],
        }),
      ).toThrow()
    }
  })
  test('本番のシードの必須条件は論理積で検証する', () => {
    const source = renderConfiguration(configuration)
    expect(source).toContain(
      'values.SEED_ENVIRONMENT == "production" && values.SEED_PROFILE == "bootstrap"',
    )
    expect(source).toContain('len(values.SEED_FIRST_PARTY_REDIRECT_URIS) > 0')
  })
})

describe('経路の宣言', () => {
  test('規則の順序とクラスの情報を共通の宣言から生成する', () => {
    const source = renderPriorities(parsePriorities(prioritiesInput, configuration))
    expect(source.indexOf('path: "/api/admin/v1/audit-events"')).toBeLessThan(
      source.indexOf('path: "/api/admin/v1"'),
    )
    expect(source).toContain('path: "/health", exact: true')
    expect(source).toContain('ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS')
  })
  test('上限キーの変更が実際の予算と参照文書の両方へ反映される', () => {
    const changed = structuredClone(configuration)
    changed.sections
      .find((section) => section.name === 'API')!
      .fields.find(
        (field) => field.key === 'ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS',
      )!.key = 'BULK_LIMIT'
    const input = structuredClone(parsePriorities(prioritiesInput, configuration))
    input.classes.find((item) => item.name === 'management_bulk')!.limitKey = 'BULK_LIMIT'
    const parsed = parseConfiguration(changed)
    const priorities = parsePriorities(input, parsed)
    expect(renderConfiguration(parsed, priorities)).toContain(
      'ManagementBulkLimit: values.BULK_LIMIT',
    )
    expect(renderPriorities(priorities)).toContain('BULK_LIMIT')
  })
  test('設定の順序制約と異なる上限の割り当てを拒否する', () => {
    const input = structuredClone(parsePriorities(prioritiesInput, configuration))
    input.classes.find((item) => item.name === 'management_bulk')!.limitKey =
      'ADMISSION_MAX_CONCURRENT_REQUESTS'
    expect(() => parsePriorities(input, configuration)).toThrow('must not exceed')
  })
  test('真偽値以外の設定を有効化キーにできない', () => {
    const input = structuredClone(parsePriorities(prioritiesInput, configuration))
    input.enabledKey = 'ADDR'
    expect(() => parsePriorities(input, configuration)).toThrow('enabled key')
  })
  test('存在しない設定キーを上限にできない', () => {
    const input = structuredClone(parsePriorities(prioritiesInput, configuration))
    input.classes[0]!.limitKey = 'GONE'
    expect(() => parsePriorities(input, configuration)).toThrow('limit key')
  })
  test('正の整数以外の設定を上限にできない', () => {
    const input = structuredClone(parsePriorities(prioritiesInput, configuration))
    input.classes[0]!.limitKey = 'ADDR'
    expect(() => parsePriorities(input, configuration)).toThrow('limit key')
  })
  test('未知のクラスと重複した規則を拒否する', () => {
    const input = structuredClone(parsePriorities(prioritiesInput, configuration))
    input.rules[0]!.class = 'typo'
    expect(() => parsePriorities(input, configuration)).toThrow('invalid rule')
    input.rules[0]!.class = 'infrastructure'
    input.rules.push(input.rules[0]!)
    expect(() => parsePriorities(input, configuration)).toThrow('duplicate')
  })
})
