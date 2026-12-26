import { describe, expect, it } from 'bun:test'
import { resolve } from 'node:path'
import { directTasks, parseMiseTasks } from '../src/verification-tasks.ts'

type MiseConfig = {
  tools?: Record<string, unknown>
  env?: Record<string, unknown>
  tasks?: Record<string, { depends?: string[]; run?: unknown; tools?: Record<string, unknown> }>
}

const root = resolve(import.meta.dir, '../../..')
const config = Bun.TOML.parse(await Bun.file(resolve(root, 'mise.toml')).text()) as MiseConfig
const packageManagers = await Promise.all(
  ['idmagic/frontend', 'mcpgateway/frontend'].map(async (directory) => {
    const manifest = await Bun.file(resolve(root, directory, 'package.json')).json()
    return (manifest as { packageManager?: string }).packageManager
  }),
)
const dockerfile = await Bun.file(resolve(root, 'idmagic/frontend/Dockerfile')).text()
const miseToml = await Bun.file(resolve(root, 'mise.toml')).text()
const tasks = parseMiseTasks(miseToml)
const members = (name: string) => directTasks(tasks, name)

describe('mise operational tool boundary', () => {
  it('does not provision PostgreSQL client tools', () => {
    expect(config.tools?.postgres).toBeUndefined()
    expect(Object.keys(config.env ?? {}).filter((name) => name.startsWith('POSTGRES_'))).toEqual([])
    for (const task of Object.values(config.tasks ?? {})) {
      expect(task.tools?.postgres).toBeUndefined()
    }
  })
})

describe('mise generated OpenAPI dependencies', () => {
  it('compiles the specification before every parallel verification consumer', () => {
    for (const task of ['check', 'check-spec', 'check-contract', 'check-rule']) {
      expect(config.tasks?.[task]?.depends).toContain('compile-spec')
    }
  })
})

describe('mise dependency audit boundary', () => {
  const auditDependencies = String(config.tasks?.['audit-dependencies']?.run ?? '')

  /** 引数の値まで取り出す。部分一致だと `tools/bun.lock.disabled` のような取り違えを通す。 */
  const flagValues = (name: string) =>
    [...auditDependencies.matchAll(new RegExp(`--${name}=(\\S+)`, 'g'))].map(
      (match) => match[1] ?? '',
    )

  /** 対象は列挙するので、依存定義を足したときに列挙へ加え忘れると、その依存は走査されない。 */
  it('names every lockfile the repository owns, and only those', () => {
    const owned = Bun.spawnSync(['git', 'ls-files', 'go.mod', '**/go.mod', '*bun.lock'], {
      cwd: root,
    })
    expect(owned.exitCode).toBe(0)
    const lockfiles = [...new Set(owned.stdout.toString().trim().split('\n'))].sort()
    expect(lockfiles).toContain('go.mod')
    expect(flagValues('lockfile').sort()).toEqual(lockfiles)
  })

  it('applies the suppression configuration the checker validates', () => {
    expect(flagValues('config')).toEqual(['osv-scanner.toml'])
  })

  /** バージョンが動くと検出も到達性の判定も動くため、可動指定やバージョン範囲を許さない。 */
  it('OSV-Scanner のバージョンを固定する', () => {
    const exactVersion = /^\d+\.\d+\.\d+$/
    expect(config.tools?.['aqua:google/osv-scanner']).toMatch(exactVersion)
  })

  /**
   * 走査は OSV への問い合わせを伴う。オフラインで verify が落ちる形にはしない。
   * verify と verify-serial は同じ一式を別の書き方で持つので、両方を見る。
   */
  it('keeps the network-dependent scans out of both offline verification suites', () => {
    for (const suite of ['verify', 'verify-serial']) {
      expect(members(suite)).not.toContain('audit-dependencies')
    }
  })
})

