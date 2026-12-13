# System

## 責務と境界

サーバーの構築と結線、および共通の入口を扱う。
認可トランザクションを解決する API の境界、経路の分け方、起動時設定、過負荷のときの受け付けの制御、運用の資産がここに属する。

画面と表示言語は [Frontend](../frontend/README.md)、操作ごとの許可は公開 API を提供するモジュールが担当する。
起動時に組み立てる各プロセスの役割は[ランタイムアーキテクチャ](../../design/architecture/runtime.md)に示す。

このモジュールが決めるのは、どの経路へどの資格情報で到達できるかである。
業務データの認可は判断しない。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [運用](features/operations.md) | 運用の資産による SLO の検証、プローブ、クエリの期限 |
| [起動時設定](features/startup-configuration.md) | 起動時設定の検証、設定の参照文書、機能のレジストリ |
| [アドミッションコントロール](features/admission-control.md) | 飽和したときの優先度による拒否と、経路の優先度の参照文書 |
| [API の境界](features/api-boundary.md) | 非推奨のインターフェース、テナント横断の操作の入口、ゲートウェイの許可リスト |
| [HTTP API の共通の振る舞い](features/http-api.md) | エラーの形式、ページサイズとカーソルとページ送りのヘッダー、ボディと文字列の長さの上限、セキュリティヘッダー、レートリミットの拒否の形式、管理 API の冪等要求 |

System の機能は機能スライスを持たず、組み立て地点と共有の部品が実装する。

| 機能 | 実装する部品 |
| --- | --- |
| [運用](features/operations.md) | プローブ、運用のマニフェスト、永続化の共通のアダプター |
| [起動時設定](features/startup-configuration.md) | 起動時設定の検証、機能の登録簿、[設定リファレンス](../../operations/configuration.md)の生成 |
| [アドミッションコントロール](features/admission-control.md) | 優先度クラスの分類、入場の上限のミドルウェア、[経路の優先度リファレンス](../../operations/route-priority.md)の生成 |
| [API の境界](features/api-boundary.md) | 経路の種類ごとの認可、非推奨のヘッダー、ゲートウェイの許可リスト |
| [HTTP API の共通の振る舞い](features/http-api.md) | HTTP 応答の共通処理、ランタイム契約の検証、起動処理のボディ上限のミドルウェア、冪等要求の受付と暗号化した応答の保存 |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [API の境界](features/api-boundary.md#概要) | API と UI の方式はシステムのアプリケーション設計が扱い、このモジュールは経路の分け方をAPI の境界で定める |
| データ設計 | [System のデータ](data.md#集約) | 業務状態の担当と、共通基盤の冪等要求の受付記録 |
| インフラストラクチャ設計 | [配置の設計](../../design/architecture/deployment.md#共通トポロジー) | システムのインフラストラクチャ設計と配置の設計が扱う |
| セキュリティ設計 | [API の境界](features/api-boundary.md#認可トランザクション)、[認可設計](../../design/security/authorization.md#主体の種類) | 認可トランザクションは API の境界が、システム全体の認可は認可設計が扱う |
| 信頼性設計 | [運用](features/operations.md#概要) | プローブは運用が、システム全体の可用性は信頼性設計が扱う |
| 性能設計 | [アドミッションコントロールの設計](features/admission-control.md#アーキテクチャ)、[キャパシティ設計](../../design/performance/capacity.md#仮定値と実測値) | 過負荷のときの受け付けの制御はアドミッションコントロールの設計が、キャパシティの計画はキャパシティ設計が扱う |

| 文書 | 内容 |
| --- | --- |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
