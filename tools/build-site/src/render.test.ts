import { describe, expect, it } from 'bun:test'
import { type HTMLButtonElement, type HTMLDialogElement, type HTMLElement, Window } from 'happy-dom'
import { renderDocumentationSite } from './render.ts'
import type { SchemaReferenceTable } from './schema-reference.ts'
import type { CatalogSymbol } from './typespec-catalog.ts'

const rootDocument = {
  path: 'docs/README.md',
  source: `# Whole-System Specification

The whole system.

## Context Map

\`\`\`mermaid
flowchart LR
  Demo --> Other
\`\`\`

## Documents

| File | Content |
|---|---|
| [modules/demo/README.md](modules/demo/README.md) | The demo module |
`,
}

const rootProductOverviewDocument = {
  path: 'docs/requirements/product-overview.md',
  source: '# プロダクト概要\n\nプロダクトの目的。\n',
}

const rootGlossaryDocument = {
  path: 'docs/modules/glossary.md',
  source: `# 共通用語集

| Term | Definition |
|---|---|
| InterfaceStability | 外部契約としての安定性の区分。 |
`,
}

const rootStandardsDocument = {
  path: 'docs/requirements/standards.md',
  source: '# 全体の標準仕様\n\n採用する標準仕様。\n',
}

const rootStructureDocument = {
  path: 'docs/design/application/backend.md',
  source: '# コード構成\n\nディレクトリの配置。\n',
}

const rootScenariosDocument = {
  path: 'docs/modules/scenarios.feature.md',
  source: '# Feature: 横断シナリオ\n',
}

const requirementsIndexDocument = {
  path: 'docs/requirements/README.md',
  source: '# 要求\n\n要求の分類。\n',
}

const qualityDocument = {
  path: 'docs/requirements/quality.md',
  source: '# 品質要求\n\nシステム品質の目標。\n',
}

const designDocument = {
  path: 'docs/design/README.md',
  source: '# 設計\n\n設計の索引。\n',
}

const applicationDesignDocument = {
  path: 'docs/design/application/README.md',
  source: '# アプリケーション\n\nアプリケーション設計の索引。\n',
}

const apiGuidelinesDocument = {
  path: 'docs/design/application/api-guidelines.md',
  source: '# API ガイドライン\n\nAPI の設計の観点。\n',
}

const designGuidelinesDocument = {
  path: 'docs/design/application/design-guidelines.md',
  source: '# 設計ガイドライン\n\n設計の観点。\n',
}

const moduleDocument = {
  path: 'docs/modules/demo/README.md',
  source: `# Demo

The demo module.

| File | Content |
|---|---|
| [用語集](glossary.md) | 用語 |
| [実行](run/README.md) | 機能 |
`,
}

const moduleDesignDocument = {
  path: 'docs/modules/demo/data.md',
  source: '# Demo のデータ\n\n## 集約\n\n構成。\n',
}

const runDocument = {
  path: 'docs/modules/demo/features/run.md',
  source: `# 実行

## 状態遷移

### DemoLifecycle

| State | Kind | Meaning |
|---|---|---|
| Ready | initial | 受理直後 |
| Running | — | 実行中 |
| Done | terminal | 完了 |

| From | Event | Guard | To | Effects |
|---|---|---|---|---|
| Ready | Start | allowed \\| privileged | Running | emit Started |
| Running | Finish | complete | Done | emit Completed |
| Done | Reset | "" | Ready | emit Reset |

## 操作

### 開始

#### REQ-DEMO-001 a demo runs

- 準備のできたデモだけを開始する。
`,
}

const examplesDocument = {
  path: 'docs/modules/demo/features/run.feature.md',
  source: `# Feature: 実行の例

## Rule: REQ-DEMO-001 a demo runs

Primary actor: \`Developer\`

### Example: EX-DEMO-001-01 a ready demo starts

- Given a ready demo
- When the developer starts the demo
- Then \`demo:run\` keeps the demo running

### Example: EX-DEMO-001-02 a forbidden start changes nothing

- Given a ready demo
- When the developer starts the demo
- But start is forbidden
- Then the demo stays ready
`,
}

const glossaryDocument = {
  path: 'docs/modules/demo/glossary.md',
  source: `# Demo Glossary

| Term | Definition |
|---|---|
| DemoRun | 1 回の実行。 |
`,
}

const moduleStandardsDocument = {
  path: 'docs/modules/demo/standards.md',
  source: '# Demo Standards\n\n採用する標準仕様。\n',
}

const moduleQualityDocument = {
  path: 'docs/modules/demo/quality.md',
  source: '# Demo Quality\n\n割り当てた品質要求。\n',
}

const domainIndexDocument = {
  path: 'docs/modules/README.md',
  source: '# モジュール設計\n\nモジュール設計の入口。\n',
}

const operationsIndexDocument = {
  path: 'docs/operations/README.md',
  source: '# 運用\n\n運用文書の入口。\n',
}

const serviceManagementDocument = {
  path: 'docs/operations/service-management.md',
  source: '# サービス管理\n\n平常時の管理。\n',
}

const runbookDocument = {
  path: 'docs/runbooks/async-jobs.md',
  source: '# 非同期ジョブの運用手順書\n\n停滞したときの手順。\n',
}

const documentationGuideDocument = {
  path: 'docs/formats/documentation-guide.md',
  source: '# 文書ガイド\n\n文書体系と配置を定める。\n',
}

const formatIndexDocument = {
  path: 'docs/formats/README.md',
  source: '# フォーマット\n\n記述形式の入口。\n\n[文書ガイド](documentation-guide.md)を読む。\n',
}

const guideDocument = {
  path: 'docs/formats/design-format.md',
  source: `# Design Format

When the work is complete, set the status.

- When an item enters \`in_progress\`, add the evidence policy.
- Then move the file to the done directory.
`,
}

const developmentDocument = {
  path: 'docs/development/README.md',
  source: `# 開発文書

## リリースと運用

- [リリース手順](release.md)で、段階的な展開を調べる。
`,
}

const releaseDocument = {
  path: 'docs/development/release.md',
  source: `# リリース

段階的に展開する。

| 段階 | 状態 | 説明 |
| --- | --- | --- |
| カナリア | \`LOGGED\` | 一部の利用者へ先に展開し、\`error_rate\` を見る |
| 段階的な展開に続けて全体へ広げるまでの長い名前の段階 | \`covered\` | 残りへ広げる |

| 文書だけ |
| --- |
| 一列の表 |
`,
}

const models: CatalogSymbol[] = [
  {
    kind: 'model',
    name: 'Example.Demo.InternalRecord',
    namespace: 'Example.Demo',
    shortName: 'InternalRecord',
    doc: 'A specification model that is not exposed by HTTP.',
    apiExposed: false,
    module: 'demo',
    properties: [
      {
        name: 'id',
        type: 'string',
        optional: false,
        doc: 'Stable identifier.',
        constraints: ['minLength: 3'],
        references: [],
      },
    ],
    members: [],
    references: [],
  },
]

/** The canonical order is glossary before standards before quality, not the alphabet. */
const site = () =>
  renderDocumentationSite({
    documents: [
      rootDocument,
      rootProductOverviewDocument,
      rootGlossaryDocument,
      rootStandardsDocument,
      rootStructureDocument,
      rootScenariosDocument,
      requirementsIndexDocument,
      qualityDocument,
      designDocument,
      domainIndexDocument,
      operationsIndexDocument,
      serviceManagementDocument,
      runbookDocument,
      developmentDocument,
      releaseDocument,
      moduleDocument,
      moduleQualityDocument,
      moduleStandardsDocument,
      glossaryDocument,
      moduleDesignDocument,
      runDocument,
      examplesDocument,
      documentationGuideDocument,
      formatIndexDocument,
      guideDocument,
    ],
    repositoryRoot: '/repo',
    outputDirectory: '/repo/site',
    openapiFileName: 'example.openapi.json',
    openapi: {
      info: { title: 'Demo API', version: '1.0.0' },
      paths: {
        '/things': {
          get: { operationId: 'ListThings', summary: 'List things', tags: ['Demo'] },
        },
      },
    },
    models,
    moduleTags: { demo: ['Demo'] },
  })

