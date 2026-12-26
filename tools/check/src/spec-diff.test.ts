import { describe, expect, it } from 'bun:test'
import {
  type Snapshot,
  diffSpecifications,
  formatSpecificationDiff,
  isSpecificationSource,
} from './spec-diff.ts'

const SCENARIOS = 'docs/modules/scenarios.feature.md'
const FEATURE = 'docs/modules/demo/features/task.md'

/** システムの例に置く規則と、機能仕様の `## 状態遷移` の節に置く状態機械。 */
const document = (scenarios: string, transitions = ''): [string, string] => [
  `# Feature: Demo Scenarios\n\n${scenarios}\n`,
  ['# Task', '', '## 状態遷移', '', transitions, ''].join('\n'),
]

const machine = (effect: string): string =>
  [
    '### Lifecycle',
    '',
    '| From | Event | Guard | To | Effects |',
    '|---|---|---|---|---|',
    `| Ready | Run | — | Done | ${effect} |`,
  ].join('\n')

const scenario = (id: string, result: string): string =>
  [
    `## Rule: ${id} A request`,
    '',
    `### Example: ${id.replace('REQ-', 'EX-')}-01 request succeeds`,
    '',
    '- When the request is submitted',
    `- Then ${result}`,
  ].join('\n')

const gherkinScenario = (id: string, result: string): string =>
  [
    '# Feature: Demo Scenarios',
    '',
    `## Rule: ${id} A request`,
    '',
    `### Example: ${id.replace('REQ-', 'EX-')}-01 request succeeds`,
    '',
    '- When the request is submitted',
    `- Then ${result}`,
  ].join('\n')

const snapshot = (
  [scenarios, feature]: [string, string],
  tsp = 'op StartTask(): void;',
): Snapshot =>
  new Map([
    [SCENARIOS, scenarios],
    [FEATURE, feature],
    ['spec/idmagic/modules/demo/main.tsp', tsp],
  ])

