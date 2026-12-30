# パスワード変更

現在のパスワードを確認して新しいパスワードへ変更する。

- URL：`/account/password`（ID：`change-password`）
- 分類：[アカウントポータル](../../../reference/ui-pages/account/README.md) / [セキュリティ](../../../reference/ui-pages/account/security/README.md)
- 入口：本人のセキュリティ設定
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 現在と新しいパスワード
- パスワードの表示切り替え
- ポリシー違反と変更結果

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 変更 | 更新が成功 | Authentication.ChangePassword | 完了を表示する | このページ |
| failure | 変更 | 現在のパスワードが違う、ポリシー違反または更新失敗 | なし | 変更せず理由を表示する | このページ（error） |
| backAdmin | 戻る | 管理者 | なし | 移動先を表示する | [管理ダッシュボード](../../frontend/pages/admin-dashboard.md) |
| back | 戻る | 管理者以外 | なし | 移動先を表示する | [本人のプロフィール](../../identity-management/pages/account-profile.md) |
