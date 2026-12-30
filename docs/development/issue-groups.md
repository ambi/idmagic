# issue の作業領域

この文書は、[issue の分類](issue-labels.md)に加えて付ける、作業領域と確認する環境のラベルを定める。

## 作業領域

起票時に、同じ領域の作業を一覧にできるよう、主な作業領域を表す `group:*` を一つ付ける。
複数の領域にまたがる場合は、完了条件の中心となる成果で選ぶ。
たとえば、認証の手段を追加するなら `group:authentication`、複数の画面で使う入力部品の操作を揃えるなら `group:frontend-ui` を選ぶ。
着手時に成果の範囲が変わった場合は、ラベルも見直す。

既存の領域で扱いづらい作業を継続して一緒に検索する必要がある場合は、適用範囲を定めてこの表と GitHub のラベルに加える。
優先度は個々の issue の効果と時期から判断する。
たとえばワークロード認証の未完了の作業は `is:issue is:open label:"group:workload-identity"` で検索する。

| ラベル | 扱う作業 |
| --- | --- |
| `group:admin-governance` | 委任管理、特権管理、権限の申請とレビュー |
| `group:agent-governance` | Agent の責任者、権限の割り当て、行動の統制 |
| `group:api-contract` | 公開 API の共通規則、TypeSpec の宣言、契約の検査 |
| `group:authentication` | サインインの手段、認証の強度、認証セッション |
| `group:design-conformance` | 設計が定めた構造、依存関係、実装上の規則への追従 |
| `group:development-process` | 開発の進め方、CI、共通の検査と試験の実行基盤 |
| `group:directory-and-entra` | Directory Connector、Active Directory、Microsoft Entra ID との連携 |
| `group:federation-protocols` | OAuth、OIDC、SSF など、外部と連携するプロトコルの機能と拡張 |
| `group:frontend-ui` | 画面の共通操作、表示、文言、アクセシビリティ |
| `group:identity-management` | 利用者とグループの管理、登録、変更、インポート |
| `group:lifecycle-workflow` | ライフサイクルワークフローの起動、テンプレート、通知、実行 |
| `group:mcp-gateway` | MCP ゲートウェイ、接続先、評価と承認の入口 |
| `group:operations` | デプロイと運用の構成、監視、アラート、運用手順 |
| `group:release` | リリース成果物、更新の互換性、デプロイ前のリリース判定 |
| `group:retention-and-audit` | データの保持と消去、監査記録の確定、照会、集計 |
| `group:scale-availability` | 性能、資源の使用量、データ分割、単一障害への耐性 |
| `group:scim-provisioning` | SCIM の受信と下流へのプロビジョニング、差分同期 |
| `group:security-hardening` | 防御の強化と運用環境のセキュリティ前提の検査 |
| `group:spec-conformance` | 規範間の食い違い、規範と実装の不一致、規範に従う経路の間の不整合 |
| `group:system-console` | システム運用者の画面と API、テナントを横断する操作 |
| `group:tenant-configuration` | テナント構成の書き出しと取り込み、カスタムドメイン |
| `group:workload-identity` | SPIFFE などによるワークロードの認証と属性の引き継ぎ |

## 確認する環境

完了条件を確かめる環境に応じて、該当するラベルも付ける。

| ラベル | 付ける条件 |
| --- | --- |
| `requires:external-system` | 連携先のサービス、クライアント、独立した適合試験スイートなどを実際に使う必要がある |
| `requires:windows` | Windows 上で検証する必要がある |

必要な環境と確認する結果を issue 本文に書く。
たとえば Windows 端末から Entra の実テナントへのサインインを検証する issue には、両方のラベルを付ける。

## 仕様への参照

既存の仕様が設計や受け入れ条件の根拠になる場合は、issue 本文の該当箇所に規範 ID や TypeSpec シンボルを書く。
着手時に、宣言とそれを名指すテストと実装を `rg` で探す。
