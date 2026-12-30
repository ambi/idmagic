# 発行の許可の追加

対象アプリと発行できる範囲を登録する。

- URL：`/admin/cross-app-access/new-issue`（ID：`admin-cross-app-access-new-issue`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [認可](../../../reference/ui-pages/admin/authorization/README.md)
- 入口：Cross App Access
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/oauth2/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 一覧から選ぶ要求元のクライアントとシングルサインオンのアプリケーション
- 認可サーバー、リソースとスコープ
- authorization_details の種類を置く詳細設定
- 作成とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 追加 | 登録が成功 | OAuth2.ListAdminOAuth2Clients、Application.ListAdminApplications、OAuth2.CreateAdminCrossAppAccessIssuePolicy | 許可の一覧へ戻る | [Cross App Access](admin-cross-app-access.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [Cross App Access](admin-cross-app-access.md) |
