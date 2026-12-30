import { defineDictionary } from '../../lib/i18n'

export const adminProvisioningOverviewDictionary = defineDictionary(
  {
    statusFieldLabel: '状態',
    healthFieldLabel: '健全性',
    overviewHeading: 'プロビジョニング',
    overviewDescription:
      'テナント内のすべてのアプリケーションのプロビジョニング接続を一覧します（読み取り専用）。',
    overviewGuidanceNotice:
      '新しい接続の追加や設定変更は、各アプリケーションの詳細画面にある「プロビジョニング」タブから行います。ここでは全アプリケーションの接続状況を横断で確認できます。',
    overviewEmptyNotice: 'プロビジョニング接続はまだありません。',
    tableHeaderApplication: 'アプリケーション',
    tableHeaderBaseUrl: 'ベース URL',
    tableHeaderLastFullSync: '最終フル同期',
    neverSyncedLabel: '未実施',
  },
  {
    statusFieldLabel: 'Status',
    healthFieldLabel: 'Health',
    overviewHeading: 'Provisioning',
    overviewDescription:
      'Lists provisioning connections for every application in the tenant (read-only).',
    overviewGuidanceNotice:
      "To add a connection or change its settings, use the Provisioning tab on that application's detail page. This overview only shows connection status across all applications.",
    overviewEmptyNotice: 'No provisioning connections yet.',
    tableHeaderApplication: 'Application',
    tableHeaderBaseUrl: 'Base URL',
    tableHeaderLastFullSync: 'Last full sync',
    neverSyncedLabel: 'Never',
  },
)
