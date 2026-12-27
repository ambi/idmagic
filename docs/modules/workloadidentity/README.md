# WorkloadIdentity

## 責務と境界

自律エージェントの実行環境に対するワークロードアイデンティティフェデレーションを担う。
テナントが登録した外部のアテステーションの発行者の信頼設定（`WorkloadTrustBundle`）と、外部の主体を既存の `Agent` に対応付ける `AgentWorkloadBinding` を扱う。
主なアテステーションの形式は、Kubernetes の投影 ServiceAccount トークン、クラウドのインスタンスアイデンティティトークン、SPIFFE JWT-SVID などの OIDC 互換の JWT である。
SPIFFE JWT-SVID は、種別が `spiffe` の信頼設定で、SPIFFE の規則を足して検証する。

IdMagic は SPIRE のサーバーやエージェントを同梱、運用せず、外部のアテステーションを検証する RP として動作する。
検証したアテステーションは OAuth2 の Token Exchange のグラント（RFC 8693）の subject として扱い、長期のシークレットを配布する専用の資格情報の経路は設けない。
`spiffe_jwt` のクライアント認証では、クライアントアサーションの JWT-SVID を検証し、要求のクライアントが関連付けの `Agent` に束縛されていることを確かめる。

[IdManagement](../identity-management/README.md) が Agent とクライアントの束縛を管理し、[OAuth2](../oauth2/README.md) が検証結果を使って発行と再送検知を行う。

信頼設定の入力支援では、外部発行者の Discovery 文書を読み、検証した JWKS URI を候補として返す。
GitHub Actions の主体を組み立てる入力支援では、公開リポジトリの ID を GitHub の公開 API から読む。
候補の取得は設定の登録と分け、接続先の保護は JWKS の取得と共通にする。

WAG では、専用の信頼登録を使って外部の主体を検証し、登録済みの Agent に対応付ける。
登録と対応付けの管理、対応先の決定、再生記録の確定は WorkloadIdentity が担う。OAuth2 は、対応先の Agent の状態、割当、ガードレールに基づいて発行を判断する。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [信頼設定と関連付けの管理](features/trust-configuration.md) | 信頼設定と関連付けの登録、更新、無効化と再有効化、削除、JWKS の再取得、発行者情報の読み込み、パターンの試行 |
| [アテステーションの交換](features/attestation-exchange.md) | 外部のアテステーションの検証と、対応先の `Agent` の一意な特定 |
| [WAG の発行元の信頼とエージェントへの対応付け](features/workload-authorization-grant.md) | WAG の発行元の信頼登録、WAG の検証、外部の主体の Agent への対応付け |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [WorkloadIdentity のページ](pages/README.md#ワークロード-id-発行元) | ワークロード ID 発行元（信頼設定）を管理するページの表示内容、状態と操作 |
| データ設計 | [WorkloadIdentity のデータ](data.md#集約) | Aggregate とその関係。テーブルの定義はスキーマファイルが扱う |
| セキュリティ設計 | [アテステーションの交換](features/attestation-exchange.md#セキュリティ上の考慮) | 交換の経路が管理者の権限を通らないことと、テナントの境界はアテステーションの交換のセキュリティ上の考慮の節が扱う |
| 信頼性設計 | [アテステーションの交換の設計](features/attestation-exchange.md#信頼性) | JWKS の取得の失敗の扱いはアテステーションの交換の設計が扱う |

| 文書 | 内容 |
| --- | --- |
| [WorkloadIdentity の用語集](glossary.md) | このモジュールでの語義 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
