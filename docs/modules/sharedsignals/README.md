# SharedSignals

## 責務と境界

Shared Signals Framework（SSF）と Continuous Access Evaluation Profile（CAEP）による、エージェントと人間の User のほぼリアルタイムな失効を扱う。
SSF の送受信に必要なストリームと Agent、User ごとの失効エポックを所有し、IdManagement、Authentication、OAuth2 の通知と外部の SET を失効エポックの更新へ変換する。

[IdManagement](../identity-management/README.md) が主体を停止し、[OAuth2](../oauth2/README.md) がアクセストークンの発行時刻を失効エポックと比較する。
SET の署名鍵は [SigningKeys](../signing-keys/README.md) が管理する。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [失効エポック](features/revocation.md) | 失効エポックの前進と、イントロスペクションへの即時の反映 |
| [SSF ストリームの管理](features/stream.md) | 送信側と受信側のストリームの登録、更新、無効化と再有効化、削除 |
| [受信側によるストリームの管理](features/stream-management.md) | 設定メタデータの公開と、許可した受信側による SSF 1.0 の標準の手順でのストリームの作成、変更、検証 |
| [SET の受信](features/receiver.md) | 外部の送信側からの SET の検証、主体の解決、失効エポックへの反映 |
| [SET の配送](features/transmitter.md) | 外部の受信側への CAEP のイベントの配送、再試行、配信不能、配信不能の配送のやり直し |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [標準仕様](standards.md#security-event-token-set) | 管理 API はシステムのアプリケーション設計に従い、受信のエンドポイントの形は標準仕様が定める |
| データ設計 | [SharedSignals のデータ](data.md#集約) | Aggregate とその関係。テーブルの定義はスキーマファイルが扱う |
| セキュリティ設計 | [SET の受信](features/receiver.md#セキュリティ上の考慮)、[受信側によるストリームの管理](features/stream-management.md#セキュリティ上の考慮)、[失効エポック](features/revocation.md#セキュリティ上の考慮) | 受信の検証はSET の受信が、受信側への許可の範囲は受信側によるストリームの管理が、エポックの公開の範囲は失効エポックのセキュリティ上の考慮の節が扱う |
| 信頼性設計 | [SET の配送の設計](features/transmitter.md#信頼性) | 配送の再試行と配信不能はSET の配送の設計が扱う |

| 文書 | 内容 |
| --- | --- |
| [SharedSignals の用語集](glossary.md) | このモジュールでの語義 |
| [SharedSignals の標準仕様](standards.md) | 採用する外部標準仕様 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
| [リスク](risks.md) | 既知の欠陥、技術的負債、受容したリスク |
