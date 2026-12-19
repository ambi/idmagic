import { defineDictionary } from '../../lib/i18n'

export const accountApprovalsDictionary = defineDictionary(
  {
    title: '承認リクエスト',
    description:
      'エージェントやアプリケーションがあなたに代わって行おうとしている操作を確認できます。内容を確認して承認または拒否してください。',
    empty: '保留中の承認リクエストはありません。',
    requestedBy: 'リクエスト元',
    agent: 'エージェント',
    resourceServer: '承認を求めたサービス',
    requestUnavailable:
      'このリンクの承認リクエストは、すでに判断されたか、期限が切れたか、あなた宛てではありません。',
    scopes: '要求された権限',
    details: '操作の詳細',
    tool: 'ツール',
    declaredByGateway: 'ツールの変更度は Gateway の申告です。IdMagic は確かめていません。',
    bindingMessage: '確認メッセージ',
    expires: '有効期限：{date}',
    approve: '承認',
    deny: '拒否',
    deciding: '処理中…',
    approved: '「{name}」のリクエストを承認しました。',
    denied: '「{name}」のリクエストを拒否しました。',
    failed: '承認リクエストを処理できませんでした。',
  },
  {
    title: 'Approval requests',
    description:
      'Review actions that agents or applications want to perform on your behalf, then approve or deny each request.',
    empty: 'No pending approval requests.',
    requestedBy: 'Requested by',
    agent: 'Agent',
    resourceServer: 'Requested by service',
    requestUnavailable:
      'The approval request in this link has already been decided, has expired, or is not addressed to you.',
    scopes: 'Requested permissions',
    details: 'Action details',
    tool: 'Tool',
    declaredByGateway:
      'The gateway declared how this tool changes data. IdMagic has not verified it.',
    bindingMessage: 'Verification message',
    expires: 'Expires: {date}',
    approve: 'Approve',
    deny: 'Deny',
    deciding: 'Processing…',
    approved: 'The request from “{name}” has been approved.',
    denied: 'The request from “{name}” has been denied.',
    failed: "Couldn't process the approval request.",
  },
)
