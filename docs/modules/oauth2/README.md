# OAuth2

## 責務と境界

OAuth 2.0 と OIDC のプロトコル群の全責務を扱う。
クライアントのメタデータと Dynamic Client Registration、認可の判断（認可、同意、認可コード、PAR、Device Authorization、RP-Initiated Logout）、トークンの発行とライフサイクル（アクセストークン、リフレッシュトークン、ID トークン、イントロスペクション、失効、UserInfo、Proof of Possession）、Discovery Metadata、Authorization Server Metadata、健全性の報告をこのモジュールに集約する。

本人の確認とセッションは [Authentication](../authentication/README.md)、クライアントへのアクセスの関門は [Application](../application/README.md) が担当する。
発行時の属性のクレームは [ClaimMapping](../claim-mapping/README.md) に、割当のクレームのための現在の割当は [AccessControl](../authorization/README.md) に、署名鍵は [SigningKeys](../signing-keys/README.md) に問い合わせる。

このモジュールが受け持つのは、それらの結果をプロトコルの語彙で組み立てて外部へ返す部分である。
マネージド型 MCP Gateway は、Gateway の登録が所有する上流と集約の設定から、トークンのスコープ、規則、承認とトークン交換で要求を転送する。
外部 OAuth の資格情報を使う転送は UpstreamOAuth に依頼し、本人の接続、更新、資格情報の保管をこのモジュールへ持ち込まない。
ApplicationCatalog からのクライアント管理にも公開操作を提供し、保存、関連付け、クレームとシークレットの更新をこのモジュールが担当する。
IdManagement からの完全削除では保存先ごとの本人の記録の削除、Agent の束縛では同じテナントのクライアントの存在照会だけを提供する。
保存先が要求側の小さな契約を直接満たし、本人データへ含める同意の表示値は組み立て地点で変換する。
本人のアカウント画面からの同意の一覧と取り消しも、同意の所有者であるこのモジュールが account の経路として提供し、Authentication には同意の知識を置かない。

ほかのモジュールの判断が要る箇所では、このモジュールが必要な契約をポートとして宣言し、組み立て地点で提供側の公開操作を結ぶ。

| 必要な判断 | 提供するモジュール | 結び方 |
| --- | --- | --- |
| ワークロードのアテステーションの検証 | `WorkloadIdentity` | 越えるのが提供側の公開契約の戻り値の型一つだけなので、変換のアダプターを挟まず、提供側のユースケースがポートを直接満たす |
| WAG の信頼の検証と交換の確定 | `WorkloadIdentity` | 検証済みの外部主体と発行ポリシーを受け取り、署名後に設定バージョンの確認と再生記録の確定を依頼する |
| ID-JAG の発行者の信頼の解決 | `Authentication` | 組み立て地点が提供側の公開操作をポートへ渡す |
| 管理発行トークンの組み込みリソースの公開情報と、失効用の識別情報 | `ApiTokens` | 組み立て地点が ApiTokens のスコープと組み込みクライアントの ID から構築の入力を作る。業務スコープを共有ライブラリへ移さない |

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [クライアント](features/client.md) | 登録、メタデータの解決、クライアントの認証、クライアントシークレット |
| [認可](features/authorization.md) | 認可コードフロー、PKCE、PAR |
| [同意](features/consent.md) | 同意の付与、参照、撤回 |
| [デバイス認可](features/device.md) | Device Authorization Grant |
| [トークン](features/token.md) | 発行、ローテーション、イントロスペクション、失効、UserInfo、送信者制約、委譲、ID-JAG の発行と償還 |
| [WAG によるアクセストークンの発行](features/workload-authorization-grant.md) | 外部ワークロードに対する MCP リソース向けアクセストークンの発行 |
| [リソースアクセスの評価](features/resource-access.md) | 提示トークンの主体についての承認の起票と単回使用、登録した上流への交換 |
| [マネージド型 MCP Gateway](features/hosted-mcp.md) | Gateway の別途配置を不要にする登録、評価、資格情報の注入と逐次転送 |
| [承認リクエスト](features/approval.md) | Agent の操作に対する人間の承認（CIBA） |
| [Agent のガードレール](features/guardrail.md) | 管理者が宣言する発行の上限と、超過時の拒否と承認への降格 |
| [ログアウト](features/logout.md) | RP-Initiated Logout とバックチャネルのログアウト |
| [プロトコルのエンドポイント](features/protocol-endpoints.md) | Discovery Metadata と流量の制限 |
| [管理 API の認可](features/admin-access.md) | 管理 API のスコープとロールポリシー |

プロトコルのエンドポイントと管理 API の認可は機能スライスを持たない。
前者はルートの `handlers_http` が Discovery と流量の制限を扱う。
管理 API の認可は仕様バインディングの規則表を利用し、ロール一覧の計算と HTTP 表示は AccessControl が担当する。

## 文書

このモジュールが担当する SLO とキャパシティ要件は、[品質要件の割り当て](../../design/architecture/logical.md#品質要件の割り当て)から担当機能、設計、検証へ参照する。

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [互換のファサードと仕様バインディング](application.md#互換のファサードと仕様バインディング)、[標準仕様](standards.md#the-oauth-20-authorization-framework)、[OAuth2 のページ](pages/README.md#同意と承認) | プロトコルの形は標準仕様と TypeSpec が、管理 API はシステムのアプリケーション設計が扱う。同意・承認・本人の委任はページ設計に示す |
| データ設計 | [OAuth2 のデータ](data.md#集約)、[トークンの設計](features/token.md#データ) | Aggregate とその関係。トークンの有効期間と保持期間はトークンの設計が、テーブルの定義はスキーマファイルが扱う |
| セキュリティ設計 | [OAuth2 のセキュリティ](security.md#パースの境界のファズテスト) | パースの境界のファズテスト |
| 信頼性設計 | [トークン](features/token.md#概要)、[ログアウトの設計](features/logout.md#アーキテクチャ) | 署名の提供元の障害はトークンが、ログアウトの配信の再試行はログアウトの設計が扱う |

| 文書 | 内容 |
| --- | --- |
| [OAuth2 の用語集](glossary.md) | このモジュールでの語義 |
| [OAuth2 の標準仕様](standards.md) | 採用する外部標準仕様 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
