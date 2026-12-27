import { expect, test } from 'bun:test'
import { mkdtemp, mkdir, writeFile, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'

const runner = resolve(import.meta.dir, 'main.ts')

test('変更操作だけに同一実行の契約テストを要求し、子のスキップと実行中の編集を拒否する', async () => {
  const root = await mkdtemp(join(tmpdir(), 'idmagic-contract-verification-'))
  try {
    for (const directory of [
      'bin',
      'docs',
      'spec/idmagic/generated/openapi',
      'idmagic/demo/handlers_http',
    ])
      await mkdir(join(root, directory), { recursive: true })
    await writeFile(join(root, 'go.mod'), 'module example\n')
    await writeFile(join(root, '.gitignore'), '.verification/\nbin/\nspec/idmagic/generated/\n')
    await mkdir(join(root, 'idmagic/demo/testdata/unavailable'), { recursive: true })
    await writeFile(
      join(root, 'idmagic/demo/testdata/unavailable/fixture_test.go'),
      'package fixture\nimport _ "example/idmagic/shared/storage/testing_postgres"\n',
    )
    const handlerPath = join(root, 'idmagic/demo/handlers_http/handler.go')
    const handler = `package demo
func Register(g *echo.Group, d Deps) {
  g.POST("/demo", d.handleCreate)
}
func (d Deps) handleCreate(c *echo.Context) error {
  return support.NoStoreJSON(c, http.StatusOK, result)
}
`
    await writeFile(handlerPath, handler)
    // 既知の解析漏れを残し、同じ実行の契約テストを求める条件を検査する。
    await mkdir(join(root, 'tools/check'), { recursive: true })
    await writeFile(
      join(root, 'tools/check/operation-drift-debt.json'),
      JSON.stringify({ contract: { gaps: ['Create response-not-a-literal'] } }),
    )
    await writeFile(
      join(root, 'spec/idmagic/generated/openapi/api.json'),
      JSON.stringify({
        paths: {
          '/demo': {
            post: {
              operationId: 'Create',
              responses: {
                '200': {
                  content: {
                    'application/json': {
                      schema: { type: 'object', properties: { id: { type: 'string' } } },
                    },
                  },
                },
              },
            },
          },
        },
      }),
    )
    for (const args of [
      ['init', '-q'],
      ['add', '.'],
      [
        '-c',
        'user.name=fixture',
        '-c',
        'user.email=fixture@example.invalid',
        'commit',
        '-qm',
        'fixture',
      ],
    ])
      expect(Bun.spawnSync(['git', ...args], { cwd: root }).exitCode).toBe(0)
    for (const scenario of ['unchanged', 'missing', 'passed', 'skipped', 'edited']) {
      await writeFile(handlerPath, scenario === 'unchanged' ? handler : `${handler}// changed\n`)
      await writeFile(
        join(root, 'idmagic/demo/handlers_http/contract_test.go'),
        `package demo
${['passed', 'skipped', 'edited'].includes(scenario) ? '//verify:operation Create: 本文と状態コード\n' : ''}func TestContract(t *testing.T) {
  t.Log("contract")
}
`,
      )
      const events = [
        { Action: 'pass', Package: 'example/idmagic/demo/handlers_http', Test: 'TestContract' },
        ...(scenario === 'skipped'
          ? [
              {
                Action: 'skip',
                Package: 'example/idmagic/demo/handlers_http',
                Test: 'TestContract/response',
              },
            ]
          : []),
        { Action: 'pass', Package: 'example/idmagic/demo/handlers_http' },
      ]
      await writeFile(
        join(root, 'bin/go'),
        `#!/bin/sh\n${scenario === 'edited' ? "printf '// during execution\\n' >> idmagic/demo/handlers_http/handler.go\n" : ''}printf '%s\\n' '${events.map((event) => JSON.stringify(event)).join('\n')}'\n`,
        { mode: 0o755 },
      )
      const child = Bun.spawn([process.execPath, runner, '--full', '--', './...'], {
        cwd: root,
        env: {
          ...process.env,
          PATH: `${join(root, 'bin')}:${process.env.PATH}`,
          VERIFICATION_BASE_REVISION: 'HEAD',
          VERIFICATION_REQUIRE_DB: '1',
        },
        stdout: 'pipe',
        stderr: 'pipe',
      })
      const [stdout, stderr, code] = await Promise.all([
        new Response(child.stdout).text(),
        new Response(child.stderr).text(),
        child.exited,
      ])
      expect(code, stdout + stderr).toBe(['unchanged', 'passed'].includes(scenario) ? 0 : 1)
      const result = await Bun.file(join(root, '.verification/go-tests.json')).json()
      expect(result.databases).toEqual([])
      expect(result.checks[0].operations[0].state).toBe('unverified')
      expect(result.changedOperations).toEqual(scenario === 'unchanged' ? [] : ['Create'])
      if (scenario === 'edited')
        expect(result.failures).toContain(
          'verification inputs changed during execution; rerun on a stable tree',
        )
    }
  } finally {
    await rm(root, { recursive: true, force: true })
  }
})

test('DB スキップは既定で失敗し、明示の許可時だけ未検証として残す', async () => {
  const root = await mkdtemp(join(tmpdir(), 'idmagic-verification-'))
  try {
    await mkdir(join(root, 'bin'))
    await mkdir(join(root, 'docs'))
    await mkdir(join(root, 'spec'))
    await mkdir(join(root, 'idmagic/demo/db_postgres'), { recursive: true })
    await writeFile(join(root, 'go.mod'), 'module example\n')
    await writeFile(join(root, '.gitignore'), '.verification/\nbin/\n')
    await writeFile(
      join(root, 'idmagic/demo/db_postgres/store_test.go'),
      `package demo
import pgtest "example/idmagic/shared/storage/testing_postgres"
//spec:covers REQ-DEMO-001: 保存の往復
func TestStore(t *testing.T) {
  pgtest.Require(t)
}
`,
    )
    const events = [
      {
        Action: 'output',
        Package: 'example/idmagic/demo/db_postgres',
        Output: 'pgtest: unavailable; skipping DB tests\n',
      },
      { Action: 'skip', Package: 'example/idmagic/demo/db_postgres', Test: 'TestStore' },
      { Action: 'pass', Package: 'example/idmagic/demo/db_postgres' },
    ]
    await writeFile(
      join(root, 'bin/go'),
      `#!/bin/sh\nprintf '%s\\n' '${events.map((event) => JSON.stringify(event)).join('\n')}'\n`,
      { mode: 0o755 },
    )
    for (const args of [
      ['init', '-q'],
      ['add', '.'],
      [
        '-c',
        'user.name=fixture',
        '-c',
        'user.email=fixture@example.invalid',
        'commit',
        '-qm',
        'fixture',
      ],
    ]) {
      expect(Bun.spawnSync(['git', ...args], { cwd: root }).exitCode).toBe(0)
    }
    for (const scenario of [
      { name: 'default', allowSkip: '', forceRequired: '', required: true },
      { name: 'allowed', allowSkip: '1', forceRequired: '', required: false },
      { name: 'zero', allowSkip: '0', forceRequired: '', required: true },
      { name: 'true', allowSkip: 'true', forceRequired: '', required: true },
      { name: 'ci', allowSkip: '1', forceRequired: '1', required: true },
      { name: 'legacy-zero', allowSkip: '', forceRequired: '0', required: true },
    ]) {
      const report = `.verification/${scenario.name}.json`
      const child = Bun.spawn(
        [process.execPath, runner, '--report', report, '--', './idmagic/demo/db_postgres'],
        {
          cwd: root,
          env: {
            ...process.env,
            PATH: `${join(root, 'bin')}:${process.env.PATH}`,
            PGTEST_ALLOW_SKIP: scenario.allowSkip,
            VERIFICATION_REQUIRE_DB: scenario.forceRequired,
          },
          stdout: 'pipe',
          stderr: 'pipe',
        },
      )
      const [stdout, stderr, code] = await Promise.all([
        new Response(child.stdout).text(),
        new Response(child.stderr).text(),
        child.exited,
      ])
      expect(code, stdout + stderr).toBe(scenario.required ? 1 : 0)
      const result = await Bun.file(join(root, report)).json()
      expect(result.requireDB).toBe(scenario.required)
      expect(result.databases[0].state).toBe('unverified')
      expect(result.tests.find((entry: { name: string }) => entry.name === 'TestStore').state).toBe(
        'skipped',
      )
      expect(result.input.revision).toMatch(/^[a-f0-9]{40}$/)
      expect(result.input.fingerprint).toMatch(/^[a-f0-9]{64}$/)
      // 完了時の照合と同じ範囲で記録しないと、内容を変えないコミットで記録が古くなる。
      expect(result.input.inputSet).toBe('test-execution')
      expect(result.changeResistance.state).toBe('not-collected')
    }
  } finally {
    await rm(root, { recursive: true, force: true })
  }
})

test('結果キャッシュから再生したパッケージを報告に分けて残し、実行ごとの識別子を渡す', async () => {
  const root = await mkdtemp(join(tmpdir(), 'idmagic-verification-cache-'))
  try {
    for (const directory of ['bin', 'docs', 'spec', 'idmagic/demo/db_postgres'])
      await mkdir(join(root, directory), { recursive: true })
    await writeFile(join(root, 'go.mod'), 'module example\n')
    await writeFile(join(root, '.gitignore'), '.verification/\nbin/\n')
    await writeFile(
      join(root, 'idmagic/demo/db_postgres/store_test.go'),
      `package demo
import pgtest "example/idmagic/shared/storage/testing_postgres"
func TestStore(t *testing.T) {
  pgtest.Require(t)
}
`,
    )
    const pkg = 'example/idmagic/demo/db_postgres'
    const plain = 'example/idmagic/demo/plain'
    const events = [
      { Action: 'run', Package: pkg, Test: 'TestStore' },
      { Action: 'pass', Package: pkg, Test: 'TestStore' },
      { Action: 'output', Package: pkg, Output: `ok  \t${pkg}\t(cached)\n` },
      { Action: 'pass', Package: pkg },
      { Action: 'skip', Package: plain, Test: 'TestOptional' },
      { Action: 'output', Package: plain, Output: `ok  \t${plain}\t(cached)\n` },
      { Action: 'pass', Package: plain },
    ]
    // 引数と実行ごとの識別子を記録し、キャッシュからの結果を返す代役。
    await writeFile(
      join(root, 'bin/go'),
      `#!/bin/sh\nprintf '%s|%s\\n' "$*" "$VERIFICATION_RUN_ID" >> "$GO_CALLS"\nprintf '%s\\n' '${events.map((event) => JSON.stringify(event)).join('\n')}'\n`,
      { mode: 0o755 },
    )
    for (const args of [
      ['init', '-q'],
      ['add', '.'],
      [
        '-c',
        'user.name=fixture',
        '-c',
        'user.email=fixture@example.invalid',
        'commit',
        '-qm',
        'fixture',
      ],
    ])
      expect(Bun.spawnSync(['git', ...args], { cwd: root }).exitCode).toBe(0)
    const calls = join(root, 'bin/go-calls.txt')
    const run = async (options: string[]) => {
      const child = Bun.spawn(
        [process.execPath, runner, ...options, '--', './idmagic/demo/db_postgres'],
        {
          cwd: root,
          env: {
            ...process.env,
            PATH: `${join(root, 'bin')}:${process.env.PATH}`,
            GO_CALLS: calls,
            PGTEST_ALLOW_SKIP: '',
            VERIFICATION_REQUIRE_DB: '',
          },
          stdout: 'pipe',
          stderr: 'pipe',
        },
      )
      const [stdout, stderr, code] = await Promise.all([
        new Response(child.stdout).text(),
        new Response(child.stderr).text(),
        child.exited,
      ])
      return { code, output: stdout + stderr }
    }

    for (const report of ['first', 'second']) {
      const { code, output } = await run(['--report', `.verification/${report}.json`])
      expect(code, output).toBe(0)
      const result = await Bun.file(join(root, `.verification/${report}.json`)).json()
      expect(result.cachedPackages).toEqual([pkg, plain])
      expect(result.command).not.toContain('-count=1')
      expect(result.databases).toEqual([{ package: pkg, state: 'verified', reasons: [] }])
      expect(
        result.tests.map((entry: { package: string; name: string; state: string }) => [
          entry.package,
          entry.name,
          entry.state,
        ]),
      ).toEqual([
        [pkg, 'TestStore', 'passed'],
        [pkg, '', 'passed'],
        [plain, 'TestOptional', 'skipped'],
        [plain, '', 'passed'],
      ])
      expect(output).toContain('cached packages: 2')
    }

    const [first, second, ...rest] = (await Bun.file(calls).text()).trim().split('\n')
    expect(rest).toEqual([])
    const ids = [first, second].map((line) => line!.split('|')[1])
    // 外部の状態に依存するテストはこの値を読み、Go の結果キャッシュの鍵を毎回変える。
    expect(ids.every((id) => /^[0-9a-f-]{36}$/.test(id!))).toBe(true)
    expect(new Set(ids).size).toBe(2)
  } finally {
    await rm(root, { recursive: true, force: true })
  }
})

test('一致必須の指定ではテストイベントがない成功を拒否し、実行済みなら結果を残す', async () => {
  const root = await mkdtemp(join(tmpdir(), 'idmagic-verification-required-test-'))
  try {
    for (const directory of ['bin', 'docs', 'spec', 'idmagic/demo'])
      await mkdir(join(root, directory), { recursive: true })
    await writeFile(join(root, 'go.mod'), 'module example\n')
    await writeFile(join(root, '.gitignore'), '.verification/\nbin/\n')
    await writeFile(
      join(root, 'idmagic/demo/demo_test.go'),
      'package demo\nfunc TestExisting(t *testing.T) {}\n',
    )
    for (const args of [
      ['init', '-q'],
      ['add', '.'],
      [
        '-c',
        'user.name=fixture',
        '-c',
        'user.email=fixture@example.invalid',
        'commit',
        '-qm',
        'fixture',
      ],
    ])
      expect(Bun.spawnSync(['git', ...args], { cwd: root }).exitCode).toBe(0)

    const pkg = 'example/idmagic/demo'
    for (const scenario of [
      {
        name: 'missing',
        required: 'TestDoesNotExist',
        events: [{ Action: 'pass', Package: pkg }],
        expectedCode: 1,
      },
      {
        name: 'matched',
        required: 'TestExisting',
        events: [
          { Action: 'pass', Package: pkg, Test: 'TestExisting' },
          { Action: 'pass', Package: pkg },
        ],
        expectedCode: 0,
      },
      {
        name: 'skipped',
        required: 'TestExisting',
        events: [
          { Action: 'skip', Package: pkg, Test: 'TestExisting' },
          { Action: 'pass', Package: pkg },
        ],
        expectedCode: 0,
      },
    ]) {
      await writeFile(
        join(root, 'bin/go'),
        `#!/bin/sh\nprintf '%s\\n' '${scenario.events.map((event) => JSON.stringify(event)).join('\n')}'\n`,
        { mode: 0o755 },
      )
      const report = `.verification/${scenario.name}.json`
      const child = Bun.spawn(
        [
          process.execPath,
          runner,
          '--require-test',
          scenario.required,
          '--report',
          report,
          '--',
          './idmagic/demo',
        ],
        {
          cwd: root,
          env: {
            ...process.env,
            PATH: `${join(root, 'bin')}:${process.env.PATH}`,
            PGTEST_ALLOW_SKIP: '',
            VERIFICATION_REQUIRE_DB: '',
          },
          stdout: 'pipe',
          stderr: 'pipe',
        },
      )
      const [stdout, stderr, code] = await Promise.all([
        new Response(child.stdout).text(),
        new Response(child.stderr).text(),
        child.exited,
      ])
      expect(code, stdout + stderr).toBe(scenario.expectedCode)
      const result = await Bun.file(join(root, report)).json()
      expect(result.requiredTestPattern).toBe(scenario.required)
      const failure = `required test pattern matched no tests: ${scenario.required}`
      if (scenario.expectedCode === 0) expect(result.failures).not.toContain(failure)
      else expect(result.failures).toContain(failure)
    }
  } finally {
    await rm(root, { recursive: true, force: true })
  }
})

test('複数のパッケージは、指定の形式によらずテストコードの大きい順に始める', async () => {
  const root = await mkdtemp(join(tmpdir(), 'idmagic-verification-order-'))
  try {
    for (const directory of ['bin', 'docs', 'spec', 'idmagic/small', 'idmagic/large'])
      await mkdir(join(root, directory), { recursive: true })
    await writeFile(join(root, 'go.mod'), 'module example\n')
    await writeFile(join(root, '.gitignore'), '.verification/\nbin/\n')
    await writeFile(join(root, 'idmagic/small/a_test.go'), 'package small\n')
    await writeFile(
      join(root, 'idmagic/large/a_test.go'),
      `package large\n${'// 大きい\n'.repeat(9)}`,
    )
    const event = JSON.stringify({ Action: 'pass', Package: 'example/idmagic/small' })
    await writeFile(
      join(root, 'bin/go'),
      `#!/bin/sh
if [ "$1" = list ]; then
  printf '%s\\n' example/idmagic/small example/idmagic/large
else
  printf '%s\\n' "$*" >> "$GO_CALLS"
  printf '%s\\n' '${event}'
fi
`,
      { mode: 0o755 },
    )
    for (const args of [
      ['init', '-q'],
      ['add', '.'],
      ['-c', 'user.name=fixture', '-c', 'user.email=fixture@example.invalid', 'commit', '-qm', 'x'],
    ])
      expect(Bun.spawnSync(['git', ...args], { cwd: root }).exitCode).toBe(0)
    const calls = join(root, 'bin/go-calls.txt')
    for (const patterns of [
      ['./...'],
      ['./idmagic/small', './idmagic/large'],
      ['example/idmagic/small', 'example/idmagic/large'],
    ]) {
      const child = Bun.spawnSync(
        [
          process.execPath,
          runner,
          '--report',
          '.verification/order.json',
          '--',
          '-race',
          ...patterns,
        ],
        {
          cwd: root,
          env: {
            ...process.env,
            PATH: `${join(root, 'bin')}:${process.env.PATH}`,
            GO_CALLS: calls,
          },
        },
      )
      expect(child.exitCode, child.stderr.toString()).toBe(0)
    }
    expect((await Bun.file(calls).text()).trim().split('\n')).toEqual(
      Array(3).fill('test -json -race example/idmagic/large example/idmagic/small'),
    )
  } finally {
    await rm(root, { recursive: true, force: true })
  }
})
