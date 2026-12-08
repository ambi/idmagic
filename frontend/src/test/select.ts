import { fireEvent, waitFor, within } from '@testing-library/react'

export async function openSelectOptions(trigger: HTMLElement) {
  if (trigger.getAttribute('aria-expanded') !== 'true') fireEvent.click(trigger)
  return waitFor(() => {
    const popup = document.getElementById(trigger.getAttribute('aria-controls') ?? '')
    if (!popup) throw new Error('Select listbox did not open')
    return within(popup).getAllByRole('option')
  })
}

export async function chooseSelectValue(trigger: HTMLElement, value: string) {
  const option = await waitFor(async () => {
    const item = (await openSelectOptions(trigger)).find((entry) => entry.dataset.value === value)
    if (!item) throw new Error(`Select option not found: ${JSON.stringify(value)}`)
    return item
  })
  fireEvent.pointerDown(option)
  fireEvent.click(option)
}

export async function selectOptionValues(trigger: HTMLElement) {
  const options = await openSelectOptions(trigger)
  fireEvent.keyDown(options[0]!, { key: 'Escape' })
  return options.map((option) => option.dataset.value)
}
