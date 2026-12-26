import { ApiError } from '../api'
import type { Translate } from './i18n'

/** errorMessage は、失敗を管理者が読む文言にする。 */
export function errorMessage(error: unknown, t: Translate): string {
  if (!(error instanceof ApiError)) return error instanceof Error ? error.message : String(error)
  switch (error.code) {
    case 'login_required':
      return t(
        'Your session has ended. Log in again.',
        'セッションが終わりました。もう一度ログインしてください。',
      )
    case 'conflict':
      return t(
        'Another change was saved first, or the name is already used. Reload the screen and try again.',
        'ほかの変更が先に保存されたか、名前が使われています。画面を再読み込みしてやり直してください。',
      )
    case 'connector_in_use':
      return (
        t(
          'These MCP servers use the OAuth client: ',
          '次の MCP サーバーが、この OAuth クライアントを使っています：',
        ) + error.paths.join(', ')
      )
    case 'authorization_server_changed':
      return t(
        'The authorization server is no longer the one you confirmed. Discover it again.',
        '認可サーバーが、確かめたものと違います。もう一度検出してください。',
      )
    case 'client_registration_failed':
      return t(
        'The authorization server did not register the client. Register one at the service, then enter its client ID and secret.',
        '認可サーバーがクライアントを登録しませんでした。外部サービスで登録し、クライアント ID とシークレットを入力してください。',
      )
    case 'too_many_requests':
      return t(
        'Too many requests. Wait a minute, then try again.',
        '要求が多すぎます。1 分待ってからやり直してください。',
      )
    case 'unavailable':
      return t(
        'The operation could not be completed. Try again later.',
        '操作を完了できませんでした。時間をおいてやり直してください。',
      )
    case 'invalid_settings':
    case 'invalid_connector':
    case 'invalid_request':
      return t('The input was not saved: ', '保存できませんでした：') + error.message
    default:
      return error.message || t('The request failed.', '要求が失敗しました。')
  }
}
