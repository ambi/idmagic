export type CacheEntry = { id: number; key: string; createdAt: string }

/**
 * 鍵の形は .github/actions/ の restore-go-caches と setup-mise が決める。
 * Go は push ごとに保存するので、実行中の PR が復元に使えるよう直前の世代も残す。
 * ツールは [tools] か期間が変わったときだけ保存し、古い世代を復元する鍵はないので最新だけを残す。
 */
const families = [
  { pattern: /^((?:go|ui|gateway)-[a-z0-9-]+)-Linux-[0-9a-f]{16}-\d+-\d+$/, keep: 2 },
  { pattern: /^(tools-[a-z]+)-.+-p\d+-[0-9a-f]{16}$/, keep: 1 },
]

/** 新しい世代から数えて残す数を超えたものだけを返す。形の合わない鍵には触れない。 */
export function staleCaches(caches: readonly CacheEntry[]): CacheEntry[] {
  const kept = new Map<string, number>()
  return caches
    .toSorted((a, b) => b.createdAt.localeCompare(a.createdAt) || b.id - a.id)
    .filter((cache) => {
      for (const { pattern, keep } of families) {
        const family = pattern.exec(cache.key)?.[1]
        if (!family) continue
        const count = (kept.get(family) ?? 0) + 1
        kept.set(family, count)
        return count > keep
      }
      return false
    })
}

if (import.meta.main) {
  const gh = (...args: string[]) => {
    const child = Bun.spawnSync(['gh', 'cache', ...args], { stderr: 'pipe' })
    if (child.exitCode !== 0)
      throw new Error(`gh cache ${args[0]} failed: ${child.stderr.toString()}`)
    return child.stdout.toString()
  }
  const scope = ['--ref', 'refs/heads/main', '--limit', '1000']
  const caches = JSON.parse(gh('list', ...scope, '--json', 'id,key,createdAt')) as CacheEntry[]
  const stale = staleCaches(caches)
  for (const cache of stale) {
    // 並行する実行が先に消していても、残す世代は変わらないので成功として扱う。
    try {
      gh('delete', String(cache.id))
      console.log(`deleted ${cache.key}`)
    } catch (error) {
      if (!String(error).includes('404')) throw error
      console.log(`already deleted ${cache.key}`)
    }
  }
  console.log(`caches on main: ${caches.length}; deleted: ${stale.length}`)
}