/** Every page carries the navigation twice, once for the sidebar and once for the mobile header. */
const sidebar = (html: string | undefined) =>
  (html ?? '').slice((html ?? '').indexOf('<aside class="sidebar">'))

const childLabels = (html: string | undefined) => {
  return [...sidebar(html).matchAll(/class="nav-link nav-module-child"[^>]*>([^<]+)</g)].map(
    (match) => match[1],
  )
}

describe('renderDocumentationSite', () => {
  it('論理アーキテクチャだけに生成した Context Map を挿入する', () => {
    const contextMap = '### 全体\n\n```mermaid\nflowchart LR\n  g1["連携プロトコル"]\n```'
    const logical = {
      path: 'docs/design/architecture/logical.md',
      source:
        '# 論理アーキテクチャ\n\n## モジュールの関係\n\n責務表への参照。\n\n<!-- generated:module-dependencies -->\n\n## 品質要件の割り当て\n',
    }
    const result = renderDocumentationSite({
      documents: [
        { path: 'docs/README.md', source: '# 文書\n\n[モジュール](modules/README.md)\n' },
        logical,
        { path: 'docs/modules/README.md', source: '# モジュール設計文書\n' },
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
      moduleContextMap: contextMap,
    })
    const page = result.files['docs/design/architecture/logical.html']!
    expect(page).toContain('<pre class="mermaid">')
    expect(page).toContain('>全体</h3>')
    expect(page.indexOf('責務表への参照')).toBeLessThan(page.indexOf('連携プロトコル'))
    expect(page.indexOf('連携プロトコル')).toBeLessThan(page.lastIndexOf('品質要件の割り当て'))
    expect(result.files['docs/modules/index.html']).not.toContain('連携プロトコル')
    expect(result.mermaidSources).toEqual(['flowchart LR\n  g1["連携プロトコル"]'])
  })

  it('生成した Context Map の配線が抜けた論理アーキテクチャを拒否する', () => {
    expect(() =>
      renderDocumentationSite({
        documents: [
          {
            path: 'docs/design/architecture/logical.md',
            source: '# 論理アーキテクチャ\n\n<!-- generated:module-dependencies -->\n',
          },
        ],
        repositoryRoot: '/repo',
        outputDirectory: '/repo/site',
        openapiFileName: 'example.openapi.json',
        openapi: {},
        models: [],
      }),
    ).toThrow('Logical architecture needs a generated module context map')
  })

  it('renders development documents as their own navigable plane', () => {
    const result = renderDocumentationSite({
      documents: [rootDocument, developmentDocument, releaseDocument],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })

    expect(result.files['docs/development/index.html']).toContain('href="release.html"')
    expect(result.files['docs/development/release.html']).toContain('リリース')
    expect(sidebar(result.files['docs/development/index.html'])).toContain(
      '<summary><a data-site-link class="nav-section-link" aria-current="page" href="#">開発文書</a></summary>',
    )
    expect(sidebar(result.files['docs/development/index.html'])).toContain(
      '<summary><a data-site-link class="nav-section-link" aria-current="page" href="#">開発文書</a></summary><ul class="nav-tree">',
    )
    expect(
      sidebar(result.files['docs/development/index.html']).indexOf('>全体設計文書</a></summary>'),
    ).toBeLessThan(
      sidebar(result.files['docs/development/index.html']).indexOf('>開発文書</a></summary>'),
    )
    expect(sidebar(result.files['docs/development/index.html'])).toContain('>リリース</a>')
    expect(sidebar(result.files['docs/development/release.html'])).toContain(
      '<details class="nav-directory" open><summary><span class="nav-label">リリースと運用</span></summary>',
    )
  })

  it('renders development documents in a subdirectory as a nested branch', () => {
    const result = renderDocumentationSite({
      documents: [
        rootDocument,
        developmentDocument,
        releaseDocument,
        {
          path: 'docs/development/agents/README.md',
          source: '# エージェントの手引き\n\n[デモ](demo.md)と[リリース](../release.md)を読む。\n',
        },
        { path: 'docs/development/agents/demo.md', source: '# エージェントのデモ\n\n動かす。\n' },
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })

    const index = result.files['docs/development/agents/index.html'] ?? ''
    expect(index).toContain('href="demo.html"')
    expect(index).toContain('href="../release.html"')
    expect(result.files['docs/development/agents/demo.html']).toContain('エージェントのデモ')
    const nav = sidebar(result.files['docs/development/agents/demo.html'])
    expect(nav).toContain(
      '<li class="nav-branch"><details class="nav-directory" open><summary><a data-site-link class="nav-link" href="index.html">エージェントの手引き</a></summary>',
    )
    expect(nav).toContain('aria-current="page" href="#">エージェントのデモ</a>')
    expect(nav.indexOf('>リリース</a>')).toBeLessThan(nav.indexOf('>エージェントの手引き</a>'))
  })

  it('renders a linked multi-page documentation site', () => {
    const result = site()

    expect(result.files['docs/formats/index.html']).toContain('記述形式の入口。')
    expect(result.files['docs/formats/index.html']).toContain('href="documentation-guide.html"')
    expect(sidebar(result.files['docs/formats/documentation-guide.html'])).not.toContain(
      '../docs/formats/',
    )

    expect(Object.keys(result.files).sort()).toEqual([
      'api/index.html',
      'docs/design/application/backend.html',
      'docs/design/index.html',
      'docs/development/index.html',
      'docs/development/release.html',
      'docs/formats/design-format.html',
      'docs/formats/documentation-guide.html',
      'docs/formats/index.html',
      'docs/modules/demo/data.html',
      'docs/modules/demo/examples.html',
      'docs/modules/demo/features/run.html',
      'docs/modules/demo/glossary.html',
      'docs/modules/demo/index.html',
      'docs/modules/demo/quality.html',
      'docs/modules/demo/standards.html',
      'docs/modules/glossary.html',
      'docs/modules/index.html',
      'docs/modules/scenarios.html',
      'docs/operations/index.html',
      'docs/operations/service-management.html',
      'docs/requirements/index.html',
      'docs/requirements/product-overview.html',
      'docs/requirements/quality.html',
      'docs/requirements/standards.html',
      'docs/runbooks/async-jobs.html',
      'index.html',
      'models/example-demo-internalrecord.html',
      'models/index.html',
      'reference/index.html',
      'schema/index.html',
    ])
    // トップページは docs/README.md そのものである。同じ案内をレンダラー側に書かない。
    expect(result.files['index.html']).toContain(
      '<h2 id="whole-system-context-map">Context Map</h2>',
    )
    expect(result.files['index.html']).not.toContain('目的から探す')
    expect(result.files['index.html']).not.toContain('class="card"')
    expect(sidebar(result.files['index.html'])).toContain('href="docs/modules/demo/index.html"')
    expect(result.files['docs/modules/demo/index.html']).toContain('href="features/run.html"')
    expect(result.files['docs/modules/demo/features/run.html']).toContain('stateDiagram-v2')
    expect(result.files['docs/modules/demo/features/run.html']).toContain(
      'state_3 --&gt; state_1: Reset',
    )
    expect(result.files['docs/modules/demo/features/run.html']).not.toContain('Reset [')
    expect(result.files['docs/modules/demo/examples.html']).toContain(
      'class="scenario-keyword when"',
    )
    expect(result.files['docs/modules/demo/examples.html']).toContain(
      'class="scenario-keyword but"',
    )
    expect(result.files['index.html']).toContain('class="mermaid"')
    expect(result.files['api/index.html']).toContain('swagger-ui-bundle.js')
    expect(result.files['api/index.html']).toContain('class="swagger-shell"')
    expect(result.files['api/index.html']).toContain('SwaggerUIBundle({spec:specification')
    expect(result.files['api/index.html']).toContain('<h1>API リファレンス</h1>')
    expect(result.files['api/index.html']).toContain('レスポンスボディ')
    expect(result.files['api/index.html']).toContain('リクエストボディ')
    expect(result.files['api/index.html']).not.toContain('URL.createObjectURL(new Blob(')
    expect(result.files['api/index.html']).toContain('href="../openapi/example.openapi.json"')
    expect(result.files['api/index.html']).toContain('../openapi/example.openapi.json')
    expect(result.files['models/index.html']).toContain('InternalRecord')
    expect(result.files['models/index.html']).toContain('data-model-search')
    expect(result.files['models/index.html']).toContain('assets/site.js')
    expect(result.assets['site.css']).toContain('--diagram-line:#b9c8ff')
    expect(result.assets['site.js']).toContain("layout:'dagre',look:'classic'")
    expect(result.files['models/example-demo-internalrecord.html']).toContain('API 非公開')
    expect(result.files['models/example-demo-internalrecord.html']).toContain('minLength: 3')
  })

  // 印は文書と位置で絞る。方法論文書の英語本文にも Gherkin と同じ語が現れる。
  it('reads requirements as sentences on the feature page', () => {
    const run = {
      ...runDocument,
      source: runDocument.source.replace(
        '- 準備のできたデモだけを開始する。',
        [
          '- 利用者が開始を要求したとき、Demo は、`Running` にする。',
          '- 準備ができていない場合、Demo は、409 で拒否する。',
          '- 準備のできたデモだけを開始する。',
          '- **判断**：準備を待つ。',
        ].join('\n'),
      ),
    }
    const page =
      renderDocumentationSite({
        documents: [rootDocument, moduleDocument, run],
        repositoryRoot: '/repo',
        outputDirectory: '/repo/site',
        openapiFileName: 'example.openapi.json',
        openapi: {},
        models: [],
      }).files['docs/modules/demo/features/run.html'] ?? ''

    expect(page).toContain(
      '<li>利用者が開始を要求したとき、Demo は、<code>Running</code> にする。</li>',
    )
    expect(page).toContain('<li>準備ができていない場合、Demo は、409 で拒否する。</li>')
    expect(page).toContain('<li>準備のできたデモだけを開始する。</li>')
    expect(page).toContain('<strong>判断</strong>：準備を待つ。')
    expect(page).not.toContain('class="scenario-keyword ')
  })

  it('marks every scenario step, the actor, and nothing outside a scenario document', () => {
    const scenarios = site().files['docs/modules/demo/examples.html'] ?? ''

    // 残りがコード片から始まるステップでも印が付く。
    expect(scenarios).toContain(
      '<span class="scenario-keyword then">Then</span> <code>demo:run</code>',
    )
    expect(scenarios).toContain('<span class="scenario-actor">Primary actor</span>')
    expect([...scenarios.matchAll(/class="scenario-keyword /g)].length).toBe(7)

    // docs/formats/design-format.md の "When an item enters ..." は本文であってステップではない。
    expect(site().files['docs/formats/design-format.html']).not.toContain('scenario-keyword')
  })

  it('names module children by content and lists them in canonical order', () => {
    const page = site().files['docs/modules/demo/index.html']

    expect(childLabels(page)).toEqual(['Glossary', 'Standards', 'Quality', 'データ'])
    expect(page).not.toContain('>glossary.md<')
  })

  it('nests a feature slice and its documents under the module that owns it', () => {
    const result = renderDocumentationSite({
      documents: [
        rootDocument,
        moduleDocument,
        moduleDesignDocument,
        {
          path: 'docs/modules/demo/features/user.md',
          source:
            '# ユーザー\n\n#### REQ-DEMO-002 a user is created\n\n- 要求でユーザーを作る。\n- **例**：EX-DEMO-002-01、EX-DEMO-002-02\n',
        },
        {
          path: 'docs/modules/demo/features/user.feature.md',
          source: [
            '# Feature: ユーザーの例',
            '',
            '## Rule: REQ-DEMO-002 a user is created',
            '',
            '### Example: EX-DEMO-002-01 a request creates a user',
            '',
            '- When the developer creates a user',
            '- Then the user exists',
            '',
            '### Scenario Outline: 条件ごとの結果',
            '',
            '- When the developer creates a user',
            '- Then <result>',
            '',
            '#### Examples:',
            '',
            '| example_id | result |',
            '| --- | --- |',
            '| EX-DEMO-002-02 | users stay unchanged |',
            '',
          ].join('\n'),
        },
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })
    const page = result.files['docs/modules/demo/features/user.html']

    expect(page).toContain(
      'href="../examples.html#module-demo-user-feature-example-ex-demo-002-01-a-request-creates-a-user">EX-DEMO-002-01</a>',
    )
    expect(page).toContain('href="../examples.html#module-demo-user-feature-ex-demo-002-02"')
    expect(result.files['docs/modules/demo/examples.html']).toContain(
      'id="module-demo-user-feature-ex-demo-002-02"',
    )
    expect(result.files['docs/modules/demo/features/user-feature.html']).toBeUndefined()
    expect(childLabels(page)).toEqual(['データ'])
    const moduleBranch = sidebar(page).slice(sidebar(page).indexOf('>Demo</a>'))
    // 章のない機能は子を持たないので、開閉の段ではなく葉として並ぶ。
    expect(moduleBranch).toContain(
      '<li class="nav-item"><a data-site-link class="nav-link" aria-current="page" href="#">ユーザー</a></li>',
    )
  })

  it('links a feature and its requirements to the module examples page', () => {
    const result = site()
    const page = result.files['docs/modules/demo/features/run.html'] ?? ''
    const examples = result.files['docs/modules/demo/examples.html'] ?? ''
    expect(page).toContain('href="../examples.html#module-demo-run-feature-実行の例"')
    expect(examples).toContain('<h3 id="module-demo-run-feature-rule-req-demo-001-a-demo-runs">')
    expect(examples).toContain('href="features/run.html#module-demo-run-req-demo-001-a-demo-runs"')
    expect(examples).toContain(
      '<h4 id="module-demo-run-feature-example-ex-demo-001-01-a-ready-demo-starts">',
    )
    expect(examples).not.toContain('Feature: 実行の例')
    expect(page).not.toContain('scenario-keyword when')
    expect(result.files['docs/modules/demo/features/run-feature.html']).toBeUndefined()
  })

  it('sends a link to the examples appendix to its section on the module examples page', () => {
    const result = renderDocumentationSite({
      documents: [
        rootDocument,
        moduleDocument,
        runDocument,
        examplesDocument,
        {
          path: 'docs/modules/demo/glossary.md',
          source:
            '# Demo Glossary\n\n[例](features/run.feature.md#rule-req-demo-001-a-demo-runs)を読む。\n',
        },
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })

    expect(result.files['docs/modules/demo/glossary.html']).toContain(
      'href="examples.html#module-demo-run-feature-rule-req-demo-001-a-demo-runs"',
    )
  })

  /** モジュールの並びは、文書を読む順序として責務表が宣言した行の順である。 */
  it('lists modules under their divisions in the order of the responsibility table', () => {
    const module = (directory: string, title: string) => ({
      path: `docs/modules/${directory}/README.md`,
      source: `# ${title}\n\n${title} を扱う。\n`,
    })
    const result = renderDocumentationSite({
      documents: [
        rootDocument,
        {
          path: 'docs/modules/README.md',
          source: [
            '# モジュール設計',
            '',
            '### 基盤',
            '',
            '| モジュール | 公開方式 | 公開パッケージ | Go パッケージ | 責務 |',
            '| --- | --- | --- | --- | --- |',
            '| [Tenancy](tenancy/README.md) | `internal` | なし | `idmagic/tenancy` | テナント |',
            '',
            '### 認証',
            '',
            '| モジュール | 公開方式 | 公開パッケージ | Go パッケージ | 責務 |',
            '| --- | --- | --- | --- | --- |',
            '| [Authentication](authentication/README.md) | `internal` | なし | `idmagic/authentication` | 認証 |',
            '| [Application](application/README.md) | `internal` | なし | `idmagic/application` | 割り当て |',
            '',
          ].join('\n'),
        },
        module('application', 'Application'),
        module('authentication', 'Authentication'),
        module('tenancy', 'Tenancy'),
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })
    const page = sidebar(result.files['docs/modules/index.html'])
    const labels = [...page.matchAll(/class="nav-link"[^>]*>([^<]+)</g)].map((match) => match[1])

    expect(labels.slice(0, 3)).toEqual(['Tenancy', 'Authentication', 'Application'])
    const divisions = page.split('<li class="nav-division">').slice(1)
    expect(divisions).toHaveLength(2)
    expect(divisions[0]).toContain('>基盤</span>')
    expect(divisions[0]).toContain('>Tenancy</a>')
    expect(divisions[0]).not.toContain('>Authentication</a>')
    expect(divisions[1]).toContain('>認証</span>')
    expect(divisions[1]).toContain('>Application</a>')
  })

  it('renders a module in the feature layout with generated rule indexes', () => {
    const result = renderDocumentationSite({
      documents: [
        rootDocument,
        { path: 'docs/modules/demo/README.md', source: '# Demo\n\nデモを扱う。\n' },

        {
          path: 'docs/modules/demo/decisions.md',
          source: '# Demo の設計判断\n\n## 物理削除しない\n\n### 背景\n\n参照がある。\n',
        },
        { path: 'docs/modules/demo/features/work.md', source: '# 作業\n\n作業の機能群。\n' },
        {
          path: 'docs/modules/demo/features/task.md',
          source: [
            '# タスク',
            '',
            '## 状態遷移',
            '',
            '### TaskLifecycle',
            '',
            '| State | Kind | Meaning |',
            '|---|---|---|',
            '| open | initial | 開いている |',
            '| closed | terminal | 閉じた |',
            '',
            '| From | Event | Guard | To | Effects |',
            '|---|---|---|---|---|',
            '| open | TaskClosed | — | closed |  |',
            '',
            '## 操作',
            '',
            '### 一覧',
            '',
            '#### REQ-DEMO-002 開いたタスクだけを一覧する',
            '',
            '- 既定値は 10 件とする。',
            '- **担保手段**：`Task.Open`',
            '- **要判断**：上限を設けるかを決める。',
            '',
          ].join('\n'),
        },
        {
          path: 'docs/modules/demo/features/task.lifecycle.md',
          source:
            '# タスクのライフサイクル\n\n## 削除\n\n#### REQ-DEMO-003 閉じたタスクを消す\n\n- 閉じたタスクだけを消す。\n',
        },

        {
          path: 'docs/modules/demo/features/task.feature.md',
          source: [
            '# Feature: タスクの例',
            '',
            '## Rule: REQ-DEMO-002 開いたタスクだけを一覧する',
            '',
            '### Example: EX-DEMO-002-01 開いたタスク',
            '',
            '- When 一覧を要求する',
            '- Then 開いたタスクを返す',
            '',
          ].join('\n'),
        },
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })
    const task = result.files['docs/modules/demo/features/task.html'] ?? ''

    for (const page of [
      'docs/modules/demo/decisions.html',
      'docs/modules/demo/features/work.html',
      'docs/modules/demo/features/task-lifecycle.html',
    ]) {
      expect(result.files[page]).toBeDefined()
    }
    expect(task).toContain('stateDiagram')
    expect(task).toContain('要件一覧')
    expect(task).toContain('href="task-lifecycle.html#')
    expect(task).toContain('未決事項')
    expect(task).toContain('上限を設けるかを決める。')
    // 操作の一覧は「操作」の見出しの直後、最初の操作より前に置き、章の操作も並べる。
    const operations = task.indexOf('操作の一覧')
    expect(operations).toBeGreaterThan(task.indexOf('操作</h2>'))
    expect(operations).toBeLessThan(task.indexOf('一覧</h3>'))
    const operationIndex = task.slice(operations, task.indexOf('</table>', operations))
    expect(operationIndex).toContain('>一覧</a>')
    expect(operationIndex).toContain('href="task-lifecycle.html#')
    expect(operationIndex).toContain('>削除</a>')
    expect(operationIndex).toContain('REQ-DEMO-002')
    expect(operationIndex).toContain('REQ-DEMO-003')
    expect(result.files['docs/modules/demo/features/task-lifecycle.html']).not.toContain(
      '操作の一覧',
    )
    // 機能の一覧は README の機能一覧が示すので、モジュールのページに生成の一覧を足さない。
    expect(result.files['docs/modules/demo/index.html']).not.toContain('機能地図')
    expect(result.files['docs/modules/demo/index.html']).toContain('href="features/task.html"')
    expect(result.files['docs/modules/demo/examples.html']).toContain('scenario-keyword when')
    // モジュールの文書と機能はモジュールの直下、長い機能仕様の章は機能の下に並べる。
    expect(childLabels(task)).toEqual(['設計判断', 'ライフサイクル'])
    const moduleBranch = sidebar(task).slice(sidebar(task).indexOf('>Demo</a>'))
    expect(moduleBranch).not.toContain('<summary><span class="nav-label">機能</span></summary>')
    expect(moduleBranch).toContain('>設計判断</a>')
    expect(moduleBranch.indexOf('>設計判断</a>')).toBeLessThan(moduleBranch.indexOf('>タスク</a>'))
    expect(result.files['docs/modules/demo/decisions.html']).toBeDefined()
  })

  it('keeps a parent page distinct from its children and removes Japanese possession', () => {
    const result = renderDocumentationSite({
      documents: [
        rootDocument,
        developmentDocument,
        moduleDocument,
        {
          path: 'docs/modules/demo/glossary.md',
          source: '# Demo の用語集\n\n| 用語 | 定義 |\n|---|---|\n| 用語 | 定義 |\n',
        },
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })
    const page = result.files['docs/development/index.html'] ?? ''

    expect(sidebar(page)).toContain(
      '<summary><a data-site-link class="nav-section-link" aria-current="page" href="#">開発文書</a></summary>',
    )
    expect(sidebar(result.files['docs/modules/demo/index.html'])).toContain(
      '<details class="nav-section" open><summary>モジュール設計文書</summary>',
    )
    expect(sidebar(result.files['docs/modules/demo/index.html'])).toContain('>用語集</a>')
    expect(sidebar(result.files['docs/modules/demo/index.html'])).not.toContain('>の用語集</a>')
  })

  it('renders system documents as a directory tree', () => {
    const result = renderDocumentationSite({
      documents: [
        // 設計の索引はサイドバーから外れるので、文書体系の表からたどる。
        { path: 'docs/README.md', source: '# システム文書\n\n[設計](design/)を読む。\n' },
        designDocument,
        applicationDesignDocument,
        apiGuidelinesDocument,
        designGuidelinesDocument,
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })
    const page = sidebar(result.files['docs/design/application/api-guidelines.html'])

    // 「システム設計」は 7 領域の索引にすぎないので、枝を廃して領域を区分の直下へ上げる。
    expect(page).not.toContain('>設計</a>')
    expect(page).toContain('>アプリケーション</a></summary><ul><li class="nav-item">')
    expect(page).not.toContain('>概要</a>')
    expect(page).toContain('>API ガイドライン</a>')
    expect(page).toContain('>設計ガイドライン</a>')
    expect(page).not.toContain('nav-child')
  })

  /**
   * 要件文書、全体設計文書、モジュール設計文書は別のディレクトリなので、区分も別にする。
   * 要件は設計の入力であり、設計の区分の下に置くと設計の一部として読まれる。
   */
  it('gives requirements, system design, and module design their own divisions', () => {
    const page = sidebar(site().files['docs/modules/glossary.html'])
    const between = (from: string, to: string) =>
      page.slice(page.indexOf(`>${from}</a></summary>`), page.indexOf(`>${to}</a></summary>`))
    const labels = (division: string) =>
      [...division.matchAll(/class="nav-link"[^>]*>([^<]+)/g)].map((match) => match[1])
    const requirements = between('要件文書', '全体設計文書')
    const design = between('全体設計文書', 'モジュール設計文書')
    const modules = between('モジュール設計文書', '開発文書')

    expect(labels(requirements)).toEqual(['プロダクト概要', '品質要求', '全体の標準仕様'])
    expect(labels(design)).toEqual(['コード構成'])
    expect(labels(modules).slice(0, 3)).toEqual(['共通用語集', '横断シナリオ', 'Demo'])
  })

  /**
   * 子は常に HTML へ載せ、開くかどうかだけを現在位置で決める。到達させるために枝を
   * 開いたままにすると、無関係なページを開いただけで一覧がすべて展開される。
   */
  it('opens a branch only while the current page is inside it', () => {
    const away = sidebar(site().files['docs/requirements/quality.html'])
    const inside = sidebar(site().files['docs/design/application/backend.html'])

    expect(away).toContain('<details class="nav-directory"><summary>')
    expect(away).not.toContain('<details class="nav-directory" open>')
    expect(away).toContain('>コード構成</a>')
    expect(inside).toContain('<details class="nav-directory" open>')
  })

  it('carries the operations plane down to the runbooks', () => {
    const result = site()
    const page = sidebar(result.files['docs/operations/index.html'])

    expect(result.files['docs/operations/service-management.html']).toContain('平常時の管理')
    expect(result.files['docs/runbooks/async-jobs.html']).toContain('停滞したときの手順')
    expect(page).toContain('<details class="nav-section" open><summary><a')
    expect(page).toContain('>サービス管理</a>')
    expect(page).toContain('<summary><span class="nav-label">運用手順</span></summary>')
    // 枝の名札が種類を言うので、子の名札は題名の末尾の種類名を繰り返さない。
    expect(page).toContain('>非同期ジョブ</a>')
    expect(page).not.toContain('>非同期ジョブの運用手順書</a>')
    expect(result.files['operations/index.html']).toBeUndefined()
  })

  /** 名札、パンくず、`<title>` は地の文なので、表題の記法を読み手へ出さない。 */
  it('reads a title as plain text wherever it is not the heading itself', () => {
    const result = renderDocumentationSite({
      documents: [
        rootDocument,
        operationsIndexDocument,
        {
          path: 'docs/runbooks/token-endpoint-error-rate.md',
          source: '# `/token` の **エラー率** と [復旧](../operations/README.md)\n\n手順。\n',
        },
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })
    const page = result.files['docs/runbooks/token-endpoint-error-rate.html'] ?? ''

    expect(sidebar(page)).toContain('>/token の エラー率 と 復旧</a>')
    expect(page).toContain('<title>/token の エラー率 と 復旧 · IdMagic ドキュメント</title>')
    expect(sidebar(page)).not.toContain('`')
    expect(sidebar(page)).not.toContain('**')
    // 本文の見出しは Markdown として組む。地の文にするのは派生した表示だけである。
    expect(page).toContain('<code>/token</code>')
  })

  it('lists a document own headings beside its body', () => {
    const page = site().files['docs/modules/demo/examples.html'] ?? ''

    expect(page).toContain('<nav class="page-toc" aria-label="このページの内容">')
    expect(page).toContain(
      'class="page-toc-h2"><a data-site-link href="#module-demo-run-feature-実行の例"',
    )
    expect(page).toContain(
      'class="page-toc-h3"><a data-site-link href="#module-demo-run-feature-rule-req-demo-001-a-demo-runs"',
    )
    // 見出しが一つしかないページに目次を出しても、本文を繰り返すだけである。
    expect(site().files['docs/requirements/product-overview.html']).not.toContain('page-toc')
  })

  it('names the complete site IdMagic ドキュメント', () => {
    const result = site()

    expect(result.files['index.html']).toContain('<title>IdMagic ドキュメント</title>')
    // トップページは docs/README.md そのものなので、見出しはその文書の H1 である。
    expect(result.files['index.html']).toContain('>Whole-System Specification</h1>')
    expect(result.files['index.html']).not.toContain('class="breadcrumbs"')
    expect(result.files['docs/modules/demo/index.html']).toContain(
      '<title>Demo · IdMagic ドキュメント</title>',
    )
    expect(result.files['docs/modules/demo/index.html']).toContain('>IdMagic ドキュメント</a>')
  })

  it('closes top-level sections on the landing page and opens only the current section elsewhere', () => {
    const result = site()
    const top = sidebar(result.files['index.html'])

    expect(
      [...top.matchAll(/<details class="nav-section"><summary>(?:<a[^>]*>)?([^<]+)/g)].map(
        (match) => match[1],
      ),
    ).toEqual([
      '要件文書',
      '全体設計文書',
      'モジュール設計文書',
      '開発文書',
      '運用文書',
      'リファレンス',
      'フォーマット',
    ])
    expect(top).not.toContain('<details class="nav-section" open>')

    const module = sidebar(result.files['docs/modules/demo/index.html'])
    expect(module.match(/<details class="nav-section" open>/g)).toHaveLength(1)
    expect(module).toContain('<details class="nav-section" open><summary>')
  })

  // 地の文を主役に置く体裁なので、枠と影で本文を囲まず、階層は字下げで示す。
  it('sets the body on the page background and shows hierarchy by indent alone', () => {
    const css = site().assets['site.css'] ?? ''

    expect(css).toContain('--measure:')
    expect(css).not.toMatch(/\.document[^{]*\{[^}]*box-shadow/)
    expect(css).not.toMatch(/\.nav-tree\s*(?:ul)?\{[^}]*border-left/)
    expect(css).toContain('.nav-tree ul{margin:0;padding:0 0 0 18px;list-style:none}')
    // 葉の頭は、兄弟の枝が持つ開閉記号の幅だけ下げてそろえる。
    expect(css).toContain('.nav-item>.nav-link{padding-left:26px}')
    // 子を持つかどうかは文書の性質ではないので、名札の色と太さには出さない。
    expect(css).not.toMatch(/\.nav-branch>\.nav-link[^{]*\{[^}]*(?:color|font-weight)/)
    expect(css).toContain('.page-toc')
    expect(css).toContain('.page-toc a[aria-current=location]')
  })

  /** 色付けは生成時に済ませ、閲覧時にスクリプトを要しない。言語のないブロックは原文のまま置く。 */
  it('colors code blocks by their declared language when the site is built', () => {
    const result = renderDocumentationSite({
      documents: [
        rootDocument,
        developmentDocument,
        {
          path: 'docs/development/release.md',
          source: [
            '# リリース',
            '',
            '```bash',
            'mise run verify # 全体を検査する',
            '```',
            '',
            '```console',
            '$ mise run check-rule -- links',
            '```',
            '',
            '```',
            'if <plain>',
            '```',
            '',
          ].join('\n'),
        },
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })
    const page = result.files['docs/development/release.html'] ?? ''

    expect(page).toContain('<code class="hljs language-bash">')
    expect(page).toContain('<span class="hljs-comment"># 全体を検査する</span>')
    // 外部コマンドの名前にも印を付ける。bash の文法だけでは `mise` の行に色が付かない。
    expect(page).toContain('<span class="hljs-title function_">mise</span> run verify')
    expect(page).toContain('<code class="hljs language-console">')
    expect(page).toContain('<span class="hljs-meta prompt_">$ </span>')
    expect(page).toContain('<pre><code>if &lt;plain&gt;\n</code></pre>')
    expect(page).not.toContain('highlight.min.js')
    expect(result.assets['site.css']).toContain('.hljs-comment')
  })

  it('uses the full reference width without Swagger UI wrapper padding', () => {
    const css = site().assets['site.css']

    expect(css).toContain('.swagger-shell .swagger-ui .wrapper{max-width:none;padding-inline:0}')
    expect(css).toMatch(/main:has\(\.swagger-shell\)\{[^}]*max-width:none/)
  })

  /**
   * Swagger UI 5.x は内部参照でも `baseDoc` の URI を取得して解決するため、`file://` で開いた
   * 生成物では解決できない。参照を残さなければ取得が起きないので、組み立て時に展開して渡す。
   */
  it('hands Swagger UI a document with no reference left to resolve', () => {
    const result = renderDocumentationSite({
      documents: [rootDocument, moduleDocument],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {
        paths: {
          '/things': {
            get: {
              operationId: 'ListThings',
              tags: ['Demo'],
              responses: { '200': { schema: { $ref: '#/components/schemas/Thing' } } },
            } as never,
          },
        },
        components: {
          schemas: {
            Thing: {
              type: 'object',
              properties: {
                child: { $ref: '#/components/schemas/Thing' },
                name: { type: 'string' },
              },
            },
          },
        },
      },
      models: [],
      moduleTags: { demo: ['Demo'] },
    })
    const page = result.files['api/index.html'] ?? ''

    expect(page).toContain('SwaggerUIBundle({spec:specification')
    expect(page).not.toContain('URL.createObjectURL(new Blob(')
    expect(page).not.toContain('url:"../openapi/example.openapi.json"')
    // 展開した節は元のモデル名を `$$ref` で保つ。
    expect(page).toContain('"$$ref":"#/components/schemas/Thing"')
    // 自分自身へ戻る参照だけは打ち切る。展開できないまま残すと解決の取得が起きる。
    expect(page).toContain('Thing と同じ形の入れ子。')
    expect(page).not.toContain('"$ref":')
    // 生の JSON を読みたいときの導線は残す。
    expect(page).toContain('href="../openapi/example.openapi.json"')
  })

  it('keeps a glossary term on one line', () => {
    expect(site().files['docs/modules/demo/glossary.html']).toContain('<table class="term-table">')
    expect(site().assets['site.css']).toContain(
      '.term-table tbody tr>:first-child{white-space:nowrap}',
    )
  })

  // 表の 1 列目は、ほぼすべての表で行を識別する語である。見出しのセルにすると、
  // 読み手は行の鍵を見た目で拾え、支援技術も行の見出しとして読み上げる。
  it('marks the first cell of each table row as the row heading', () => {
    const page = site().files['docs/development/release.html'] ?? ''

    expect(page).toContain('<th scope="row" class="row-key">カナリア</th>')
    expect(page).toContain('<th scope="col">段階</th>')
    // 長い行の鍵は折り返しを許す。折り返さないと説明の列が潰れる。
    expect(page).toContain(
      '<th scope="row">段階的な展開に続けて全体へ広げるまでの長い名前の段階</th>',
    )
    // 一列の表は行の見出しと値を分けない。
    expect(page).toContain('<td>一列の表</td>')
    // 1 列目の背景色、`code` の枠を外す表示は、ページの配色から浮くか目立たなくなったので採らない。
    // 行の鍵の列は、2 列目との間の縦線で区切る。
    const css = site().assets['site.css'] ?? ''
    expect(css).toContain('tbody th[scope=row]{font-weight:600;border-right:1px solid var(--line)}')
    expect(css).toContain('tbody th[scope=row]+td{padding-left:14px}')
    expect(css).not.toContain('tbody th[scope=row] code')
    expect(css).not.toContain('--row-key')
    expect(css).toContain('th.row-key{white-space:nowrap}')
  })

  // `LOGGED` のような列挙値だけのセルは、説明の文と見分けられるようラベルにする。
  it('shows a cell holding only one code span as a label', () => {
    const page = site().files['docs/development/release.html'] ?? ''

    expect(page).toContain('<td class="label-cell"><code>LOGGED</code></td>')
    expect(page).not.toContain('<td class="label-cell">一部の利用者へ')
    expect(site().assets['site.css']).toContain('.label-cell code{')
  })

  // 一覧はリファレンスとカタログに一つだけ置き、モジュールのページは絞り込んだ位置へ案内する。
  it('leads from a module to its own operations and models without copying them', () => {
    const result = site()
    const page = result.files['docs/modules/demo/index.html'] ?? ''

    expect(page).toContain('API と型')
    expect(page).toContain('href="../../../api/index.html?tag=Demo"')
    expect(page).toContain('href="../../../models/index.html#module-demo"')
    expect(page).not.toContain('List things')
    expect(page).not.toContain('href="../../../models/example-demo-internalrecord.html"')
    expect(result.files['models/index.html']).toContain('<h2 id="module-demo">Demo</h2>')
  })

  /**
   * 見出しは日本語で書く。markdown-it はリンクの href を百分率符号化して渡すので、
   * 断片をそのまま綴りに直すと、見出し側の綴りと一致しない別名を指すことになる。
   */
  it('resolves a cross-document link whose fragment is a Japanese heading', () => {
    const result = renderDocumentationSite({
      documents: [
        rootDocument,
        {
          path: 'docs/requirements/functional.md',
          source:
            '# 用語集\n\n目標は [品質要求](../requirements/quality.md#可用性の目標) が定める。\n',
        },
        {
          path: 'docs/requirements/quality.md',
          source: '# 品質要求\n\n## 可用性の目標\n\n目標値。\n',
        },
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })

    expect(result.files['docs/requirements/quality.html']).toContain(
      'id="whole-system-requirements-quality-md-可用性の目標"',
    )
    expect(result.files['docs/requirements/functional.html']).toContain(
      'href="quality.html#whole-system-requirements-quality-md-可用性の目標"',
    )
  })

  it('Markdown の句読点を除いた見出しアンカーから生成ページの節へ到達する', () => {
    const result = renderDocumentationSite({
      documents: [
        rootDocument,
        {
          path: 'docs/requirements/functional.md',
          source: '# 用語集\n\n[標準](standards.md#oauth-20)\n',
        },
        {
          path: 'docs/requirements/standards.md',
          source: '# 標準仕様\n\n## OAuth 2.0\n\n規範。\n',
        },
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })
    expect(result.files['docs/requirements/functional.html']).toContain(
      'href="standards.html#whole-system-requirements-standards-md-oauth-2-0"',
    )
  })

  /** リポジトリでは読めるディレクトリへの参照が、生成サイトでは行き先を失う。 */
  it('sends a directory link to that directory index page', () => {
    const result = renderDocumentationSite({
      documents: [
        {
          path: 'docs/README.md',
          source: '# システム文書\n\n[設計](design/)と[要求](requirements/)を読む。\n',
        },
        designDocument,
        requirementsIndexDocument,
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })
    const page = result.files['index.html'] ?? ''

    expect(page).toContain('href="docs/design/index.html"')
    expect(page).toContain('href="docs/requirements/index.html"')
    expect(page).not.toContain('href="design/"')
  })

  /** リポジトリでは一次情報の TypeSpec を、生成サイトではそこから作ったリファレンスを開く。 */
  it('sends a link to the TypeSpec entry point to the reference index', () => {
    const result = renderDocumentationSite({
      documents: [
        {
          path: 'docs/README.md',
          source: '# システム文書\n\n[リファレンス](../spec/idmagic/main.tsp)を読む。\n',
        },
        {
          path: 'docs/requirements/README.md',
          source: '# 要件\n\n[API](../../spec/idmagic/main.tsp)\n',
        },
      ],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: {},
      models: [],
    })

    expect(result.files['index.html']).toContain('href="reference/index.html"')
    expect(result.files['docs/requirements/index.html']).toContain(
      'href="../../reference/index.html"',
    )
  })

  describe('schema reference', () => {
    const tenants: SchemaReferenceTable = {
      name: 'tenants',
      area: 'テナント、利用者',
      owner: 'Demo',
      kind: 'LOGGED',
      tenantId: 'なし',
      role: 'テナントそのもの。`realm` を記録する',
      columns: [
        { name: 'id', type: 'uuid', nullable: false },
        { name: 'endpoint_style', type: 'text', nullable: false, default: "'path'::text" },
        {
          name: 'search_text',
          type: 'text',
          nullable: true,
          generated: 'GENERATED ALWAYS AS lower(x) STORED',
        },
      ],
      indexes: [
        {
          name: 'tenants_pkey',
          definition: 'CREATE UNIQUE INDEX tenants_pkey ON public.tenants USING btree (id)',
        },
      ],
      constraints: [{ name: 'tenants_pkey', kind: 'PRIMARY KEY', definition: 'PRIMARY KEY (id)' }],
      triggers: [],
      references: [],
      referencedBy: [],
    }
    const key = {
      table: 'users',
      columns: ['tenant_id'],
      parentTable: 'tenants',
      parentColumns: ['id'],
      parentCardinality: 'exactly_one' as const,
      cardinality: 'zero_or_more' as const,
      definition: 'FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE',
    }
    const users: SchemaReferenceTable = {
      ...tenants,
      name: 'users',
      area: '流量制御',
      owner: '共通基盤',
      tenantId: '非キーカラム',
      role: '利用者',
      columns: [{ name: 'tenant_id', type: 'uuid', nullable: false }],
      indexes: [],
      constraints: [],
      references: [key],
    }
    const render = () =>
      renderDocumentationSite({
        documents: [
          {
            path: 'docs/README.md',
            source: '# システム文書\n\n[スキーマ](../infra/schema/schema.json)\n',
          },
          {
            path: 'docs/design/data/database.md',
            source:
              '# データベース設計\n\n## スキーマの読み方\n\n### テナント、利用者\n\n表。\n\n### 流量制御\n\n表。\n',
          },
          moduleDocument,
        ],
        repositoryRoot: '/repo',
        outputDirectory: '/repo/site',
        openapiFileName: 'example.openapi.json',
        openapi: {},
        models: [],
        schema: [users, { ...tenants, referencedBy: [key] }],
      })

    it('groups the tables by the design areas in the order the design lists them', () => {
      const result = render()
      const index = result.files['schema/index.html'] ?? ''

      expect(index.indexOf('<h2 id="area-流量制御">流量制御</h2>')).toBeGreaterThan(-1)
      expect(index.indexOf('<h2 id="area-流量制御">')).toBeLessThan(
        index.indexOf('<h2 id="area-テナント-利用者">テナント、利用者</h2>'),
      )
      expect(index).toContain('href="../docs/design/data/database.html#')
      expect(index).toContain(
        '<a data-site-link href="tenants.html"><code>tenants</code></a></th><td><a data-site-link href="../docs/modules/demo/index.html">Demo</a></td><td>テナントそのもの。<code>realm</code> を記録する</td>',
      )
      expect(index).toContain('<code>users</code></a></th><td>共通基盤</td>')
      expect(result.files['index.html']).toContain('href="schema/index.html"')
      expect(result.files['reference/index.html']).toContain('物理スキーマのテーブル 2 個')
    })

    it('renders a table page with columns, constraints, indexes, both directions of keys, and its diagram', () => {
      const result = render()
      const page = result.files['schema/tenants.html'] ?? ''

      expect(page).toContain('href="../docs/modules/demo/index.html">Demo</a>')
      expect(page).toContain('href="../docs/design/data/database.html#')
      expect(page).toContain(
        'href="index.html#area-テナント-利用者">スキーマリファレンス</a>へ戻る',
      )
      expect(page).toContain(
        '<code>endpoint_style</code></th><td><code>text</code></td><td><span class="required">NOT NULL</span></td><td><code>&#39;path&#39;::text</code>',
      )
      expect(page).toContain(
        '<code>search_text</code></th><td><code>text</code></td><td><span class="muted">—</span></td><td><code>GENERATED ALWAYS AS lower(x) STORED</code>',
      )
      expect(page).toContain('<th scope="col">デフォルト値または生成式</th>')
      expect(page).toContain('<td><span class="kind">PRIMARY KEY</span></td>')
      expect(result.files['schema/users.html']).toContain('href="index.html#area-流量制御"')
      expect(page).toContain('<h2>制約</h2>')
      expect(page).toContain('<h2>索引</h2>')
      expect(page).not.toContain('<h2>トリガー</h2>')
      expect(page).not.toContain('<h2>参照先</h2>')
      expect(page).toContain('<h2>参照元</h2>')
      expect(page).toContain('<a data-site-link href="users.html"><code>users</code></a>')
      expect(page).toContain('tenants ||--o{ users : &quot;tenant_id&quot;')
      expect(result.files['schema/users.html']).toContain('<h2>参照先</h2>')
      expect(result.mermaidSources).toHaveLength(2)
    })
  })

  it('renders doc comments as the Markdown they are written in', () => {
    const result = renderDocumentationSite({
      documents: [rootDocument, moduleDocument],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: { paths: {} },
      models: [
        {
          ...models[0]!,
          doc: 'Expires at `expires_at`.',
          properties: [
            {
              name: 'id',
              type: 'string',
              optional: false,
              doc: 'Paired with `expires_at`.',
              constraints: [],
              references: [],
            },
          ],
          members: [{ name: 'ready', value: '"ready"', doc: 'Set once `expires_at` passes.' }],
        },
      ],
    })
    const page = result.files['models/example-demo-internalrecord.html'] ?? ''

    expect(page).toContain('Expires at <code>expires_at</code>.')
    expect(page).toContain('Paired with <code>expires_at</code>.')
    expect(page).toContain('Set once <code>expires_at</code> passes.')
    expect(result.files['models/index.html']).toContain('Expires at <code>expires_at</code>.')
  })

  it('explains undocumented model properties from their established field meaning', () => {
    const result = renderDocumentationSite({
      documents: [rootDocument, moduleDocument],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: { paths: {} },
      models: [
        {
          ...models[0]!,
          properties: [
            {
              name: 'tenantId',
              type: 'string',
              optional: false,
              constraints: [],
              references: [],
            },
          ],
        },
      ],
    })
    const page = result.files['models/example-demo-internalrecord.html'] ?? ''

    expect(page).toContain('対象テナントの識別子。')
    expect(page).not.toContain('説明なし')
  })

  it('rejects unclassified operations', () => {
    expect(() =>
      renderDocumentationSite({
        documents: [rootDocument],
        repositoryRoot: '/repo',
        outputDirectory: '/repo/site',
        openapiFileName: 'example.openapi.json',
        openapi: { paths: { '/things': { get: { operationId: 'ListThings' } } } },
        models: [],
      }),
    ).toThrow('has no owning module tag')
  })

  it('escapes model and OpenAPI content', () => {
    const result = renderDocumentationSite({
      documents: [rootDocument],
      repositoryRoot: '/repo',
      outputDirectory: '/repo/site',
      openapiFileName: 'example.openapi.json',
      openapi: { info: { title: '</script><script>bad()</script>' }, paths: {} },
      models: [
        {
          ...models[0]!,
          name: 'Example.Demo.Escaped',
          shortName: 'Escaped',
          doc: '<img src=x onerror=bad()>',
        },
      ],
    })
    expect(result.files['api/index.html']).not.toContain('</script><script>bad()')
    expect(result.files['models/example-demo-escaped.html']).toContain(
      '&lt;img src=x onerror=bad()&gt;',
    )
  })
})

describe('site layout and diagram viewer', () => {
  // 段落は読みやすい行長に留め、表と図とコードブロックだけが広い画面の幅を使う。
  it('lets tables, diagrams and code use a wider column than prose', () => {
    const css = site().assets['site.css'] ?? ''

    expect(css).toMatch(/--measure:960px/)
    expect(css).toMatch(/--wide:1400px/)
    expect(css).toMatch(
      /\.page\{[^}]*grid-template-columns:minmax\(0,var\(--wide\)\) minmax\(0,var\(--toc\)\)/,
    )
    expect(css).toMatch(/\.document>:is\([^)]*\bp\b[^)]*\)\{max-width:var\(--measure\)\}/)
    expect(css).not.toMatch(
      /\.document>:is\([^)]*(?:table|pre|diagram-shell)[^)]*\)\{max-width:var\(--measure\)\}/,
    )
  })

  // Mermaid の C4 図は関係の線とラベルを既定色 #444444 の属性で描き、テーマ変数を読まないため、
  // 暗色の背景に沈む。既定色のものだけをサイトの色へ置き換え、図で指定した色は残す。
  it('draws C4 relations left in the default color with the site line and text colors', () => {
    const css = site().assets['site.css'] ?? ''

    expect(css).toContain(
      ':is(.diagram-shell .mermaid,.diagram-canvas) svg[aria-roledescription=c4] [stroke="#444444"]{stroke:var(--diagram-line)}',
    )
    expect(css).toContain(
      ':is(.diagram-shell .mermaid,.diagram-canvas) svg[aria-roledescription=c4] text[fill="#444444"]{fill:var(--text)}',
    )
    expect(css).not.toMatch(/svg\[aria-roledescription=c4\] (?:line|path|text)\{/)
  })

  it('puts an enlarge button on every diagram', () => {
    const html = site().files['index.html'] ?? ''

    expect(html).toContain(
      '<div class="diagram-shell"><button type="button" class="diagram-zoom" data-diagram-zoom>拡大表示</button><pre class="mermaid">',
    )
  })

  /** Mermaid が描いた後の DOM を用意し、site.js を読み込ませる。 */
  const loadDiagramPage = () => {
    const window = new Window({ url: 'https://docs.example/index.html' })
    const document = window.document
    document.body.innerHTML =
      '<main><div class="diagram-shell"><button type="button" class="diagram-zoom" data-diagram-zoom>拡大表示</button>' +
      '<pre class="mermaid"><svg id="mermaid-0" viewBox="0 0 800 400" style="max-width: 800px;" width="100%"><marker id="mermaid-0_arrow"></marker><path marker-end="url(#mermaid-0_arrow)"></path></svg></pre></div></main>'
    new Function('window', 'document', site().assets['site.js'] ?? '')(window, document)
    window.dispatchEvent(new window.Event('DOMContentLoaded'))
    /** 存在しなければテストの前提が崩れているので、その場で失敗させる。 */
    const element = <T>(
      root: { querySelector: (selector: string) => unknown },
      selector: string,
    ) => {
      const found = root.querySelector(selector)
      if (!found) throw new Error(`missing ${selector}`)
      return found as T
    }
    return { document, element }
  }

  // Mermaid の C4 図は配置の幅を閲覧者の画面幅から決め、要素の周りに大きな余白を残す。
  // 余白ごと本文の幅へ縮めると文字が読めない大きさになるため、描画後に表示範囲を中身へ合わせる。
  it('crops a rendered C4 diagram to its drawing and leaves other diagrams as Mermaid sized them', async () => {
    const window = new Window({ url: 'https://docs.example/index.html' })
    const document = window.document
    document.body.innerHTML =
      '<main><div class="diagram-shell"><pre class="mermaid"><svg id="c4" aria-roledescription="c4" viewBox="0 -10 1428 1175" style="max-width: 1428px;" width="100%"></svg></pre></div>' +
      '<div class="diagram-shell"><pre class="mermaid"><svg id="flow" aria-roledescription="flowchart-v2" viewBox="0 0 800 400" style="max-width: 800px;" width="100%"></svg></pre></div></main>'
    const drawing = { x: 175, y: 240, width: 900, height: 600 }
    for (const svg of document.querySelectorAll('svg')) {
      Object.assign(svg, { getBBox: () => drawing })
    }
    let rendered = Promise.resolve()
    Object.assign(window, {
      mermaid: {
        initialize: () => {},
        run: () => {
          rendered = Promise.resolve()
          return rendered
        },
      },
    })
    new Function('window', 'document', site().assets['site.js'] ?? '')(window, document)
    window.dispatchEvent(new window.Event('DOMContentLoaded'))
    await rendered
    await Promise.resolve()

    const c4 = document.querySelector('#c4')
    expect(c4?.getAttribute('viewBox')).toBe('159 224 932 632')
    expect(c4?.getAttribute('style')).toContain('max-width: 932px')
    const flow = document.querySelector('#flow')
    expect(flow?.getAttribute('viewBox')).toBe('0 0 800 400')
    expect(flow?.getAttribute('style')).toContain('max-width: 800px')
  })

  // C4 図は一行に並べる幅を screen.availWidth から決めるので、狭い画面では一列に崩れる。
  it('lays out diagrams at a fixed screen width and restores the screen afterwards', async () => {
    const window = new Window({ url: 'https://docs.example/index.html' })
    const document = window.document
    document.body.innerHTML =
      '<main><div class="diagram-shell"><pre class="mermaid"></pre></div></main>'
    const viewerWidth = window.screen.availWidth
    let widthWhileRendering = 0
    let rendered = Promise.resolve()
    Object.assign(window, {
      mermaid: {
        initialize: () => {},
        run: () => {
          widthWhileRendering = window.screen.availWidth
          rendered = Promise.resolve()
          return rendered
        },
      },
    })
    new Function('window', 'document', site().assets['site.js'] ?? '')(window, document)
    window.dispatchEvent(new window.Event('DOMContentLoaded'))
    await rendered
    await Promise.resolve()
    await Promise.resolve()

    expect(widthWhileRendering).toBe(1600)
    expect(viewerWidth).not.toBe(1600)
    expect(window.screen.availWidth).toBe(viewerWidth)
  })

  it('opens the rendered diagram in a full-screen dialog without duplicating its ids', () => {
    const { document, element } = loadDiagramPage()

    element<HTMLButtonElement>(document, '[data-diagram-zoom]').click()

    const dialog = element<HTMLDialogElement>(document, 'dialog.diagram-viewer')
    expect(dialog.hasAttribute('open')).toBe(true)
    expect(dialog.querySelector('svg#mermaid-0')).not.toBeNull()
    // 図を複製すると、マーカーを指す url(#...) が元の図の要素へ解決されてしまう。
    expect(document.querySelectorAll('[id="mermaid-0"]')).toHaveLength(1)
    expect(document.querySelectorAll('[id="mermaid-0_arrow"]')).toHaveLength(1)
    expect(dialog.textContent).toContain('拡大')
    expect(dialog.textContent).toContain('縮小')
    expect(dialog.textContent).toContain('全体表示')
    expect(dialog.textContent).toContain('閉じる')
  })

  it('zooms with the toolbar and returns the diagram and focus on close', () => {
    const { document, element } = loadDiagramPage()
    const button = element<HTMLButtonElement>(document, '[data-diagram-zoom]')
    button.click()
    const dialog = element<HTMLDialogElement>(document, 'dialog.diagram-viewer')
    const canvas = element<HTMLElement>(dialog, '.diagram-canvas')
    const before = canvas.style.transform

    element<HTMLButtonElement>(dialog, '[data-zoom-in]').click()
    expect(canvas.style.transform).not.toBe(before)

    element<HTMLButtonElement>(dialog, '[data-zoom-close]').click()

    expect(dialog.hasAttribute('open')).toBe(false)
    expect(document.querySelector('.diagram-shell svg#mermaid-0')).not.toBeNull()
    expect(document.querySelector('.diagram-shell svg')?.getAttribute('width')).toBe('100%')
    expect(document.activeElement).toBe(button as unknown as typeof document.activeElement)
  })
})
