// Bun.WebView の Chrome バックエンドは、Chrome を起動するたびに `$TMPDIR` へ
// `.<乱数>-<連番>.bun-chrome` というプロファイル (`--user-data-dir`) を作り、Chrome が
// 終わっても消さない。1 つが 50 MB 前後あり、CDP での消去に失敗するたびに Chrome を
// 起動し直すので、1 実行で数十個が残る。手元では半日で 520 個、28 GB に達した。
//
// 名前は乱数なので、どの実行が作ったかは名前から分からない。そこで「生きているどの
// プロセスの引数にも現れない」ことを、もう使われていない印にする。Chrome は自分の
// プロファイルを `--user-data-dir=<path>` として引数に持つので、同時に走る別の実行の
// プロファイルは消さない。タイムアウトで打ち切られて後始末が走らなかった実行の
// プロファイルは、次の実行の開始時に回収する。
import { readdirSync, rmSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { spawnSync } from 'bun'

const PROFILE_SUFFIX = '.bun-chrome'

// Bun がディレクトリを作ってから Chrome の引数に現れるまでの間は、引数からは使用中だと
// 分からない。作られた直後のものは消さない。
export const PROFILE_GRACE_MS = 60_000

export type ProfileEntry = {
  readonly name: string
  readonly modifiedAtMs: number
}

export type LiveProcess = {
  readonly parentPid: number
  readonly args: string
}

// staleChromeProfiles は消してよいプロファイルの名前を返す。
export function staleChromeProfiles(
  entries: readonly ProfileEntry[],
  processes: readonly LiveProcess[],
  nowMs: number,
): string[] {
  return entries
    .filter(
      (entry) =>
        entry.name.endsWith(PROFILE_SUFFIX) &&
        nowMs - entry.modifiedAtMs >= PROFILE_GRACE_MS &&
        !processes.some((live) => live.args.includes(entry.name)),
    )
    .map((entry) => entry.name)
}

// liveProcesses はプロセスの一覧を返す。一覧を得られない環境 (ps のないホスト) では
// undefined を返し、呼び出し側は何も消さない。使用中かどうか分からないものは消さない。
export function liveProcesses(): LiveProcess[] | undefined {
  let listed: ReturnType<typeof spawnSync>
  try {
    listed = spawnSync(['ps', '-A', '-o', 'ppid=,args='], { stdout: 'pipe' })
  } catch {
    return undefined
  }
  if (listed.exitCode !== 0 || listed.stdout === undefined) return undefined
  return listed.stdout
    .toString()
    .split('\n')
    .map((line) => /^\s*(\d+)\s+(.*)$/.exec(line))
    .filter((match): match is RegExpExecArray => match !== null)
    .map((match) => ({ parentPid: Number(match[1]), args: match[2] ?? '' }))
}

// ownsChromeProcess は、この Bun プロセスが起動した Chrome がまだ生きているかを返す。
export function ownsChromeProcess(processes: readonly LiveProcess[]): boolean {
  return processes.some(
    (live) => live.parentPid === process.pid && live.args.includes(PROFILE_SUFFIX),
  )
}

// ownChromeProfiles は、この Bun プロセスが起動した Chrome が使っているプロファイルのパスを返す。
// 自分のものと分かっているプロファイルは、Chrome が終わった直後でも猶予を置かずに消せる。
export function ownChromeProfiles(processes: readonly LiveProcess[]): string[] {
  return processes
    .filter((live) => live.parentPid === process.pid)
    .map((live) => /--user-data-dir=(.*?\.bun-chrome)(?:\s|$)/.exec(live.args)?.[1])
    .filter((path): path is string => path !== undefined)
}

// removeStaleChromeProfiles は directory にある使われていないプロファイルを消し、消した数を返す。
export function removeStaleChromeProfiles(directory: string): number {
  const processes = liveProcesses()
  if (processes === undefined) return 0
  const entries: ProfileEntry[] = []
  for (const name of readdirSync(directory)) {
    if (!name.endsWith(PROFILE_SUFFIX)) continue
    try {
      entries.push({ name, modifiedAtMs: statSync(join(directory, name)).mtimeMs })
    } catch {
      // 一覧を取った後に別の実行が消した。
    }
  }
  const stale = staleChromeProfiles(entries, processes, Date.now())
  for (const name of stale) rmSync(join(directory, name), { recursive: true, force: true })
  return stale.length
}
