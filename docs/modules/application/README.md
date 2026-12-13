# Application

## 責務と境界

運用者が「接続する業務アプリケーション」として扱う Application を扱う。
OIDC のクライアント、SAML の SP、WS-Fed の RP は、Application に関連付けるプロトコル設定である。
表示名、アイコン、ライフサイクル、割り当て、ポータルでの並び順とカテゴリの状態と更新はここに集約する。

管理 API の編成は [ApplicationCatalog](../application-catalog/README.md) が行う。
[SignInPolicy](../sign-in-policy/README.md) が条件を管理し、各プロトコルは発行前の関門を通して Application の割り当てを確認する。

割り当てとサインインポリシーは、ポータルでの表示とフェデレーションの可否をフェイルクローズで制御する。
Application は、プロトコル設定を中身に依存しないキーで参照する。
公開する `usecases` は、状態の更新、検証とイベントを所有し、ApplicationCatalog が同じ入力型と操作を直接利用する。
プロトコル設定の管理の依存は ApplicationCatalog に置き、アクセス判定の側へ持ち込まない。
サインインの評価と保存は SignInPolicy の公開契約を使い、認証方式と保存表現の解釈は Authentication に閉じる。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [アプリケーションのカタログ](features/catalog.md) | Application とプロトコル設定の作成、参照、更新、クライアントシークレット、アイコン |
| [割り当て](features/assignment.md) | 割り当てによるフェデレーションの関門と、あるべき状態としての割り当て |
| [サインインポリシー](features/sign-in-policy.md) | アプリケーションごとのポリシーとテナントのデフォルトのポリシーの既存の公開契約。実装と保存は SignInPolicy が担当する |
| [ポータルのアプリケーション](features/portal.md) | エンドユーザーのポータルでの一覧と並び順 |
| [アクセスの見直しによる割り当ての解除](../identity-governance/features/access-review.md) | 見直しの期限後に、対象の User または Group の割り当てを解除する |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [Application のページ](pages/README.md#アプリケーション) | 本人が利用するアプリケーションの起動と表示順の操作 |
| データ設計 | [Application のデータ](data.md#集約) | Aggregate とその関係、Application とプロトコル設定の関係、作成の原子性 |
| セキュリティ設計 | [割り当て](features/assignment.md#セキュリティ上の考慮)、[サインインポリシー](features/sign-in-policy.md#セキュリティ上の考慮) | フェデレーションの関門は割り当てとサインインポリシーのセキュリティ上の考慮の節が扱う |

| 文書 | 内容 |
| --- | --- |
| [Application の用語集](glossary.md) | このモジュールでの語義 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
