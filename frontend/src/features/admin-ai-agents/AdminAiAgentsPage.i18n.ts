import { defineDictionary } from '../../lib/i18n'

export const adminAiAgentsDictionary = defineDictionary(
  {
    pageTitle: 'AI エージェントの使い方',
    pageDescription:
      '使い方を選ぶと、その使い方で最初に設定する画面へ移ります。承認、棚卸し、停止、監査はどの使い方にも共通です。',
    useCasesHeading: '使い方',
    roleLabel: 'IdMagic の役割',
    employeeAiAppsTitle: '社員の AI アプリ',
    employeeAiAppsDescription:
      '社員の AI アプリ（Claude Code、ChatGPT、Cursor など）から、社内の MCP サーバーと API を本人の権限で使います。',
    employeeAiAppsRole: '接続先の認可サーバー',
    employeeAiAppsAction: '接続先を開く',
    crossAppTitle: 'アプリ間の ID 連携',
    crossAppDescription:
      '会社が許可した AI アプリにだけ、業務アプリへのアクセスを ID-JAG で許します。',
    crossAppRole: 'IdP、および社内アプリの認可サーバー',
    crossAppAction: 'AI アプリを開く',
    autonomousTitle: '自律エージェント',
    autonomousDescription: '人のいない自律ジョブを、エージェント自身の ID で動かします。',
    autonomousRole: 'エージェントの ID 管理と認証',
    autonomousAction: 'エージェントを登録',
    externalSaasTitle: '外部 SaaS の代理実行',
    externalSaasDescription:
      'サーバー側のエージェントが、本人の外部 SaaS の接続を代わりに使います。外部のトークンはエージェントに渡しません。',
    externalSaasRole: '外部サービスの資格情報の保管',
    externalSaasAction: '外部サービス接続を開く',
    operationsHeading: '共通の運用',
    operationsApprovals: '承認と記録',
    operationsApprovalsDescription: '本人の同意とエージェントへの委任を確認し、取り消します。',
    operationsInventory: '棚卸し',
    operationsInventoryDescription:
      '所有者が不在のもの、長く使われていないエージェントを見つけます。',
    operationsStop: '停止',
    operationsStopDescription: 'エージェントの詳細から、無効化と緊急停止を行います。',
    operationsAudit: '監査',
    operationsAuditDescription: '発行、委任、操作の判定、停止を監査イベントで追います。',
  },
  {
    pageTitle: 'AI agent use cases',
    pageDescription:
      'Choose a use case to go to the first screen you set up for it. Approvals, inventory, suspension, and audit are shared by every use case.',
    useCasesHeading: 'Use cases',
    roleLabel: 'Role of IdMagic',
    employeeAiAppsTitle: "Employees' AI apps",
    employeeAiAppsDescription:
      'Employees use internal MCP servers and APIs from their AI apps (Claude Code, ChatGPT, Cursor, and others) with their own permissions.',
    employeeAiAppsRole: 'Authorization server for the protected resources',
    employeeAiAppsAction: 'Open protected resources',
    crossAppTitle: 'Cross-app identity',
    crossAppDescription: 'Only AI apps the company allows can reach business apps, through ID-JAG.',
    crossAppRole: 'IdP, and authorization server for internal apps',
    crossAppAction: 'Open AI apps',
    autonomousTitle: 'Autonomous agents',
    autonomousDescription: 'Unattended jobs run with the identity of the agent itself.',
    autonomousRole: 'Identity management and authentication of agents',
    autonomousAction: 'Register agent',
    externalSaasTitle: 'Acting on external SaaS',
    externalSaasDescription:
      "A server-side agent uses the user's connection to an external SaaS on their behalf. The external token is never given to the agent.",
    externalSaasRole: 'Custody of external service credentials',
    externalSaasAction: 'Open external service connections',
    operationsHeading: 'Shared operations',
    operationsApprovals: 'Approvals and records',
    operationsApprovalsDescription: 'Review and revoke user consents and delegations to agents.',
    operationsInventory: 'Inventory',
    operationsInventoryDescription: 'Find agents without an owner or unused for a long time.',
    operationsStop: 'Suspension',
    operationsStopDescription: 'Disable or emergency-stop an agent from its details.',
    operationsAudit: 'Audit',
    operationsAuditDescription:
      'Follow issuance, delegation, access decisions, and suspension in audit events.',
  },
)
