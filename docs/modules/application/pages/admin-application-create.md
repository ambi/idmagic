# アプリケーションの追加

接続方式に応じたアプリケーションを登録する。

- URL：`/admin/applications/new`（ID：`admin-application-create`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [アプリケーション](../../../reference/ui-pages/admin/applications/README.md)
- 入口：アプリケーション一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/application/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 統合テンプレートのカタログ（Microsoft Entra ID の連携の入口と説明を含む）と、読み込めないときの案内
- OIDC、SAML、WS-Federation、Web リンクとサービスの選択
- 方式に応じた接続設定
- 生成したシークレットの一度だけの表示

## 操作

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| catalog | ready | 表示 | 常時 | Application.ListApplicationTemplates | 統合テンプレートのカタログを表示する | このページ | 対象の識別子と操作の入力値 |
| template | ready | テンプレートを選択 | 常時 | なし | 移動先を表示する | [テンプレートからのアプリケーションの追加](admin-application-template-create.md) | テンプレートの ID |
| microsoft365 | ready | Microsoft Entra ID を選択 | 常時 | なし | 移動先を表示する | [Microsoft Entra ID の登録](../../ws-federation/pages/admin-entra-id-register.md) | なし |
| createSecret | ready | 追加 | 資格情報が発行された | Application.CreateAdminApplication | シークレットを一度だけ表示する | このページ（secret） | 対象の識別子と操作の入力値 |
| create | ready | 追加 | シークレットの表示が不要 | Application.CreateAdminApplication | 作成した対象の詳細へ進む | [アプリケーション詳細](admin-application-detail.md) | なし |
| continue | secret | 控えたことを確認 | 常時 | なし | 作成した詳細へ進む | [アプリケーション詳細](admin-application-detail.md) | なし |
| cancel | ready | キャンセルまたは一覧へ戻る | 常時 | なし | 移動先を表示する | [アプリケーション一覧](admin-applications.md) | なし |

## 固有の表示状態

| 状態 | 表示 |
| --- | --- |
| secret | 発行した資格情報を表示し、控えたことを確認する。 |
