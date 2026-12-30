# Cross App Access

Cross App Access の発行と受け入れの許可を管理する。

- URL：`/admin/cross-app-access`（ID：`admin-cross-app-access`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [認可](../../../reference/ui-pages/admin/authorization/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/oauth2/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 発行の許可と受け入れの許可の一覧
- 再取得、追加と削除の確認

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| refresh | 再取得または削除を確認 | OAuth2.ListAdminCrossAppAccessIssuePolicies、OAuth2.ListAdminCrossAppAccessRedeemPolicies、OAuth2.DeleteAdminCrossAppAccessIssuePolicy、OAuth2.DeleteAdminCrossAppAccessRedeemPolicy | 発行と受け入れの許可を更新する | このページ |
| issue | 発行の許可を追加 | なし | 移動先を表示する | [発行の許可の追加](admin-cross-app-access-new-issue.md) |
| redeem | 受け入れの許可を追加 | なし | 移動先を表示する | [受け入れの許可の追加](admin-cross-app-access-new-redeem.md) |
