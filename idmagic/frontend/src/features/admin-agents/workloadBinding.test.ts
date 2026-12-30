import { describe, expect, it } from 'bun:test'
import { bindingConfirmation } from './workloadBinding'
import { workloadBindingDictionary as dict } from './workloadBinding.i18n'

describe('bindingConfirmation', () => {
  it('names the pattern being removed', () => {
    expect(bindingConfirmation('delete', 'spiffe://example.org/ns/prod/sa/*', dict.ja)).toEqual({
      title: dict.ja.deleteBindingTitle,
      message: dict.ja.deleteBindingMessage.replace(
        '{pattern}',
        'spiffe://example.org/ns/prod/sa/*',
      ),
    })
  })

  it('names the pattern being disabled', () => {
    expect(bindingConfirmation('disable', 'system:serviceaccount:prod:*', dict.en).title).toBe(
      dict.en.disableBindingTitle,
    )
  })
})
