# Microsoft Entra ID の登録

Entra のテナントに対応する Microsoft Entra ID のアプリを登録する。

- URL：`/admin/applications/entra-id/new`（ID：`admin-entra-id-register`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [フェデレーション](../../../reference/ui-pages/admin/federation/README.md)
- 入口：アプリケーションの追加
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/ws-federation/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- Entra のテナント ID
- Microsoft 365 などへのサインインに使うことの説明

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| register | 登録 | 登録が成功 | Application.RegisterMicrosoft365Application | 登録したアプリの詳細へ進む | [アプリケーション詳細](../../application/pages/admin-application-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [アプリケーションの追加](../../application/pages/admin-application-create.md) |