describe('Bun version boundary', () => {
  /**
   * Bun は三か所が同じバージョンを指して初めて再現する。mise が手元と CI の実行系を選び、
   * `packageManager` が bun install のバージョンを宣言し、Dockerfile が配信用イメージを構築する。
   * 一つだけ更新しても各所は動き続け、ずれは別のバージョンが壊れたときにしか現れない。
   */
  const declared = String(config.tools?.bun ?? '')

  it('pins an exact version rather than a range', () => {
    expect(declared).toMatch(/^\d+\.\d+\.\d+$/)
  })

  it('declares the same version in every UI package manifest', () => {
    expect(packageManagers).toEqual([`bun@${declared}`, `bun@${declared}`])
  })

  it('builds the UI container from the same version', () => {
    const buildImage = dockerfile.match(/^FROM(?: --platform=\S+)? (\S+) AS build$/m)?.[1]
    expect(buildImage).toBe(`oven/bun:${declared}-alpine`)
  })
})

describe('mise UI verification boundary', () => {
  /**
   * `verify-ui` は UI だけを触るときの入口で、`verify` はリポジトリ全体の入口である。
   * 片方にしか無い検査は、その入口を使った人にだけ通ったように見える。
   */
  const verifySuite = [...members('verify'), ...members('verify-serial')]

  it('checks dependency declarations and types from the UI entry point', () => {
    expect(config.tasks?.['check-ui-dependencies']?.run).toBeDefined()
    expect(config.tasks?.['verify-ui']?.depends).toContain('check-ui-dependencies')
    expect(config.tasks?.['verify-ui']?.depends).toContain('typecheck-ui')
  })

  it('runs every UI check of verify-ui from both repository-wide suites', () => {
    for (const task of config.tasks?.['verify-ui']?.depends ?? []) {
      expect(verifySuite).toContain(task)
    }
  })

  it('verifies the MCP Gateway console from both suites and builds it into the binary', () => {
    expect(members('verify')).toContain('verify-gateway-ui')
    expect(members('verify-serial')).toContain('verify-gateway-ui')
    for (const task of ['build-mcp-gateway', 'dev-mcp-gateway', 'test-gateway-ui-e2e'])
      expect(config.tasks?.[task]?.depends).toContain('build-gateway-ui')
  })
})

describe('mise aggregate gate reporting', () => {
  /**
   * A gate that stops at the first failure hands back one failure per run, and
   * the next one costs another full run to find. The aggregates therefore run
   * their members with `mise run -c`, which reports every member that failed.
   */
  it('runs every aggregate gate with continue-on-error', () => {
    for (const name of ['check', 'verify', 'verify-spec', 'verify-gateway-ui']) {
      expect(String(config.tasks?.[name]?.run ?? '')).toContain('mise run -c')
    }
  })

  /** 検査構成は check の内側にだけ置き、広い suite はその公開入口を一度だけ呼ぶ。 */
  it('reuses the check aggregate from the wider suites', () => {
    for (const suite of ['verify', 'verify-spec']) {
      expect(members(suite).filter((task) => task === 'check')).toEqual(['check'])
    }
  })

  it('runs the same set of gates in the parallel and serial suites', () => {
    const parallel = members('verify')
    const serial = members('verify-serial')
    expect([...new Set(parallel)].sort()).toEqual([...new Set(serial)].sort())
  })
})

describe('mise mutation testing boundary', () => {
  /** ツールの保守が止まったときに動くバージョンが残らないと、証拠の作り方ごと失われる。 */
  it('pins the mutation tool to an exact version', () => {
    expect(config.tools?.['go:github.com/ambi/gamut/cmd/gamut']).toMatch(/^\d+\.\d+\.\d+$/)
  })

  /**
   * 探索的な fuzz と同じ理由でゲートには入れない。対象と無関係な変更でも生成される変異の
   * 集合が変わるうえ、実行時間が対象パッケージではなくリポジトリ全体の大きさに比例する。
   */
  it('keeps mutation testing out of the standard gates', () => {
    for (const suite of ['check', 'verify', 'verify-serial', 'verify-full']) {
      expect(members(suite)).not.toContain('test-go-mutation')
      expect(members(suite)).not.toContain('test-go-mutation-mutant')
      expect(members(suite)).not.toContain('check-go-mutation-tool')
    }
  })
})
