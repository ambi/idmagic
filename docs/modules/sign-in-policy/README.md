# SignInPolicy

## 責務と境界

サインイン条件の定義、検証、実効規則の選択、評価と保存を扱う。
アプリと Agent ごとの上書きとテナントのデフォルト、MFA、信頼済みデバイス、再認証の期限、許可するネットワークの意味をこのモジュールに閉じる。
アプリのメタデータを変更することなく、アカウント画面と各プロトコルが同じ条件の定義と評価を利用できるようにする。

[Application](../application/README.md) が割り当てと組み合わせてアクセスを判定し、[Authentication](../authentication/README.md) が必要な追加認証を実行する。
管理 API と画面の編成は [ApplicationCatalog](../application-catalog/README.md) が担当する。

既存の公開 API、要件 ID と TypeSpec の識別子を保つため、外向きの契約は Application の[サインインポリシー](../application/features/sign-in-policy.md)を一次情報とする。
要求と応答、保存する JSON、条件の意味と更新イベントの名前は変えず、定義と実装の所有者を分ける。
Agent の上書きは、[OAuth2 の認可](../oauth2/features/authorization.md)（REQ-OAUTH2-142）を一次情報とする。
Authentication が認証結果を読み取り専用の入力契約 `SignInAuthentication` に合わせて渡し、SignInPolicy はその事実と時刻から条件を評価する。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [サインインポリシー](../application/features/sign-in-policy.md) | 条件の定義、検証、デフォルトと上書きの選択、評価と更新。コードは機能スライスへ分けず、モジュール直下の公開層と非公開の保存アダプターに置く |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| データ設計 | [SignInPolicy のデータ](data.md#集約) | 条件の所有、Application への参照と削除の境界 |
| セキュリティ設計 | [認証の保証](../../design/security/authorization.md#認証の保証) | サインインポリシー、`acr_values` と `max_age`、ステップアップ認証の分担 |

| 文書 | 内容 |
| --- | --- |
| [SignInPolicy の用語集](glossary.md) | 条件と評価が使う語彙 |
