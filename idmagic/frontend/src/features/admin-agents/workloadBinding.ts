import type { workloadBindingDictionary } from './workloadBinding.i18n'

export function bindingConfirmation(
  action: 'delete' | 'disable',
  subjectPattern: string,
  t: (typeof workloadBindingDictionary)['en'],
): { title: string; message: string } {
  return {
    title: action === 'delete' ? t.deleteBindingTitle : t.disableBindingTitle,
    message: (action === 'delete' ? t.deleteBindingMessage : t.disableBindingMessage).replace(
      '{pattern}',
      subjectPattern,
    ),
  }
}
