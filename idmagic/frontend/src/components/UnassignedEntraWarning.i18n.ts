import { defineDictionary } from '../lib/i18n'

export const unassignedEntraWarningDictionary = defineDictionary(
  {
    unassignedWarning:
      'このアプリにはまだ割り当てがありません。この状態でドメインを Entra に適用すると、連携したドメインの全員がサインインできなくなります。適用する前に、利用するユーザーかグループを割り当ててください。',
    openAssignments: '割り当てを開く',
  },
  {
    unassignedWarning:
      'This app has no assignments yet. If you apply a domain in Entra now, nobody in the federated domains can sign in. Assign the users or groups who need access before applying.',
    openAssignments: 'Open assignments',
  },
)
