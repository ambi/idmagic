# リポジトリ構成

この文書は、リポジトリの最上位のディレクトリと、開発工程の関心事ごとの置き場所を示す。
`docs/` の配置は[文書ガイド](../formats/documentation-guide.md)、バックエンドのモジュール内部の層と依存規則は[バックエンド設計](../design/application/backend.md)、フロントエンドのコードの置き場所は[フロントエンド設計](../design/application/frontend.md)が定める。

## ディレクトリ

```text
.
├── backend/           # IdMagic のモジュール、共有ライブラリ、cmd/
├── frontend/          # IdMagic の React UI と、配信用のリバースプロキシ
├── mcpgateway/        # 別に配布する製品 MCP Gateway。モジュール、cmd/、管理画面 frontend/、スキーマ
├── docs/              # 現在有効な要件、設計、手順、記述規約
├── spec/              # TypeSpec、派生表示、OpenAPI のリリース基準
│   └── modules/<module>/
├── infra/             # コンテナ、ローカル実行環境、データベーススキーマ
├── load/k6/           # テナント単位の OAuth SLO スモーク検査
├── mise.toml          # ツールのバージョンとリポジトリタスク
└── tools/             # 仕様、境界、互換性、描画、開発サイクルの道具
```

`spec/*.openapi.baseline.json` は `.ignore` で `rg`、`fd`、`ast-grep` のデフォルトの検索から外している。探すときは `rg --no-ignore-dot` か `git grep` を使う。

GitHub issue へ移る前の作業記録（`work-items/`）は撤去した。撤去の直前の状態は tag `work-items-archive` に残してあり、`git show work-items-archive:work-items/done/<ファイル>` で読める。

依存は `spec` から実装と派生成果物へ向かって流れる。`backend` のドメイン層とユースケース層のパッケージが、アダプターやランタイムへ逆向きに依存することはない。

## 開発工程との対応

| 関心事 | 配置 | 内容 |
| --- | --- | --- |
| 要件 | `docs/requirements/**` | 目的、機能要件、品質要件、外部規範 |
| 全体設計と運用 | `docs/{design,operations}/**` | 要件を実現する構造と仕組み、受け入れ、運用 |
| モジュール設計 | `spec/modules/**/*.tsp`、`docs/modules/**` | 共通の語彙と横断シナリオは `docs/modules/` の直下、モデルと API は TypeSpec、要件と状態遷移は機能仕様、受け入れの例は任意の付録、判断と仕組みは設計領域ごとの設計に書く |
| 文書と記録の形式 | `docs/formats/*.md` | 内容の担当と配置、仕様と設計の記述規則、変更の計画と完了 |
| 開発の進め方と手順 | `docs/development/*.md` | 仕様先行のワークフロー、環境、生成、CI、テスト、リリース |
| リリース固有の利用者向け差分 | `docs/releases/{changes,upgrades}/*.md` | 注目すべき変更の告知と、既存利用者が必要とする移行情報。現在状態は一次情報文書に書く |
| 手動の運用手順 | `docs/runbooks/*.md` | 障害時または手動作業の最中に読む手順 |
| ドメインモデル | `backend/<module>/(<feature>/)domain` | フレームワークに依存しないドメインモデル |
| アプリケーションロジック | `backend/<module>/(<feature>/)usecases` | フレームワークに依存しないユースケース |
| ポート | `backend/<module>/(<feature>/)ports` | HTTP、永続化、通知などのポート |
| アダプター | `backend/<module>/(<feature>/){handlers_http,db_postgres,...}` | HTTP、永続化、通知などのアダプター |
| ランタイム | `backend/cmd/`、`backend/cmd/internal/bootstrap` | 起動、依存注入 |
| インフラ基盤 | `infra` | インフラ基盤の設定コード |
| フロントエンド | `frontend` | フロントエンドコード |
| MCP Gateway | `mcpgateway` | Gateway の入口とモジュール。内部の層は `backend` と同じ規則に従う |
| MCP Gateway の管理画面 | `mcpgateway/frontend` | 実行ファイルに埋め込む React の画面。`frontend` とは依存の宣言もコードも共用しない |
