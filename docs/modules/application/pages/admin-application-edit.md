# アプリケーションの編集

アプリケーションの表示情報、接続・認証設定、資格情報、割り当てとカテゴリを管理する。

- URL：`/admin/applications/$applicationId/edit`（ID：`admin-application-edit`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [アプリケーション](../../../reference/ui-pages/admin/applications/README.md)
- 入口：一覧または詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/application/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 基本情報とアイコンの追加・削除
- 方式別の接続設定と SAML 専用 IdP プロファイルの作成
- WS-Trust のサインイン名の属性と委譲認証先
- サインイン規則
- 複数の保存先の検査と失敗時の入力保持
- ローテーションできる OIDC シークレットの発行、初回だけの表示と失効確認
- ユーザーとグループへの割り当ての追加と解除
- カテゴリの作成・削除と割り当て

## 操作

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- | --- |
| samlProfile | ready | 専用の IdP プロファイルを作成 | SAML アプリケーション | Saml.CreateSamlIdentityProviderProfile | 作成したプロファイルを選択肢に加えて選ぶ | このページ |
| issue | ready | シークレットを発行 | シークレットをローテーションできる | Application.IssueApplicationClientSecret | 発行したシークレットを一度だけ表示する | このページ（secret） |
| hide | secret | 控えたシークレットを閉じる | 常時 | なし | シークレットの表示を消す | このページ |
| revoke | ready | 失効を確認 | 常時 | Application.RevokeApplicationClientSecret | 資格情報の状態を更新する | このページ |
| assignments | ready | 割り当てを追加または解除 | サービス以外のアプリケーション | Application.AssignApplication、Application.UnassignApplication | 割り当てを更新する | このページ |
| category | ready | カテゴリを管理 | サービス以外のアプリケーション | Application.CreateApplicationCategory、Application.DeleteApplicationCategory、Application.SetApplicationCategories | カテゴリと割り当てを更新する | このページ |
| save | ready | 保存 | すべての変更の保存が成功 | Application.UpdateAdminApplication、Application.UploadApplicationIcon、Application.DeleteApplicationIcon、Application.UpdateOidcApplicationSettings、Application.UpdateApplicationWsFedConfig、Application.UpdateApplicationSamlConfig、Application.UpdateAppSignInPolicy | 更新後の詳細へ戻る | [アプリケーション詳細](admin-application-detail.md) |
| failure | ready | 保存 | 一部の保存先が失敗 | なし | 入力を保持し、拒否された欄、編集の競合、または失敗したアイコンの変更を表示する | このページ（error） |
| cancel | ready | キャンセル | 常時 | なし | 移動先を表示する | [アプリケーション詳細](admin-application-detail.md) |

## 固有の表示状態

| 状態 | 表示 |
| --- | --- |
| secret | 新しいシークレットと控えた後に閉じる操作を表示する。 |
