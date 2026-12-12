import { afterEach, beforeEach, describe, expect, it } from 'bun:test'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { parseArgs, planReplacement, selectFiles } from './replace.ts'

describe('parseArgs', () => {
  /** srgn では `-` で始まる検索値がオプションとして解析され、記録の大半を占めた。 */
  it('-- で始まる値も、オプションの直後なら値として受け取る', () => {
    expect(parseArgs(['--old', '- [ ] T001', '--new', '--x', 'a.md'])).toEqual({
      kind: 'ok',
      options: {
        old: '- [ ] T001',
        new: '--x',
        count: undefined,
        dryRun: false,
        patterns: ['a.md'],
      },
    })
  })

  it('= で値を続ける形も受け取る', () => {
    const parsed = parseArgs(['--old=-a', '--new=b=c', '--count=2', '--dry-run', 'a.md'])
    expect(parsed).toEqual({
      kind: 'ok',
      options: { old: '-a', new: 'b=c', count: 2, dryRun: true, patterns: ['a.md'] },
    })
  })

  /** srgn は --literal-string でもバックスラッシュを解釈し、\b をバックスペースとして黙って書いた。 */
  it('バックスラッシュを解釈しない', () => {
    const parsed = parseArgs(['--old', String.raw`\b\n`, '--new', String.raw`\\`, 'a.md'])
    expect(parsed.kind === 'ok' && [parsed.options.old, parsed.options.new]).toEqual([
      String.raw`\b\n`,
      String.raw`\\`,
    ])
  })

  it('-- の後の引数は - で始まってもパターンにする', () => {
    const parsed = parseArgs(['--old', 'a', '--new', 'b', '--', '-x.md', '--dry-run'])
    expect(parsed.kind === 'ok' && parsed.options).toMatchObject({
      dryRun: false,
      patterns: ['-x.md', '--dry-run'],
    })
  })

  it.each([
    [['--new', 'b', 'a.md'], '--old is required'],
    [['--old', 'a', 'a.md'], '--new is required'],
    [['--old', 'a', '--new', 'b'], 'at least one path or glob is required'],
    [['--old', '', '--new', 'b', 'a.md'], '--old must not be empty'],
    [['--old', 'a', '--new', 'a', 'a.md'], '--old and --new are identical'],
    [['--old', 'a', '--new', 'b', '--count', '0', 'a.md'], '--count must be a positive integer'],
    [['--old', 'a', '--new', 'b', '--count', 'x', 'a.md'], '--count must be a positive integer'],
    [['--old', 'a', '--new', 'b', '--glob', 'a.md'], 'unknown option: --glob'],
    [['--old', 'a', '--new', 'b', 'a.md', '--count'], '--count needs a value'],
    [['--old', 'a', '--old', 'c', '--new', 'b', 'a.md'], '--old given more than once'],
  ])('誤った引数 %j を「%s」で拒否する', (argv, message) => {
    expect(parseArgs(argv)).toEqual({ kind: 'usage', message })
  })
})

describe('selectFiles', () => {
  const candidates = [
    '.agents/skills/a/SKILL.md',
    'AGENTS.md',
    'docs/a.md',
    'docs/sub/b.md',
    'go.mod',
  ]
  const directories = new Set(['.agents', '.agents/skills', 'docs', 'docs/sub'])
  const select = (patterns: string[]) =>
    selectFiles({
      candidates,
      patterns,
      root: '/repo',
      isDirectory: (path) => directories.has(path),
    })

  /** srgn の --glob は隠しディレクトリーに一致せず、一部のファイルだけを変えた。 */
  it('隠しディレクトリーのファイルにも glob が一致する', () => {
    expect(select(['**/*.md'])).toEqual({
      kind: 'ok',
      files: ['.agents/skills/a/SKILL.md', 'AGENTS.md', 'docs/a.md', 'docs/sub/b.md'],
    })
  })

  it('複数のパターンの和を重複なく返す', () => {
    expect(select(['docs/*.md', 'docs/**', 'go.mod'])).toEqual({
      kind: 'ok',
      files: ['docs/a.md', 'docs/sub/b.md', 'go.mod'],
    })
  })

  /** srgn の --glob は絶対パスに一致しなかった。 */
  it('リポジトリ内の絶対パスを根からの相対にする', () => {
    expect(select(['/repo/docs/sub/b.md', '/repo/.agents/**/*.md'])).toEqual({
      kind: 'ok',
      files: ['.agents/skills/a/SKILL.md', 'docs/sub/b.md'],
    })
  })

  it('ディレクトリーはその下のすべてのファイルにする', () => {
    expect(select(['docs/', './.agents'])).toEqual({
      kind: 'ok',
      files: ['.agents/skills/a/SKILL.md', 'docs/a.md', 'docs/sub/b.md'],
    })
  })

  it('ファイルに一致しないパターンを名指して失敗する', () => {
    expect(select(['docs/*.md', 'missing/**', '/elsewhere/a.md'])).toEqual({
      kind: 'unmatched',
      patterns: ['missing/**', '/elsewhere/a.md'],
    })
  })
})

