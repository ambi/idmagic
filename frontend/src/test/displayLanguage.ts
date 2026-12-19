import { fireEvent, screen } from '@testing-library/react'
import { commonDictionary } from '../lib/i18n/common.i18n'
import type { Locale } from '../lib/i18n'

// chooseDisplayLanguage はヘッダーの言語の切り替えを開き、指定した言語を選ぶ。
// 切り替えの名前は表示言語で替わるので、どちらの辞書の名前で始まるボタンでも受け付ける。
export async function chooseDisplayLanguage(locale: Locale): Promise<void> {
  const labels = [
    commonDictionary.ja.languageSwitcherLabel,
    commonDictionary.en.languageSwitcherLabel,
  ]
  const trigger = screen
    .getAllByRole('button')
    .find((button) => labels.some((label) => button.getAttribute('aria-label')?.startsWith(label)))
  if (!trigger) throw new Error('language switcher not found')
  fireEvent.click(trigger)
  const menu = await screen.findByRole('menu')
  const option = menu.querySelector(`[role="menuitemradio"][lang="${locale}"]`)
  if (!option) throw new Error(`language option not found: ${locale}`)
  fireEvent.click(option)
}
