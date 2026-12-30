# アプリケーション一覧

登録アプリケーションを選び、設定と割り当てを確認する。

- URL：`/admin/applications`（ID：`admin-applications`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [アプリケーション](../../../reference/ui-pages/admin/applications/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/application/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- ページ送り、再取得と選択対象の詳細
- プロトコルと状態
- 割り当て済みのカテゴリ
- 削除の確認

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| refresh | 選択または再取得 | Application.ListAdminApplications | 一覧と選択対象を更新する | このページ |
| create | 追加 | なし | 移動先を表示する | [アプリケーションの追加](admin-application-create.md) |
| edit | 編集 | なし | 移動先を表示する | [アプリケーションの編集](admin-application-edit.md) |
| delete | 削除を確認 | Application.DeleteAdminApplication | 対象を削除して一覧を再取得する | このページ |