describe('planReplacement', () => {
  it('ファイルごとに件数と一致の始まる行を数え、置換後の内容を作る', () => {
    const plan = planReplacement(
      [
        { path: 'a.md', content: '- [ ] T001\nx\n- [ ] T002 - [ ] T003\n' },
        { path: 'b.md', content: 'nothing\n' },
      ],
      '- [ ]',
      '- [x]',
    )
    expect(plan).toEqual([
      {
        path: 'a.md',
        count: 3,
        lines: [1, 3, 3],
        content: '- [x] T001\nx\n- [x] T002 - [x] T003\n',
      },
    ])
  })

  it('一致を左から重ならずに数える', () => {
    expect(planReplacement([{ path: 'a', content: 'aaaa\naaa' }], 'aa', 'b')).toEqual([
      { path: 'a', count: 3, lines: [1, 1, 2], content: 'bb\nba' },
    ])
  })

  it('置換値の $ を特殊な形として扱わない', () => {
    expect(planReplacement([{ path: 'a', content: 'x' }], 'x', "$&$1$'")[0]?.content).toBe("$&$1$'")
  })
})

describe('main', () => {
  const main = resolve(import.meta.dir, 'main.ts')
  let repo: string

  const git = (...args: string[]) => Bun.spawnSync(['git', ...args], { cwd: repo })
  const run = (...args: string[]) => {
    const result = Bun.spawnSync(['bun', 'run', main, ...args], {
      cwd: repo,
      stdout: 'pipe',
      stderr: 'pipe',
    })
    return {
      code: result.exitCode,
      stdout: result.stdout.toString(),
      stderr: result.stderr.toString(),
    }
  }
  const read = (path: string) => readFileSync(join(repo, path), 'utf8')

  beforeEach(() => {
    repo = mkdtempSync(join(tmpdir(), 'replace-text-'))
    git('init', '-q')
    mkdirSync(join(repo, '.agents'))
    mkdirSync(join(repo, 'ignored'))
    writeFileSync(join(repo, '.gitignore'), 'ignored/\n')
    writeFileSync(join(repo, 'a.md'), '- [ ] T001\n- [ ] T002\n')
    writeFileSync(join(repo, '.agents/b.md'), 'see - [ ] T001\n')
    writeFileSync(join(repo, 'ignored/c.md'), '- [ ] T001\n')
  })

  afterEach(() => rmSync(repo, { recursive: true, force: true }))

  it('置換して、ファイルごとの件数と行を表示する', () => {
    const result = run('--old', '- [ ] T001', '--new', '- [x] T001', '--count', '2', '**/*.md')
    expect(result).toEqual({
      code: 0,
      stdout: '.agents/b.md: 1 (line 1)\na.md: 1 (line 1)\nreplaced 2 occurrences in 2 files\n',
      stderr: '',
    })
    expect([read('a.md'), read('.agents/b.md'), read('ignored/c.md')]).toEqual([
      '- [x] T001\n- [ ] T002\n',
      'see - [x] T001\n',
      '- [ ] T001\n',
    ])
  })

  it('--dry-run では書き込まない', () => {
    const result = run('--dry-run', '--old', 'T00', '--new', 'T10', 'a.md')
    expect(result).toEqual({
      code: 0,
      stdout: 'a.md: 2 (lines 1, 2)\nwould replace 2 occurrences in 1 file\n',
      stderr: '',
    })
    expect(read('a.md')).toBe('- [ ] T001\n- [ ] T002\n')
  })

  /** 一部のファイルだけを変えて成功すると、エージェントは誤りに気づかない。 */
  it('件数が期待と違えば、どのファイルも書き換えない', () => {
    const result = run('--old', 'T001', '--new', 'T009', '--count', '1', '**/*.md')
    expect(result).toEqual({
      code: 1,
      stdout: '.agents/b.md: 1 (line 1)\na.md: 1 (line 1)\n',
      stderr: 'expected 1 occurrence but found 2; nothing was written\n',
    })
    expect([read('a.md'), read('.agents/b.md')]).toEqual([
      '- [ ] T001\n- [ ] T002\n',
      'see - [ ] T001\n',
    ])
  })

  it('一致が 0 件なら失敗する', () => {
    expect(run('--old', 'absent', '--new', 'x', '**/*.md')).toEqual({
      code: 1,
      stdout: '',
      stderr: 'no occurrence of --old in 2 files; nothing was written\n',
    })
  })

  it('ファイルに一致しないパターンがあれば、ほかのファイルも書き換えない', () => {
    expect(run('--old', 'T001', '--new', 'T009', 'a.md', 'ignored/c.md')).toEqual({
      code: 1,
      stdout: '',
      stderr:
        'no file matches: ignored/c.md (only files in the repository that git does not ignore are selected); nothing was written\n',
    })
    expect(read('a.md')).toBe('- [ ] T001\n- [ ] T002\n')
  })

  it('誤った引数では使い方を表示して終了コード 2 で止まる', () => {
    const result = run('--old', 'a', 'a.md')
    expect(result.code).toBe(2)
    expect(result.stderr).toStartWith('--new is required\nusage: mise run replace-text --')
  })
})
