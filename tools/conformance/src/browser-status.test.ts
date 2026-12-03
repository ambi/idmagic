import { describe, expect, test } from 'bun:test'
import {
  classifyPage,
  finishesWithLoginScreenshot,
  isScreenshotTarget,
  type PageState,
  pendingPlaceholders,
  pendingVisits,
  rpSignInOutcome,
} from './browser-status'

const suite = 'https://localhost.emobix.co.uk:8443/'

function page(overrides: Partial<PageState>): PageState {
  return {
    href: 'https://idmagic.test:9443/realms/default/login',
    spa: true,
    page: null,
    loginForm: false,
    complete: false,
    ...overrides,
  }
}

describe('pendingVisits', () => {
  test('returns the requested URLs that have not been visited, in order', () => {
    expect(pendingVisits({ id: 't', urls: ['a', 'b', 'c'], visited: ['b'] })).toEqual(['a', 'c'])
  })

  test('treats missing lists as empty', () => {
    expect(pendingVisits({ id: 't' })).toEqual([])
    expect(pendingVisits({ id: 't', urls: ['a'] })).toEqual(['a'])
  })
})

describe('pendingPlaceholders', () => {
  test('returns only the entries still waiting for an image', () => {
    expect(
      pendingPlaceholders([{ img: 'data:image/png;base64,x' }, { upload: 'p1' }, { upload: 'p2' }]),
    ).toEqual(['p1', 'p2'])
    expect(pendingPlaceholders([])).toEqual([])
  })
})

test('finishes login visits that only request registration metadata screenshots', () => {
  expect(finishesWithLoginScreenshot({ upload: 'p', src: 'ExpectLoginPageWithLogo' })).toBe(true)
  expect(finishesWithLoginScreenshot({ upload: 'p', src: 'ExpectLoginPageWithPolicyLink' })).toBe(
    true,
  )
  expect(finishesWithLoginScreenshot({ upload: 'p', src: 'ExpectLoginPageWithTosLink' })).toBe(true)
  expect(finishesWithLoginScreenshot({ img: 'image', src: 'ExpectLoginPageWithLogo' })).toBe(false)
  expect(finishesWithLoginScreenshot({ upload: 'p', src: 'ExpectLoginPage' })).toBe(false)
})

describe('classifyPage', () => {
  test('waits on the login page until the form is rendered', () => {
    expect(classifyPage(page({ page: 'login' }), suite)).toBe('loading')
    expect(classifyPage(page({ page: 'login', loginForm: true }), suite)).toBe('login')
  })

  test('waits until the SPA declares the page kind', () => {
    expect(classifyPage(page({ loginForm: true }), suite)).toBe('loading')
  })

  test('treats a response that does not load the SPA as a rendered IdMagic page', () => {
    expect(classifyPage(page({ spa: false }), suite)).toBe('idmagic-page')
    expect(classifyPage(page({ href: 'about:blank', spa: false }), suite)).toBe('loading')
  })

  test('recognizes the consent page and other IdMagic pages', () => {
    expect(classifyPage(page({ page: 'consent' }), suite)).toBe('consent')
    expect(classifyPage(page({ page: 'error' }), suite)).toBe('idmagic-page')
  })

  test('distinguishes the suite callback page by its completion marker', () => {
    expect(
      classifyPage(page({ href: `${suite}test/a/idmagic/callback`, complete: true }), suite),
    ).toBe('suite-complete')
    expect(classifyPage(page({ href: `${suite}test/a/idmagic/callback` }), suite)).toBe(
      'suite-other',
    )
  })

  test('does not treat a completion marker on an IdMagic page as completion', () => {
    expect(classifyPage(page({ page: 'error', complete: true }), suite)).toBe('idmagic-page')
  })
})

describe('isScreenshotTarget', () => {
  test('captures rendered pages the tester would see, not transient or suite pages', () => {
    expect(isScreenshotTarget('login')).toBe(true)
    expect(isScreenshotTarget('idmagic-page')).toBe(true)
    expect(isScreenshotTarget('consent')).toBe(false)
    expect(isScreenshotTarget('loading')).toBe(false)
    expect(isScreenshotTarget('suite-other')).toBe(false)
  })
})

test('observes RP sign-in only from the account page and the expected authenticated account', () => {
  const realm = 'https://idmagic.test:9443/realms/default'
  const account = { href: `${realm}/account`, page: 'account-home', body: '' }
  expect(rpSignInOutcome(account, realm, 200, 'user-subject-1234531')).toBe('signed-in')
  expect(rpSignInOutcome(account, realm, 401, undefined)).toBeUndefined()
  expect(rpSignInOutcome(account, realm, 200, 'alice')).toBeUndefined()
})

test('recognizes a refused RP callback only if the browser has no authenticated session', () => {
  const realm = 'https://idmagic.test:9443/realms/default'
  const callback = {
    href: `${realm}/api/auth/federation/oidc/callback?state=state&code=code`,
    page: null,
    body: '{"type":"urn:idmagic:error:federation_failed","status":401}',
  }
  expect(rpSignInOutcome(callback, realm, 401, undefined)).toBe('rejected')
  expect(rpSignInOutcome(callback, realm, 200, 'alice')).toBeUndefined()
  expect(
    rpSignInOutcome(
      { ...callback, href: `${realm}/api/auth/federation/start` },
      realm,
      401,
      undefined,
    ),
  ).toBeUndefined()
  expect(
    rpSignInOutcome({ ...callback, body: '502 Bad Gateway' }, realm, 401, undefined),
  ).toBeUndefined()
})
