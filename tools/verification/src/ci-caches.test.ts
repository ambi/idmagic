import { expect, it } from 'bun:test'
import { staleCaches, type CacheEntry } from './ci-caches.ts'

const hash = '0123456789abcdef'
const entry = (id: number, key: string, day: number): CacheEntry => ({
  id,
  key,
  createdAt: `2026-12-${String(day).padStart(2, '0')}T00:00:00Z`,
})

it('Go のキャッシュは同じジョブの新しい二世代を残し、依存が変わる前の世代も数える', () => {
  const other = 'fedcba9876543210'
  const caches = [
    entry(3, `go-test-1-Linux-${hash}-300-1`, 3),
    entry(1, `go-test-1-Linux-${other}-100-1`, 1),
    entry(2, `go-test-1-Linux-${other}-200-2`, 2),
    entry(4, `go-test-2-Linux-${hash}-100-1`, 1),
    entry(5, `go-lint-Linux-${hash}-100-1`, 1),
  ]
  expect(staleCaches(caches).map((cache) => cache.id)).toEqual([1])
})

it('ツールのキャッシュは組ごとに最新だけを残す', () => {
  const caches = [
    entry(1, `tools-all-linux-x64-ubuntu26-2026.12.15-p692-${hash}`, 1),
    entry(2, `tools-all-linux-x64-ubuntu26-2026.12.15-p693-${hash}`, 2),
    entry(3, `tools-bun-linux-x64-ubuntu26-2026.12.15-p692-${hash}`, 1),
  ]
  expect(staleCaches(caches).map((cache) => cache.id)).toEqual([1])
})

it('このリポジトリの形ではない鍵を消さない', () => {
  const caches = [1, 2, 3, 4].flatMap((day) => [
    entry(day, `codeql-overlay-base-database-2-${hash}-${day}-1`, day),
    entry(day + 10, `other-Linux-${hash}-${day}-1`, day),
    entry(day + 20, `go-lint-Linux-${hash}`, day),
  ])
  expect(staleCaches(caches)).toEqual([])
})