describe('diffSpecifications', () => {
  it('DocString の本文だけの変更を検出する', () => {
    const document = (content: string): Snapshot =>
      new Map([
        [
          SCENARIOS,
          `${gherkinScenario('REQ-DEMO-001', '次の本文になる')}\n\n  \`\`\`json\n  ${content}\n  \`\`\`\n`,
        ],
      ])
    expect(
      diffSpecifications(document('{"name":"before"}'), document('{"name":"after"}'))
        .changedScenarios,
    ).toEqual(['REQ-DEMO-001'])
    expect(
      diffSpecifications(document('{"name":"before"}'), document('{"name":"before"}'))
        .changedScenarios,
    ).toEqual([])
  })

  it('同じ手順の集合でも操作順の変更を検出する', () => {
    const document = (actions: string): Snapshot =>
      new Map([
        [
          SCENARIOS,
          gherkinScenario('REQ-DEMO-001', '結果を返す').replace(
            '- When the request is submitted',
            actions,
          ),
        ],
      ])
    expect(
      diffSpecifications(
        document('- When 最初の操作を実行する\n- And 次の操作を実行する'),
        document('- When 次の操作を実行する\n- And 最初の操作を実行する'),
      ).changedScenarios,
    ).toEqual(['REQ-DEMO-001'])
  })

  it('決定表の値だけの変更を検出し、列の掲載順は比較しない', () => {
    const path = SCENARIOS
    const document = (columns: string[], values: string[]): Snapshot =>
      new Map([
        [
          path,
          [
            '# Feature: Demo',
            '',
            '## Rule: REQ-DEMO-001 条件から結果を決める',
            '',
            '### Scenario Outline: 条件ごとの結果',
            '',
            '- Given 条件は <condition> である',
            '- When 利用者が要求を送る',
            '- Then 結果は <outcome> である',
            '',
            '#### Examples: Decision table (Unique)',
            '',
            `  | ${columns.join(' | ')} |`,
            `  | ${columns.map(() => '---').join(' | ')} |`,
            `  | ${values.join(' | ')} |`,
          ].join('\n'),
        ],
      ])
    const before = document(
      ['example_id', 'condition', 'outcome'],
      ['EX-DEMO-001-01', 'allowed', 'success'],
    )
    expect(
      diffSpecifications(
        before,
        document(['example_id', 'condition', 'outcome'], ['EX-DEMO-001-01', 'allowed', 'refusal']),
      ).changedScenarios,
    ).toEqual(['REQ-DEMO-001'])
    expect(
      diffSpecifications(
        before,
        document(['outcome', 'example_id', 'condition'], ['success', 'EX-DEMO-001-01', 'allowed']),
      ).changedScenarios,
    ).toEqual([])
  })

  it('共通の前提を Background に、値だけ異なる例を Outline にまとめても差分にしない', () => {
    const document = (body: string[]): Snapshot =>
      new Map([
        [
          SCENARIOS,
          ['# Feature: Demo', '', '## Rule: REQ-DEMO-001 条件から結果を決める', '', ...body].join(
            '\n',
          ),
        ],
      ])
    const separate = document([
      '### Example: EX-DEMO-001-01 許可される',
      '',
      '- Given 利用者は管理者である',
      '- When 利用者が allowed の要求を送る',
      '- Then 結果は success である',
      '',
      '### Example: EX-DEMO-001-02 拒否される',
      '',
      '- Given 利用者は管理者である',
      '- When 利用者が denied の要求を送る',
      '- Then 結果は refusal である',
    ])
    const outline = (background: string): Snapshot =>
      document([
        '### Background:',
        '',
        `- Given ${background}`,
        '',
        '### Scenario Outline: 要求ごとの結果',
        '',
        '- When 利用者が <condition> の要求を送る',
        '- Then 結果は <outcome> である',
        '',
        '#### Examples:',
        '',
        '  | example_id | condition | outcome |',
        '  | --- | --- | --- |',
        '  | EX-DEMO-001-01 | allowed | success |',
        '  | EX-DEMO-001-02 | denied | refusal |',
      ])

    expect(diffSpecifications(separate, outline('利用者は管理者である')).changedScenarios).toEqual(
      [],
    )
    expect(diffSpecifications(separate, outline('利用者は監査者である')).changedScenarios).toEqual([
      'REQ-DEMO-001',
    ])
  })

  it('reports nothing when the normative content is unchanged', () => {
    const base = snapshot(document(scenario('REQ-DEMO-001', 'it succeeds'), machine('emit Done')))
    const diff = diffSpecifications(
      base,
      snapshot(document(scenario('REQ-DEMO-001', 'it succeeds'), machine('emit Done'))),
    )
    expect(diff).toEqual({
      addedScenarios: [],
      removedScenarios: [],
      changedScenarios: [],
      changedTransitions: [],
      addedStandards: [],
      removedStandards: [],
      changedStandards: [],
      addedDeclarations: [],
      removedDeclarations: [],
      changedDeclarations: [],
      addedDeprecations: [],
      removedDeprecations: [],
    })
    expect(formatSpecificationDiff(diff, 'main')).toBe(
      'no normative specification change against main',
    )
  })

  /** 過去の revision は共通シナリオを要件文書の下に置いていた。移動だけでは規則は変わらない。 */
  it('reads shared scenarios at their former location in a past revision as the same rules', () => {
    const [scenarios, feature] = document(scenario('REQ-DEMO-001', 'it succeeds'))
    const base: Snapshot = new Map([
      ['docs/requirements/scenarios.feature.md', scenarios],
      [FEATURE, feature],
    ])
    const head: Snapshot = new Map([
      [SCENARIOS, scenarios],
      [FEATURE, feature],
    ])
    expect(isSpecificationSource('docs/requirements/scenarios.feature.md')).toBe(true)
    expect(diffSpecifications(base, head)).toMatchObject({
      addedScenarios: [],
      removedScenarios: [],
      changedScenarios: [],
    })
    expect(diffSpecifications(base, new Map([[FEATURE, feature]])).removedScenarios).toEqual([
      'REQ-DEMO-001',
    ])
  })

  /** 過去の revision は機能仕様を機能ごとのディレクトリに置いていた。移動だけでは規則は変わらない。 */
  it('reads feature specifications at their former directory in a past revision as the same rules', () => {
    const [, feature] = document(scenario('REQ-DEMO-001', 'it succeeds'))
    const base: Snapshot = new Map([['docs/modules/demo/run/README.md', feature]])
    expect(isSpecificationSource('docs/modules/demo/run/README.md')).toBe(true)
    expect(isSpecificationSource('docs/modules/demo/design/decisions.md')).toBe(false)
    expect(diffSpecifications(base, new Map([[FEATURE, feature]]))).toMatchObject({
      addedScenarios: [],
      removedScenarios: [],
      changedScenarios: [],
    })
  })

  it('separates added, removed, and changed scenarios', () => {
    const base = snapshot(
      document(
        [scenario('REQ-DEMO-001', 'it succeeds'), scenario('REQ-DEMO-002', 'it stops')].join(
          '\n\n',
        ),
      ),
    )
    const head = snapshot(
      document(
        [scenario('REQ-DEMO-001', 'it is accepted'), scenario('REQ-DEMO-003', 'it retries')].join(
          '\n\n',
        ),
      ),
    )
    const diff = diffSpecifications(base, head)
    expect(diff.addedScenarios).toEqual(['REQ-DEMO-003'])
    expect(diff.removedScenarios).toEqual(['REQ-DEMO-002'])
    expect(diff.changedScenarios).toEqual(['REQ-DEMO-001'])
  })

  it('detects a changed transition row and ignores reformatting', () => {
    const base = snapshot(document(scenario('REQ-DEMO-001', 'it succeeds'), machine('emit Done')))
    const reformatted = snapshot(
      document(scenario('REQ-DEMO-001', 'it succeeds'), `${machine('emit Done')}   `),
    )
    expect(diffSpecifications(base, reformatted).changedTransitions).toEqual([])

    const changed = snapshot(
      document(scenario('REQ-DEMO-001', 'it succeeds'), machine('emit Completed')),
    )
    expect(diffSpecifications(base, changed).changedTransitions).toEqual([
      'docs/modules/demo#Lifecycle',
    ])
  })

  it('reads only the transition table, whether or not prose precedes the matrix', () => {
    const matrix = ['| State | Run |', '|---|---|', '| Ready | → Done |'].join('\n')
    const base = snapshot(
      document(
        scenario('REQ-DEMO-001', 'it succeeds'),
        `${machine('emit Done')}\n\n説明。\n\n${matrix}`,
      ),
    )
    const adjacent = snapshot(
      document(scenario('REQ-DEMO-001', 'it succeeds'), `${machine('emit Done')}\n\n${matrix}`),
    )
    expect(diffSpecifications(base, adjacent).changedTransitions).toEqual([])
  })

  it('reports a rule whose body changed even when its title and steps did not', () => {
    const rule = (limit: string): Snapshot =>
      new Map([
        [
          SCENARIOS,
          [
            '# Feature: Demo Scenarios',
            '',
            '## Rule: REQ-DEMO-001 A request',
            '',
            '- 担保手段：`demo.Limit`',
            '',
            '| 入力 | 結果 |',
            '| --- | --- |',
            `| limit なし | ${limit} 件 |`,
            '',
            '### Example: EX-DEMO-001-01 request succeeds',
            '',
            '- When the request is submitted',
            '- Then it succeeds',
          ].join('\n'),
        ],
      ])
    expect(diffSpecifications(rule('50'), rule('50')).changedScenarios).toEqual([])
    expect(diffSpecifications(rule('50'), rule('10')).changedScenarios).toEqual(['REQ-DEMO-001'])
  })

  it('compares a link in a rule body by its label, not by its relative target', () => {
    const rule = (path: string, link: string): Snapshot =>
      new Map([
        [
          path,
          [
            '# Task',
            '',
            '## 操作',
            '',
            '### Submit',
            '',
            '#### REQ-DEMO-001 A request',
            '',
            `| 認可 | 規則は${link}が定める |`,
          ].join('\n'),
        ],
      ])
    const base = rule(
      'docs/modules/demo/features/task.md',
      '[管理 API の認可](../../common/access/README.md#認可)',
    )
    const moved = rule(
      'docs/modules/demo/features/task.md',
      '[管理 API の認可](../access/README.md#認可)',
    )
    const relabeled = rule(
      'docs/modules/demo/features/task.md',
      '[ロール](../access/README.md#認可)',
    )
    expect(diffSpecifications(base, moved).changedScenarios).toEqual([])
    expect(diffSpecifications(base, relabeled).changedScenarios).toEqual(['REQ-DEMO-001'])
  })

  it('reports nothing when a rule moves into a feature specification with an appendix', () => {
    const base: Snapshot = new Map([
      [
        SCENARIOS,
        [
          '# Feature: Task',
          '',
          '## 生成',
          '',
          '### Rule: REQ-DEMO-001 A request',
          '',
          '- 規則文の一行',
          '',
          '#### Example: EX-DEMO-001-01 request succeeds',
          '',
          '- When the request is submitted',
          '- Then it succeeds',
        ].join('\n'),
      ],
    ])
    const specification = (statement: string) =>
      [
        '# Task',
        '',
        '## 状態遷移',
        '',
        machine('emit Done'),
        '',
        '## 操作',
        '',
        '### Submit',
        '',
        '#### REQ-DEMO-001 A request',
        '',
        `- ${statement}`,
        '- **担保手段**：`Task.Open`',
      ].join('\n')
    const appendix = (result: string) =>
      [
        '# Feature: Task の例',
        '',
        '## Rule: REQ-DEMO-001 A request',
        '',
        '### Example: EX-DEMO-001-01 request succeeds',
        '',
        '- When the request is submitted',
        `- Then ${result}`,
      ].join('\n')
    const head = (statement: string, result: string): Snapshot =>
      new Map([
        ['docs/modules/demo/features/task.md', specification(statement)],
        ['docs/modules/demo/features/task.feature.md', appendix(result)],
      ])
    const migrated = diffSpecifications(base, head('規則文の一行', 'it succeeds'))
    expect(migrated.removedScenarios).toEqual([])
    expect(migrated.changedScenarios).toEqual([])
    expect(migrated.changedTransitions).toEqual(['docs/modules/demo#Lifecycle'])

    const settled = head('規則文の一行', 'it succeeds')
    expect(
      diffSpecifications(settled, head('規則文の二行', 'it succeeds')).changedScenarios,
    ).toEqual(['REQ-DEMO-001'])
    expect(diffSpecifications(settled, head('規則文の一行', 'it fails')).changedScenarios).toEqual([
      'REQ-DEMO-001',
    ])
    expect(diffSpecifications(settled, settled).changedTransitions).toEqual([])
  })

  it('tracks TypeSpec declarations coming and going', () => {
    const base = snapshot(document(scenario('REQ-DEMO-001', 'it succeeds')), 'model Task {}')
    const head = snapshot(
      document(scenario('REQ-DEMO-001', 'it succeeds')),
      'op StartTask(): void;',
    )
    const diff = diffSpecifications(base, head)
    expect(diff.addedDeclarations).toEqual(['spec/idmagic/modules/demo/main.tsp:StartTask'])
    expect(diff.removedDeclarations).toEqual(['spec/idmagic/modules/demo/main.tsp:Task'])
  })

  it('tracks TypeSpec deprecations independently from declaration existence', () => {
    const base = snapshot(document(scenario('REQ-DEMO-001', 'it succeeds')), 'model LegacyDemo {}')
    const head = snapshot(
      document(scenario('REQ-DEMO-001', 'it succeeds')),
      '@deprecated("Use CurrentDemo")\nmodel LegacyDemo {}',
    )
    const diff = diffSpecifications(base, head)
    expect(diff.addedDeclarations).toEqual([])
    expect(diff.addedDeprecations).toEqual(['spec/idmagic/modules/demo/main.tsp:LegacyDemo'])
    expect(diff.removedDeprecations).toEqual([])
    expect(formatSpecificationDiff(diff, 'main')).toContain(
      'added TypeSpec deprecations:\n  spec/idmagic/modules/demo/main.tsp:LegacyDemo',
    )
  })

  it('separates added, removed, and changed standards rows by owning path and id', () => {
    const standard = (rows: string[]): string =>
      [
        '# Standards',
        '',
        '| Normative ID | Adoption | Strength | Statement |',
        '| --- | --- | --- | --- |',
        ...rows,
      ].join('\n')
    const base: Snapshot = new Map([
      [
        'docs/modules/demo/standards.md',
        standard([
          '| RFC-DEMO-ONE | required | MUST | The first behavior. |',
          '| RFC-DEMO-TWO | partial | SHOULD | The old behavior. |',
        ]),
      ],
    ])
    const head: Snapshot = new Map([
      [
        'docs/modules/demo/standards.md',
        standard([
          '| RFC-DEMO-ONE | required | MUST | The changed behavior. |',
          '| RFC-DEMO-THREE | required | MUST | The new behavior. |',
        ]),
      ],
    ])

    const diff = diffSpecifications(base, head)
    expect(diff.addedStandards).toEqual(['docs/modules/demo/standards.md#RFC-DEMO-THREE'])
    expect(diff.removedStandards).toEqual(['docs/modules/demo/standards.md#RFC-DEMO-TWO'])
    expect(diff.changedStandards).toEqual(['docs/modules/demo/standards.md#RFC-DEMO-ONE'])
    expect(formatSpecificationDiff(diff, 'main')).toContain(
      'changed standards requirements:\n  docs/modules/demo/standards.md#RFC-DEMO-ONE',
    )
  })

  it('does not read the header row of a new standards document as a requirement', () => {
    const head: Snapshot = new Map([
      [
        'docs/modules/demo/standards.md',
        [
          '# Standards',
          '',
          '## Demo Protocol',
          '',
          '| ID | Adoption | Strength | Statement |',
          '| --- | --- | --- | --- |',
          '| RFC-DEMO-ONE | required | MUST | The first behavior. |',
        ].join('\n'),
      ],
    ])

    const diff = diffSpecifications(new Map(), head)
    expect(diff.addedStandards).toEqual(['docs/modules/demo/standards.md#RFC-DEMO-ONE'])
  })

  it('does not read the overview of standards and the product as standards rows', () => {
    const standards = (overview: string): Snapshot =>
      new Map([
        [
          'docs/modules/demo/standards.md',
          [
            '# Standards',
            '',
            '## 標準と製品の関係',
            '',
            '| 役割 | 製品の入口 |',
            '| --- | --- |',
            overview,
            '',
            '## Demo Protocol',
            '',
            '| ID | Adoption | Strength | Statement |',
            '| --- | --- | --- | --- |',
            '| RFC-DEMO-ONE | required | MUST | The first behavior. |',
          ].join('\n'),
        ],
      ])

    const diff = diffSpecifications(
      standards('| MEX | `/trust/mex` |'),
      standards('| MEX | `/{realm}/trust/mex` |'),
    )
    expect(diff.addedStandards).toEqual([])
    expect(diff.changedStandards).toEqual([])
  })

  it('leaves per-operation transport wrappers out of the declaration list', () => {
    const base = snapshot(document(scenario('REQ-DEMO-001', 'it succeeds')), '')
    const head = snapshot(
      document(scenario('REQ-DEMO-001', 'it succeeds')),
      [
        'op StartTask(): void;',
        'model StartTaskError403Body {}',
        'model StartTaskHttpRequest {}',
        'model StartTaskSuccess_200 {}',
      ].join('\n'),
    )
    expect(diffSpecifications(base, head).addedDeclarations).toEqual([
      'spec/idmagic/modules/demo/main.tsp:StartTask',
    ])
  })

  it('does not read a declaration out of English doc prose', () => {
    const base = snapshot(document(scenario('REQ-DEMO-001', 'it succeeds')), '')
    const head = snapshot(
      document(scenario('REQ-DEMO-001', 'it succeeds')),
      [
        '@doc("The union of the direct roles and the group roles. The model was renamed.")',
        'model Task {}',
      ].join('\n'),
    )
    expect(diffSpecifications(base, head).addedDeclarations).toEqual([
      'spec/idmagic/modules/demo/main.tsp:Task',
    ])
  })

  it('formats only the groups that have entries', () => {
    const base = snapshot(document(scenario('REQ-DEMO-001', 'it succeeds')))
    const head = snapshot(
      document(
        [scenario('REQ-DEMO-001', 'it succeeds'), scenario('REQ-DEMO-002', 'it retries')].join(
          '\n\n',
        ),
      ),
    )
    const text = formatSpecificationDiff(diffSpecifications(base, head), 'HEAD')
    expect(text).toContain('added scenarios:\n  REQ-DEMO-002')
    expect(text).not.toContain('removed scenarios')
  })

  it('reports an existing TypeSpec declaration whose body changed', () => {
    const base = snapshot(
      document(scenario('REQ-DEMO-001', 'it succeeds')),
      'model Task { id: string; }\nop StartTask(): Task;',
    )
    const head = snapshot(
      document(scenario('REQ-DEMO-001', 'it succeeds')),
      'model Task {\n  id: string;\n  name: string;\n}\n\nop StartTask():   Task;',
    )
    const diff = diffSpecifications(base, head)
    expect(diff.changedDeclarations).toEqual(['spec/idmagic/modules/demo/main.tsp:Task'])
    expect(diff.addedDeclarations).toEqual([])
    expect(formatSpecificationDiff(diff, 'main')).toContain(
      'changed TypeSpec declarations:\n  spec/idmagic/modules/demo/main.tsp:Task',
    )
  })

  it('reports a changed transport wrapper as a change to the operation that owns it', () => {
    const operation = (members: string): string =>
      ['union StartTaskError400Body {', members, '}', 'op StartTask(): void;'].join('\n')
    const base = snapshot(document(scenario('REQ-DEMO-001', 'it succeeds')), operation('Invalid,'))
    const head = snapshot(
      document(scenario('REQ-DEMO-001', 'it succeeds')),
      operation('Invalid,\nConflict,'),
    )
    expect(diffSpecifications(base, head).changedDeclarations).toEqual([
      'spec/idmagic/modules/demo/main.tsp:StartTask',
    ])
  })
})
