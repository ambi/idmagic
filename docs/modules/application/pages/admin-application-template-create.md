# テンプレートからのアプリケーションの追加

連携先の値を入れて、統合テンプレートから SAML のアプリケーションを作成する。

- URL：`/admin/applications/templates/$templateId/new`（ID：`admin-application-template-create`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [アプリケーション](../../../reference/ui-pages/admin/applications/README.md)
- 入口：アプリケーションの追加の統合テンプレートのカタログ
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/application/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- テンプレートの名前、発行者と説明
- 名前と連携先の値の入力と案内
- 入力から作る entityID と ACS URL、開示するクレーム
- 確認日、確認の方法と出典、実機で確かめていないときの案内

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| load | 表示 | 常時 | Application.ListApplicationTemplates | テンプレートを表示する | このページ |
| create | 追加 | 作成が成功 | Application.CreateApplicationFromTemplate | 作成したアプリケーションの詳細へ進む | [アプリケーション詳細](admin-application-detail.md) |
| failure | 追加 | 作成が拒否された | なし | 入力を保持して理由を表示する | このページ（error） |
| cancel | キャンセルまたは作成へ戻る | 常時 | なし | 移動先を表示する | [アプリケーションの追加](admin-application-create.md) |
