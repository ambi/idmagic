# リスクのあるサインイン

リスクのあるサインインを調べ、安全または侵害を確認して処置する。

- URL：`/admin/risky-sign-ins`（ID：`admin-risky-sign-ins`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [セキュリティ](../../../reference/ui-pages/admin/security/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 確認の状態による絞り込みとページ送り
- ユーザー、水準、信号、日時、IP、国と User-Agent
- 確認の状態と、確認した日時
- 操作の結果を示す確認ダイアログ
- IP のデータの提供元

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| search | 絞り込み・再取得・ページ送り | 常時 | Authentication.ListRiskySignIns、Authentication.ListIPDataSources | 条件に合う記録を表示する | このページ |
| confirmSafe | 安全を確認 | 安全と確認していない記録 | Authentication.ConfirmRiskySignInSafe | 端末、ネットワーク、国、ASN を見慣れたものにし、状態を更新する | このページ |
| confirmCompromised | 侵害を確認 | 侵害と確認していない記録 | Authentication.ConfirmRiskySignInCompromised | ユーザーのセッションを終わらせ、状態を更新する | このページ |
| user | ユーザーを選択 | 常時 | なし | 移動先を表示する | [ユーザー詳細](../../identity-management/pages/admin-user-detail.md) |
