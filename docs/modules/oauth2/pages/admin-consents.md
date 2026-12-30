# 同意と委任

ユーザーの同意を確認して取り消し、Agent への委任を確認する。

- URL：`/admin/consents`（ID：`admin-consents`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [同意と承認](../../../reference/ui-pages/admin/consent/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/oauth2/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- ユーザー、アプリケーション、スコープと期限
- 検索と再取得
- 同意の取消確認
- Agent 委任の一覧

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| refresh | 検索または再取得 | OAuth2.ListAdminConsents、OAuth2.ListAdminAgentDelegations | 対象の同意と委任を表示する | このページ |
| revoke | 取消を確認 | OAuth2.RevokeAdminConsent | 対象の同意を取り消し一覧を更新する | このページ |
