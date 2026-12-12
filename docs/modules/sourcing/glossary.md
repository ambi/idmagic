# Sourcing の用語集

| 用語 | 定義 | 別名 |
|---|---|---|
| IdentitySource | あるアイデンティティ集団について IdMagic の外部で権威を持つシステムと、その関係を表すテナント単位の関連付け。取り込み元の種類、資格情報と登録情報、有効・無効、属性の対応付け、削除・無効化を上流の権威にどこまで従わせるかをまとめる。取り込み元との関連付けを持たない経路は本モジュールの対象外とする。 | source, アイデンティティソース, 取り込み元 |
| SourceCorrelation | 外部の取り込み元の不変 ID と、IdMagic 内部のプリンシパル（User / Group）を結ぶ関連付け。取り込みを冪等にし、名前や属性が変わっても同一性を失わないための基準となる。`scim` 機能では ScimUserRef / ScimGroupRef が、`directory` 機能では DirectoryUserCorrelation / DirectoryGroupCorrelation が該当する。 | correlation link, external identity link, 相関 |
| Ingestion | IdentitySource が権威を持つ状態を IdMagic 内部のプリンシパルへ反映する処理。作成、更新、無効化、削除は IdManagement が公開する冪等なコマンドインターフェースを通じて適用し、記録元へ取り込み元固有の関心事を持ち込まない。 | ingest, 取り込み |
| IngestionRun | 1 回の取り込みを観測する単位。対象の取り込み元、種類（完全な再同期か差分か）、開始と終了、適用件数、失敗を持つ。`directory` 機能では Connector が始めて完了を報告し、完全な再同期の範囲を決める。`scim` 機能は外部 IdP からのリクエスト単位で適用するため IngestionRun を持たない。 | ingestion run, 取り込み実行 |
| SourceCursor | 前回の取り込みがどこまで進んだかを表す、取り込み元ごとの位置情報。差分取り込みと再同期の境界を決める。完全再同期は、カーソルを破棄して全件を読み直す操作として定義する。 | sync cursor, カーソル |
| SourceDrift | 上流の取り込み元を正とする状態と IdMagic 内部の状態との乖離。取り込みの失敗、取り込み元での直接変更、相関情報の欠落などで生じ、検出と是正は取り込み元ごとの権威規則に従う。 | drift, 乖離 |
| DirectoryConnector | 閉域の Active Directory または LDAP と同じネットワークに置き、IdMagic へ外向きの接続だけを行う実行単位と、その IdMagic 側の登録。`directory` 機能において IdentitySource を兼ね、登録した公開鍵に対応する秘密鍵で署名した JWT で IdMagic を呼ぶ。 | Directory Connector, Connector |
| EnrollmentToken | 管理者が Directory Connector の作成または再発行で受け取り、Connector が公開鍵の登録に一度だけ使う、有効期限付きのシークレット。IdMagic はハッシュだけを保存する。 | enrollment token, 登録トークン |
| ScimClient | テナント単位の Bearer トークンを提示して SCIM プロビジョニング API を呼び出す外部エージェント。`scim` 機能において IdentitySource を駆動する側である。 |  |
