import { defineDictionary } from '../../lib/i18n'

export const roleDefinitionPickerDictionary = defineDictionary(
  {
    chooseRole: '定義済みのロールを追加',
    noRoles: 'ロールはありません。',
    noCandidates: '追加できる定義はありません。',
    openDefinitions: 'ロールの定義を開く',
    removeRole: '{role} を外す',
    undefinedRole: '定義なし',
    adminGrantTitle: '管理者のロールを付与しますか？',
    adminGrantDescription:
      'admin はテナント全体の管理権限を与えます。ユーザー、グループ、アプリケーションと設定のすべてを変更できるようになります。',
    adminGrantConfirm: 'admin を付与する',
  },
  {
    chooseRole: 'Add a defined role',
    noRoles: 'No roles.',
    noCandidates: 'No more definitions to add.',
    openDefinitions: 'Open role definitions',
    removeRole: 'Remove {role}',
    undefinedRole: 'Not defined',
    adminGrantTitle: 'Grant the administrator role?',
    adminGrantDescription:
      'admin grants administrative access to the whole tenant, including users, groups, applications, and settings.',
    adminGrantConfirm: 'Grant admin',
  },
)
