# Frontend

## 責務と境界

ブラウザーの画面と、それを配信して公開 API へ中継するゲートウェイを扱う。
表示言語、認可トランザクションの表示、管理コンソールとアカウントポータルの OIDC RP、入力とエラーの表示を担当する。
実装は `idmagic/frontend/` にあり、サーバーとは公開 HTTP 契約で接続する。
業務状態を保存する Go パッケージとデータベースを共有しない。

[System](../system/README.md) がサーバーの組み立てと[認可トランザクション](../system/features/api-boundary.md#認可トランザクション)を担当する。
公開 API を持つモジュールが認可と業務状態の更新を行う。

SPA とゲートウェイはサーバーと同じリリースで提供する。
別イメージの構築とブラウザーのキャッシュによるバージョンのずれがあっても、任意のバージョンの組み合わせをサポートする独立したリリース系列は保証しない。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [表示言語](features/localization.md) | 表示言語の解決、フォールバックとエラーの翻訳 |
| [ホステッド UI とポータル](features/hosted-ui.md) | デモの入口、失効セッションからの復帰、認可トランザクションの表示と OIDC RP |
| [管理コンソールのリソース操作](features/admin-console.md) | 一覧の件数と更新、専用の作成画面と資格情報の入力、システムコンソールのテナントの詳細、変更画面、確認 |

画面は `idmagic/frontend/src/features/`、HTTP の変換は `idmagic/frontend/src/api/`、辞書とロケールの解決は `idmagic/frontend/src/lib/`、中継設定は `idmagic/frontend/Caddyfile` と `idmagic/frontend/vite.config.ts` にある。
System から配置を移した要件と例は、既存の `REQ-SYSTEM-*` と `EX-SYSTEM-*` を維持する。
混在する画面と API の経路の保証、および中継の照合は、System の [API の境界](../system/features/api-boundary.md)を一次情報とする。

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [フロントエンド設計](../../design/application/frontend.md#全体構成)、[Frontend のページ](pages/README.md) | フロントエンドの構成と、機能モジュールに閉じない横断ページや共有の表示 |
| セキュリティ設計 | [ホステッド UI とポータル](features/hosted-ui.md#セキュリティ) | ブラウザー内のポータルのトークン |

| 文書 | 内容 |
| --- | --- |
| [Frontend の用語集](glossary.md) | 表示言語とデモの入口の語義 |
| [設計判断](decisions.md) | OIDC RP としてポータルを提供する判断 |
