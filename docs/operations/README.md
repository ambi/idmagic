# 運用文書

この文書は、`docs/operations/` と `docs/runbooks/` に収めた運用文書の入口である。
稼働後のサービス管理と保守の責任、判断基準、そして人が手を動かす運用手順を定める。
品質目標、可用性と復旧の機構、デプロイの段取りはここに複製せず、それぞれの一次情報を参照する。

| 文書 | 内容 |
| --- | --- |
| [サービス管理](service-management.md) | SLO 評価、当番、障害対応、変更、サービス継続 |
| [保守](maintenance.md) | 定期作業、更新、キャパシティ確認、廃止と引渡し |
| [設定リファレンス](configuration.md) | プロセスごとの起動時の環境変数、デフォルト値、検証規則。コードから生成する |
| [経路の優先度リファレンス](route-priority.md) | 流入制御が飽和時に拒否する順序と、経路ごとの優先度クラス。コードから生成する |
| [運用手順](../runbooks/) | 人が手で実行する運用作業と障害対応の手順。作業一つにつき一つ置く |
| [Kerberos の導入](../runbooks/kerberos-setup.md) | AD の信頼、ブラウザー設定、導入確認と鍵の更新 |
| [IP の情報のデータの配置](../runbooks/ip-intelligence.md) | サインインのリスクが使う MMDB と Tor の出口の一覧の選択、取得、更新と確認 |
| [Entra のドメインフェデレーションの導入](../runbooks/entra-domain-federation.md) | Graph PowerShell による適用、読み戻した登録値の照合、端末と SSO の確認 |
| [MCP ゲートウェイの導入と運用](../runbooks/mcp-gateway.md) | セルフホスト型の構成の選択、配置、上流へ直接届かないことの確認、監査の突き合わせと障害対応 |
| [ログイン連携型 MCP Gateway の導入と運用](../runbooks/login-connected-mcp-gateway.md) | OIDC の段階のクレーム、Cloudflare のポータルと SCIM、ContextForge のチームへの対応付け |

## 関連する一次情報

| 知りたいこと | 一次情報 |
| --- | --- |
| 目標値と測定境界 | [品質要件](../requirements/quality.md) |
| 可用性と復旧の機構 | [可用性設計](../design/reliability/availability.md)、[リカバリ設計](../design/reliability/recovery.md) |
| 監視、ログ、トレースの設計 | [オブザーバビリティ設計](../design/observability/README.md) |
| デプロイと後退の段取り | [リリース](../development/release.md) |
| 要件を満たしたと判断する証拠 | [要件の群ごとの証拠](../development/testing-requirements.md#要件の群ごとの証拠) |

警報が `runbook_url` で指す手順は[運用手順](../runbooks/)にある。
恒久対策が規則になったときは、対策の記録ではなく、その規則を扱う一次情報文書または仕様へ反映する。
