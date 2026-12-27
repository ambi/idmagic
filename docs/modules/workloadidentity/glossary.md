# WorkloadIdentity の用語集

| 用語 | 定義 | 別名 |
|---|---|---|
| WorkloadTrustBundle | テナントが登録する外部アテステーション発行者の信頼設定。トラストドメイン、発行者、JWKS の取得元またはインライン JWKS、受理する audience、外部 SVID の最大 TTL をまとめる。事前に登録した発行者だけを信頼し、Trust On First Use は許可しない。管理画面では「ワークロード ID 発行元」と呼び、その一覧の画面と選択欄の中では「発行元」と略す。SPIFFE の語「信頼バンドル」は OIDC の発行者に当てはまらず、「ID プロバイダー」はユーザーがログインする外部 ID プロバイダーと紛れるので、画面では使わない。 |  |
| AgentWorkloadBinding | `WorkloadTrustBundle` の配下で、外部主体に対する glob パターンを同じテナントの既存 `Agent` に対応付けるレコード。パターンに一致しない主体や、複数の有効な関連付けに一致するため対象を一意に決められない主体は、フェイルクローズで拒否する。 |  |
| WAGProvider | テナントが登録する Workload Authorization Grant（WAG）の発行元の信頼設定。管理画面では、`WorkloadTrustBundle` とともに「ワークロード ID 発行元」と呼ぶ。 | WAG 発行元 |
| 識別クレーム | WAG の発行元の登録が定める、外部のエージェントの個体を識別する署名済みクレームの名前。その値を外部主体と呼ぶ。 | identity claim |
| WAGAgentLink | WAG の発行元の配下で、外部主体を登録済みの `Agent` に結び付けるレコード。値の完全一致で一つの個体を指す「個別」と、署名済みクレームの完全一致で集合を指す「条件」がある。glob パターンを使う `AgentWorkloadBinding`（関連付け）と区別し、「エージェントへの対応付け」と呼ぶ。 | エージェントへの対応付け |
| JwtSvid | OIDC 互換 JWT を通信形式とする外部アテステーショントークン。Kubernetes の投影 ServiceAccount トークン、クラウドのインスタンスアイデンティティトークン、SPIFFE JWT-SVID を包含する、主要な `subject_token` 種別。X.509-SVID（mTLS）は将来の拡張とする。 | JWT-SVID |
| TrustDomain | `WorkloadTrustBundle` がまとめる論理グループ名。`spiffe` の信頼設定では SPIFFE のトラストドメイン、`oidc` の信頼設定では運用者が定める発行者グループのラベル。 |  |
| WorkloadTrustBundleProfile | 信頼設定が掛ける検証の種別。`oidc` は OIDC 互換の JWT として検証し、`spiffe` は SPIFFE の JWT-SVID の規則を足す。登録時に決め、変えない。 | 種別 |
| FailClosed | 未登録の発行者、署名不正、期限切れ、パターン不一致、一意に決められない一致、対応先の `Agent` が `Active` でない場合のいずれでも、交換を拒否する方針。判定できない場合も「交換しない」側に倒す。 |  |
| System | `WorkloadIdentity` の検証ユースケースそのものを指す、人間の操作者を伴わない技術的な主体。 |  |
