# WorkloadIdentity の用語集

| 用語 | 定義 | 別名 |
|---|---|---|
| WorkloadTrustBundle | テナントが登録する外部アテステーション発行者の信頼設定。トラストドメイン、発行者、JWKS の取得元またはインライン JWKS、受理する audience、外部 SVID の最大 TTL をまとめる。事前に登録した発行者だけを信頼し、Trust On First Use は許可しない。管理画面では「ワークロード ID 連携先」と呼び、その一覧の画面「ワークロード ID 連携」の中では「連携先」と略す。SPIFFE の語「信頼バンドル」は OIDC の発行者に当てはまらず、「ID プロバイダー」はユーザーがログインする外部 ID プロバイダーと紛れるので、画面では使わない。 |  |
| AgentWorkloadBinding | `WorkloadTrustBundle` の配下で、外部主体に対する glob パターンを同じテナントの既存 `Agent` に対応付けるレコード。パターンに一致しない主体や、複数の有効な関連付けに一致するため対象を一意に決められない主体は、フェイルクローズで拒否する。 |  |
| JwtSvid | OIDC 互換 JWT を通信形式とする外部アテステーショントークン。Kubernetes の投影 ServiceAccount トークン、クラウドのインスタンスアイデンティティトークン、SPIFFE JWT-SVID を包含する、主要な `subject_token` 種別。X.509-SVID（mTLS）は将来の拡張とする。 | JWT-SVID |
| TrustDomain | `WorkloadTrustBundle` がまとめる論理グループ名。`spiffe` の信頼設定では SPIFFE のトラストドメイン、`oidc` の信頼設定では運用者が定める発行者グループのラベル。 |  |
| WorkloadTrustBundleProfile | 信頼設定が掛ける検証の種別。`oidc` は OIDC 互換の JWT として検証し、`spiffe` は SPIFFE の JWT-SVID の規則を足す。登録時に決め、変えない。 | 種別 |
| FailClosed | 未登録の発行者、署名不正、期限切れ、パターン不一致、一意に決められない一致、対応先の `Agent` が `Active` でない場合のいずれでも、交換を拒否する方針。判定できない場合も「交換しない」側に倒す。 |  |
| System | `WorkloadIdentity` の検証ユースケースそのものを指す、人間の操作者を伴わない技術的な主体。 |  |
