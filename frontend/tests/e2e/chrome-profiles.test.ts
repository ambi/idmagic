import { expect, test } from 'bun:test'

import { ownChromeProfiles, PROFILE_GRACE_MS, staleChromeProfiles } from './chrome-profiles'

const now = 10 * PROFILE_GRACE_MS
const old = now - PROFILE_GRACE_MS

test('a profile no live process names is stale', () => {
  expect(
    staleChromeProfiles([{ name: '.aa-00000000.bun-chrome', modifiedAtMs: old }], [], now),
  ).toEqual(['.aa-00000000.bun-chrome'])
})

test('a profile a live Chrome names in its arguments is kept, whoever started it', () => {
  const chrome = {
    parentPid: 1,
    args: '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome --user-data-dir=/tmp/.aa-00000000.bun-chrome --headless',
  }
  expect(
    staleChromeProfiles([{ name: '.aa-00000000.bun-chrome', modifiedAtMs: old }], [chrome], now),
  ).toEqual([])
})

test('a profile created within the grace period is kept before Chrome shows up', () => {
  expect(
    staleChromeProfiles([{ name: '.aa-00000000.bun-chrome', modifiedAtMs: now - 1 }], [], now),
  ).toEqual([])
})

test('entries that are not Chrome profiles are never chosen', () => {
  expect(
    staleChromeProfiles(
      [
        { name: 'idmagic-e2e-api-1.log', modifiedAtMs: old },
        { name: 'bun-chrome', modifiedAtMs: old },
      ],
      [],
      now,
    ),
  ).toEqual([])
})

test('only the Chrome this process started yields its profile path', () => {
  const profile = '/var/folders/x/T/.bb-00000001.bun-chrome'
  expect(
    ownChromeProfiles([
      { parentPid: process.pid, args: `Google Chrome --user-data-dir=${profile} --headless` },
      { parentPid: process.pid, args: 'go run ./cmd/idmagic' },
      { parentPid: process.pid + 1, args: 'Google Chrome --user-data-dir=/tmp/.cc-0.bun-chrome' },
    ]),
  ).toEqual([profile])
})
