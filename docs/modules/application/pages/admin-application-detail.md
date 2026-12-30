# アプリケーション詳細

プロトコル、利用者への割り当てと資格情報の状態を確認する。

- URL：`/admin/applications/$applicationId`（ID：`admin-application-detail`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [アプリケーション](../../../reference/ui-pages/admin/applications/README.md)
- 入口：対象アプリケーションへの直接アクセス
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/application/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 基本情報、接続情報とセットアップ案内
- Microsoft Entra ID のアプリでは Entra のテナント、連携したドメインの一覧と、割り当てがないときの警告
- ユーザーとグループへの割り当ての一覧
- 割り当て済みのカテゴリ
- 編集、プロビジョニング、起動と削除の入口

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- |
| edit | 編集 | 常時 | なし | 移動先を表示する | [アプリケーションの編集](admin-application-edit.md) | なし |
| provisioning | プロビジョニング | 常時 | なし | 移動先を表示する | [アプリケーションのプロビジョニング](../../provisioning/pages/admin-application-provisioning.md) | なし |
| addEntraDomain | ドメインを追加 | Microsoft Entra ID のアプリ | なし | 移動先を表示する | [Entra ドメインの追加](../../ws-federation/pages/admin-entra-federation-add.md) | なし |
| entraDomain | ドメインを開く | Microsoft Entra ID のアプリ | なし | 移動先を表示する | [ドメインの詳細](../../ws-federation/pages/admin-entra-federation-domain.md) | ドメイン |
| launch | アプリを開く | 起動 URL がある | なし | 別タブで開く | 呼び出し元アプリケーション（external） | なし |
| deleteBlocked | 削除を選択 | 連携したドメインが残る Microsoft Entra ID のアプリ | なし | ドメインの解除と無効化を案内する | このページ | 対象の識別子と操作の入力値 |
| delete | 削除を確認 | 削除が成功 | Application.DeleteAdminApplication | 一覧へ戻る | [アプリケーション一覧](admin-applications.md) | なし |
| deleteRefused | 削除を確認 | 連携したドメインが残り拒否された | Application.DeleteAdminApplication、WsFederation.ListEntraFederationDomains | ドメインの解除と無効化を案内し、ドメインを取り直す | このページ | 対象の識別子と操作の入力値 |
| back | 戻る | 常時 | なし | 移動先を表示する | [アプリケーション一覧](admin-applications.md) | なし |
