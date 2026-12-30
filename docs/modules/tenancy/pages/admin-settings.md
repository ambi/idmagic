# テナント設定

テナントの共通設定と通知・表示を管理する。

- URL：`/admin/settings`（ID：`admin-settings`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [設定](../../../reference/ui-pages/admin/settings/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/tenancy/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- URL の tab に応じたタブの選択
- 一般、パスワード、委任と信頼済みデバイスのポリシー
- ブランドの表示名、配色と画像
- 接続 URL と SAML IdP プロファイルの入口
- 通知テンプレートの言語別編集、初期化、プレビューとテスト送信
- 各設定は対応するタブ内で確定する

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 共通設定を保存 | 常時 | Tenancy.UpdateAdminSettings | 対象タブの設定を更新する | このページ |
| branding | ブランドを保存または画像を追加・削除 | 常時 | Tenancy.UpdateTenantBranding、Tenancy.UploadTenantBrandingAsset、Tenancy.DeleteTenantBrandingAsset | 表示設定と画像を更新する | このページ |
| template | 通知を保存または初期化 | 常時 | Tenancy.UpdateNotificationTemplate、Tenancy.ResetNotificationTemplate | 選択したテンプレートと言語の内容を更新する | このページ |
| preview | 通知をプレビューまたはテスト送信 | 常時 | Tenancy.PreviewNotificationTemplate、Tenancy.SendTestNotification | 描画結果または送信結果を表示する | このページ |
| profiles | SAML IdP プロファイル | 常時 | なし | 移動先を表示する | [SAML IdP プロファイル](../../saml/pages/admin-saml-idp-profiles.md) |
| tenants | テナント管理 | システム管理権限がある | なし | 移動先を表示する | [テナント一覧](system-tenants.md) |
