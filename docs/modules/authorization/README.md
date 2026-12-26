# AccessControl

## 責務と境界

資源へのアクセスと管理権限の認可を扱う。
旧称は Authorization であり、既存の規範 ID、TypeSpec の名前空間、HTTP パスと参照先の互換性のため、仕様文書と TypeSpec の `authorization` の配置および識別子は維持する。
プロトコルに依存しない認可の要求契約と、管理ロール、権限、対応する HTTP 操作の表示を担当する。
接続先の利用割当を関係タプル（`resource ⇄ subject` の事実）として持ち、組み込みの型 `idmagic_mcp_operation` の定義をたどって「この主体はこの接続先と、そのスコープを使えるか」を判定する。
割当は登録 ID へ束縛した、利用者、Agent、WAG 発行ポリシーへの直接付与と、Group の成員（`group#member`）への付与だけを許す。
Group の成員は関係タプルを読まず、判定のたびに IdManagement の現在の所属から解決する。
テナントの認可モデルと独自の型は持たず、ツールごとの条件、承認、上限は MCP Gateway の規則が扱う（[AI エージェントの統制を二層に分ける判断](../../design/architecture/decisions.md#adr-arch-008)）。

最終判断の合成は `Authorizer` の評価器が担当する。
操作への管理ロールの割り当ては[認可設計](../../design/security/authorization.md)、グループの所属は [IdManagement](../identity-management/README.md) が定める。

このモジュールは、関係が成り立つかという事実を求め、評価器へ渡す。
外部の PDP へ差し替えても、合成の規則が重複しない。
要求と結果、アクションと規則の仕様バインディング、および HTTP 操作の生成表は共通のランタイム契約を使い、管理権限と操作の対応、可視性、表示への変換はこのモジュールに閉じる。
管理ロールの表示は関係タプルの保存先を要求せず、関係グラフの評価から独立した操作として実装する。
管理ロールの計算は純粋な計算のパッケージ `internal/rolepolicy` に置き、HTTP への変換はハンドラーで行う。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [認可モデル](features/model.md) | 廃止した認可モデルの要件の記録 |
| [関係タプル](features/relation-tuple.md) | 接続先の利用割当の一括の書き込みと一覧 |
| [関係の判定](features/check.md) | 組み込みの定義による判定と代行チェーンの合成 |
| [管理ロールの確認](../oauth2/features/admin-access.md#管理者によるロールポリシーの確認) | 可視なロール、権限、対応する HTTP 操作の表示。既存の規範 ID と HTTP 契約を維持する |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| データ設計 | [AccessControl のデータ](data.md#集約)、[関係の判定の設計](features/check.md#データ) | Aggregate とその関係。書き込みのバージョンと永続化は関係の判定の設計が、テーブルの定義はスキーマファイルが扱う |
| セキュリティ設計 | [AccessControl のセキュリティ](security.md#パースの境界のファズテスト) | パースの境界のファズテスト |
| 信頼性設計 | [関係の判定の設計](features/check.md#アーキテクチャ) | ストアの障害は判定不能として不許可にし、関係の判定の設計が扱う |

| 文書 | 内容 |
| --- | --- |
| [AccessControl の用語集](glossary.md) | このモジュールでの語義 |
| [AccessControl の標準仕様](standards.md) | 採用する外部標準仕様 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
