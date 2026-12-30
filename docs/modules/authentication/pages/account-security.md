# 本人のセキュリティ設定

認証手段、回復コード、記憶済みデバイスと通知を管理する。

- URL：`/account/security`（ID：`account-security`）
- 分類：[アカウントポータル](../../../reference/ui-pages/account/README.md) / [セキュリティ](../../../reference/ui-pages/account/security/README.md)
- 入口：アカウントポータル
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- TOTP の登録状態と登録用 QR
- パスキー一覧
- 回復コードの残数と発行直後のコード
- 記憶済みデバイス
- 通知設定
- リンク済み外部 ID と連携の解除

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| password | パスワードを変更 | 常時 | なし | 移動先を表示する | [パスワード変更](change-password.md) |
| startTotp | TOTP の登録を開始 | 未登録 | Authentication.StartTotpEnrollment | 設定キーと QR を表示する | このページ |
| confirmTotp | TOTP の登録を完了 | コードの確認成功 | Authentication.ConfirmTotpEnrollment | 登録済みの表示へ切り替える | このページ |
| cancelTotp | 登録をキャンセル | 登録中 | なし | 未確定の設定キーを破棄する | このページ |
| removeTotp | TOTP を解除 | 再認証と解除が成功 | Authentication.RemoveTotpFactor | 登録状態を更新する | このページ |
| registerPasskey | パスキー登録 | 再認証と、ブラウザーの認証器での登録が成功 | Authentication.StartWebAuthnRegistration、Authentication.FinishWebAuthnRegistration | 再読込して一覧を更新する | このページ |
| removePasskey | パスキー削除 | 再認証と削除が成功 | Authentication.RemoveWebAuthnCredential | 対象の資格情報を一覧から除く | このページ |
| recovery | 回復コードを発行・再発行 | 再認証が成功 | Authentication.GenerateRecoveryCodes | 新しいコードを一度だけ表示し、旧コードを置き換える | このページ |
| revokeRecovery | 回復コードをすべて失効 | 再認証が成功 | Authentication.RevokeRecoveryCodes | 表示中のコードを消し、残数を更新する | このページ |
| devices | デバイスの記憶を解除・すべて解除 | 再認証が成功 | Authentication.RevokeMyTrustedDevice、Authentication.RevokeMyTrustedDevices | 対象を記憶済みデバイス一覧から除く | このページ |
| notifications | 通知設定を切り替える | 任意の種別で再認証が成功 | Authentication.UpdateMyNotificationPreferences | サーバーが返した通知設定を表示する | このページ |
| unlink | 外部 ID の連携を解除 | 再認証と解除が成功 | Authentication.UnlinkExternalIdentity | 対象を連携済みの一覧から除き、解除を通知する | このページ |
| failure | 操作 | キャンセル、認証器の拒否、再認証の中止または API の拒否 | なし | 更新を確定せず、失敗理由を表示する | このページ（error） |
