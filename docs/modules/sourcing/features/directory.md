# Directory Connector による取り込み

## 概要

この文書は、閉域の Active Directory と LDAP を取り込み元とする Directory Connector を、テナントに登録し、その呼び出しを認証し、Connector が送る差分から User と、選んだグループとその直接のメンバーシップを取り込む仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | Directory Connector の作成、登録、無効化、Connector の呼び出しの認証、User と Group の取り込みと取り込みの実行の記録、それらの管理画面 |
| 行為者 | テナント管理者、Directory Connector |
| 扱わないもの | 入れ子のグループの展開と、取り込んでいない User の所属は扱わない。Connector の実行環境、LDAP の読み取り、LDAP の属性から正規の属性への対応付けは [DirectoryConnector](../../directory-connector/README.md) が担当する。二つのモジュールの契約は Connector API だけである |

Directory Connector は、AD と同じ閉域のネットワークに置く実行単位であり、IdMagic へ外向きの接続だけを行う。
IdMagic は AD への到達経路も、AD の資格情報も持たない。

## モデル

| 項目 | 内容 |
| --- | --- |
| ID | IdMagic が採番する Connector の ID。Connector の JWT の `iss` と `sub` になる |
| 表示名 | 管理者が付ける名前。前後の空白を除いて保存し、200 文字まで |
| 状態 | `AwaitingEnrollment`、`Active`、`Disabled` |
| 登録トークン | 一回だけ使える、有効期限付きのシークレット。IdMagic は SHA-256 のハッシュと有効期限だけを保存する |
| 公開鍵 | 登録で受け取った JWK。P-256 の EC 鍵か 2048 ビット以上の RSA 鍵であり、秘密鍵の成分を持たない |
| 鍵の ID | 公開鍵の RFC 7638 のサムプリント |
| 時刻 | 作成、登録、最終接続、無効化の時刻 |

一つの Connector が一つの取り込み元を表し、取り込み元（[用語集](../glossary.md)の IdentitySource）の関連付けと資格情報を兼ねる。

Connector の呼び出しは、Connector の秘密鍵で署名した JWT を `Authorization: Bearer` で提示して認証する。
JWT の `aud` には、テナントの発行者識別子に `/directory-connector/v1` を続けた値を使う。

- **判断**：mTLS を採らないのは、エッジに証明書の転送の設定を求めず、Connector の秘密鍵を閉域から出さずに、鍵の更新と失効を IdMagic 側の登録の差し替えだけで行うためである。

### 取り込み

Connector は、取り込みの実行（[用語集](../glossary.md)の IngestionRun）を始め、User の項目のバッチ、続いて Group の項目のバッチを送り、送った項目の数を添えて実行の完了を報告する。
差分の位置（SourceCursor）は Connector の手元だけに置き、IdMagic は保存しない。
Connector を再導入して位置を失ったときは、完全な再同期で回復する。

| 項目 | 内容 |
| --- | --- |
| 実行の種類 | `full` は取り込み元の全件を送る完全な再同期、`incremental` は前回からの差分である |
| 実行の状態 | `running`、`completed`、`superseded` |
| User の項目 | 外部の不変 ID、削除かどうか、有効かどうか、`preferred_username`、`name`、`given_name`、`family_name`、`email`、`employee_number`、`department`、`on_premises_immutable_id` |
| 外部の不変 ID | AD の `objectGUID` や LDAP の `entryUUID` のような、名前の変更で変わらない ID。1 から 256 文字の文字列であり、正規化せずに比べる |
| 対応 | Connector と外部の不変 ID の組から内部の User か Group への対応（[用語集](../glossary.md)の SourceCorrelation）と、その対応が最後に現れた実行 |
| Group の項目 | 外部の不変 ID、削除かどうか、`name`、`members`（直接のメンバーの User の外部の不変 ID） |
| Group のメンバー | 一つの実行で同じ Group の項目に送られた `members` の和。メンバーの多い Group は、同じ外部の不変 ID の項目を複数のバッチに分けて送る |
| バッチ | Connector が付けたバッチの ID、項目のダイジェスト、項目ごとの結果 |
| 項目の結果 | `created`、`updated`、`unchanged`、`deleted`、`failed` のどれか。`failed` はエラーコードを持つ |
| 項目の種類 | `user` か `group`。失敗の一覧と保留の候補が、どちらの項目かを示す |

User の属性の対応は SCIM と同じであり、`employee_number` と `department` は User の同名の属性に保存する。
`on_premises_immutable_id` は、Entra のドメインフェデレーションの sourceAnchor にする値であり、User の同名の組み込みの属性に保存する。SCIM はこの属性を変えない。
取り込んだ User は、パスワードを持たず、メールアドレスを確認済みとし、CSV のインポートが変更しない取り込み元の管理下の User になる。

- **判断**：User を外部の不変 ID で相関し、ユーザー名で既存の User に結び付けない。名前の一致だけで結び付けると、取り込み元の別人が既存のアカウントを乗っ取れるからである。

取り込んだ Group は、SCIM の Group と同じく上流管理の Group であり、管理権限を付与しない（IdManagement の REQ-IDMANAGEMENT-092）。
Group の所属は、この Connector が対応を持つ User の分だけを取り込み元に合わせ、ほかの経路で加えた User の所属を変えない。

- **判断**：Group も外部の不変 ID で相関し、名前で既存の Group に結び付けない。取り込み元で同じ名前のグループを作るだけで、既存の Group に付いたアプリケーションの割り当てを得られないようにするためである。

## 状態遷移

### DirectoryConnectorLifecycle

作成直後の Connector は登録待ちであり、登録トークンで公開鍵を登録すると呼び出せるようになる。
再発行は登録済みの公開鍵を破棄して登録待ちへ戻す。
無効化は終端であり、置き換えるときは新しい Connector を作る。

<!-- spec:state-machine idmagic/sourcing/testdata/DirectoryConnectorLifecycle.statemachine.json -->

| State | Kind | Meaning |
| --- | --- | --- |
| AwaitingEnrollment | initial | 登録トークンを発行し、公開鍵の登録を待っている |
| Active | — | 公開鍵を登録し、その鍵で署名した JWT で呼び出せる |
| Disabled | terminal | 管理者が無効化した。登録も呼び出しも受け付けない |

| From | Event | Guard | To | Effects |
| --- | --- | --- | --- | --- |
| AwaitingEnrollment | Connector による登録 | 登録トークンが一致し、有効期限内であり、公開鍵が条件を満たす | Active | DirectoryConnectorEnrolled |
| AwaitingEnrollment | 管理者による登録トークンの再発行 | — | AwaitingEnrollment | DirectoryConnectorEnrollmentReissued |
| Active | 管理者による登録トークンの再発行 | — | AwaitingEnrollment | DirectoryConnectorEnrollmentReissued |
| AwaitingEnrollment | 管理者による Connector の無効化 | — | Disabled | DirectoryConnectorDisabled |
| Active | 管理者による Connector の無効化 | — | Disabled | DirectoryConnectorDisabled |

| State | Connector による登録 | Connector による接続の報告 | 管理者による登録トークンの再発行 | 管理者による Connector の無効化 |
| --- | --- | --- | --- | --- |
| AwaitingEnrollment | → Active（登録トークンが一致し、有効期限内であり、公開鍵が条件を満たす）<br>拒否：401 invalid_token（登録トークンが一致しないか、有効期限を過ぎている）<br>拒否：400 invalid_request（公開鍵が条件を満たさない） | 拒否：401 invalid_token | → AwaitingEnrollment | → Disabled |
| Active | 拒否：401 invalid_token | 何もしない | → AwaitingEnrollment | → Disabled |
| Disabled | 拒否：401 invalid_token | 拒否：401 invalid_token | 拒否：409 directory_connector_disabled | 何もしない |

<!-- /spec:state-machine -->

### IngestionRunLifecycle

取り込みの実行は `running` で始まる。
完全再同期の無効化がしきい値を超えると `awaiting_approval` になり、承認後は `applying` を経て `completed` になる。
同じ Connector の新しい実行は、`running` と `awaiting_approval` を `superseded` にする。

<!-- spec:state-machine idmagic/sourcing/testdata/IngestionRunLifecycle.statemachine.json -->

| State | Kind | Meaning |
| --- | --- | --- |
| Running | initial | バッチを受け付けている |
| AwaitingApproval | — | 候補を保存し、管理者の承認を待つ |
| Applying | — | 保存した候補を適用している。失敗時は承認の再送で再開する |
| Completed | terminal | Connector が完了を報告した。記録したバッチの再送だけに答える |
| Superseded | terminal | 同じ Connector の新しい実行が始まり、打ち切られた。記録したバッチの再送だけに答える |
| Discarded | terminal | 管理者が候補の無効化を破棄した |

| From | Event | Guard | To | Effects |
| --- | --- | --- | --- | --- |
| Running | Connector による取り込みの実行の完了 | 項目数が一致し、増分かしきい値以内の完全再同期である | Completed | — |
| Running | Connector による取り込みの実行の完了 | 項目数が一致し、完全再同期の候補がしきい値を超える | AwaitingApproval | DirectoryIngestionRunHeld |
| Running | Connector による取り込みの実行の開始 | 同じ Connector の新しい実行である | Superseded | — |
| AwaitingApproval | Connector による取り込みの実行の開始 | 同じ Connector の新しい実行である | Superseded | — |
| AwaitingApproval | 管理者による保留した無効化の承認 | — | Applying | DirectoryIngestionRunApproved |
| Applying | 管理者による保留した無効化の承認 | 保存した候補の適用が終わった | Completed | — |
| AwaitingApproval | 管理者による保留した無効化の破棄 | — | Discarded | DirectoryIngestionRunDiscarded |

| State | Connector による取り込みの実行の開始 | Connector による User か Group のバッチの送信 | Connector による取り込みの実行の完了 | 管理者による保留した無効化の承認 | 管理者による保留した無効化の破棄 |
| --- | --- | --- | --- | --- | --- |
| Running | → Superseded | 何もしない | → Completed（項目数一致、増分かしきい値以内）<br>→ AwaitingApproval（項目数一致、しきい値超過）<br>拒否：409 ingestion_run_incomplete（項目数不一致） | 拒否：409 ingestion_run_closed | 拒否：409 ingestion_run_closed |
| AwaitingApproval | → Superseded | 何もしない（記録済みの同一バッチ）<br>拒否：409 ingestion_run_closed（新しいバッチ） | 何もしない | → Applying | → Discarded |
| Applying | 拒否：409 ingestion_run_busy | 何もしない（記録済みの同一バッチ）<br>拒否：409 ingestion_run_closed（新しいバッチ） | 拒否：409 ingestion_run_closed | → Completed（全候補を処理）<br>何もしない（未完了なら再開） | 拒否：409 ingestion_run_closed |
| Completed | 何もしない | 何もしない（記録済みの同一バッチ）<br>拒否：409 ingestion_run_closed（新しいバッチ） | 何もしない | 何もしない | 拒否：409 ingestion_run_closed |
| Superseded | 何もしない | 何もしない（記録済みの同一バッチ）<br>拒否：409 ingestion_run_closed（新しいバッチ） | 拒否：409 ingestion_run_closed | 拒否：409 ingestion_run_closed | 拒否：409 ingestion_run_closed |
| Discarded | 何もしない | 何もしない（記録済みの同一バッチ）<br>拒否：409 ingestion_run_closed（新しいバッチ） | 拒否：409 ingestion_run_closed | 拒否：409 ingestion_run_closed | 何もしない |

<!-- /spec:state-machine -->

## 操作

### 管理者による Connector の作成

#### REQ-SOURCING-008 Directory Connector の作成は、登録待ちの Connector と一回だけ使える登録トークンを返す

- 管理者が表示名を指定して Directory Connector を作成したとき、Sourcing は、`AwaitingEnrollment` の Connector を作り、201 で Connector と登録トークンを返し、`DirectoryConnectorCreated` を発行する。
- 登録トークンを発行したとき、Sourcing は、`idmagic_dce_` に 32 バイトの乱数の base64url を続けた値を作り、発行時刻の 1 時間後を有効期限として記録する。
- 登録トークンを発行したとき、Sourcing は、トークンを応答で一度だけ返し、SHA-256 のハッシュだけを保存する。
- 表示名が空か空白だけの場合、Sourcing は、400 と `invalid_request` で拒否し、Connector を作らない。
- 表示名が 200 文字を超える場合、Sourcing は、422 と `field_length_exceeded` で拒否し、Connector を作らない。
- `admin` または `system_admin` のロールを持たない利用者が作成を要求した場合、Sourcing は、403 と `access_denied` で拒否し、Connector を作らない。
- **判断**：再発行がいつでもできるので、有効期間を長くする利点より、漏えいしたトークンで偽の Connector を登録される期間を短くすることを選ぶ。

### 管理者による Connector の一覧

#### REQ-SOURCING-013 Directory Connector の一覧は、テナントの Connector を作成順に、シークレットを含めずに返す

- 管理者が Directory Connector を一覧したとき、Sourcing は、テナントのすべての Connector を作成時刻の昇順に返す。
- 管理者が Directory Connector を一覧または取得したとき、Sourcing は、各 Connector の ID、表示名、状態、作成時刻と、記録した登録時刻、最終接続時刻、無効化時刻を返す。
- `Active` の Connector を一覧または取得したとき、Sourcing は、鍵の ID を返す。
- `AwaitingEnrollment` の Connector を一覧または取得したとき、Sourcing は、登録トークンの有効期限を返す。
- 管理者が Directory Connector を一覧または取得したとき、Sourcing は、登録トークンとそのハッシュを返さない。
- `admin` または `system_admin` のロールを持たない利用者が一覧を要求した場合、Sourcing は、403 と `access_denied` で拒否する。

### 管理者による Connector の取得

#### REQ-SOURCING-014 Directory Connector の取得は、要求したテナントの Connector だけを返す

- **上位の要件**：[REQ-SOURCING-013](directory.md#管理者による-connector-の一覧)
- 管理者が Directory Connector を取得したとき、Sourcing は、200 でその Connector を返す。
- 存在しないか別のテナントの Connector の ID を指定された場合、Sourcing は、404 と `directory_connector_not_found` で拒否する。
- `admin` または `system_admin` のロールを持たない利用者が取得を要求した場合、Sourcing は、403 と `access_denied` で拒否する。

### Connector による登録

#### REQ-SOURCING-009 Directory Connector の登録は、有効な登録トークンと公開鍵で Connector を `Active` にする

- `AwaitingEnrollment` の Connector の有効期限内の登録トークンと公開鍵の JWK を受けたとき、Sourcing は、Connector を `Active` にし、公開鍵と鍵の ID と登録時刻を保存し、登録トークンのハッシュを消し、`DirectoryConnectorEnrolled` を発行する。
- Connector を登録したとき、Sourcing は、200 で Connector の ID、鍵の ID、JWT の `aud` に使う値を返す。
- 登録トークンが要求したテナントの `AwaitingEnrollment` の Connector のものでないか、有効期限を過ぎている場合、Sourcing は、401 と `invalid_token` で拒否し、どの Connector も変えない。
- 公開鍵が P-256 の EC 鍵でも 2048 ビット以上の RSA 鍵でもないか、秘密鍵の成分を含む場合、Sourcing は、400 と `invalid_request` で拒否し、登録トークンを使用済みにしない。
- **判断**：使用済み、期限切れ、無効化済みのトークンを同じ応答で拒否し、トークンを持たない呼び出し元に Connector の有無と状態を明かさない。

### Connector による接続の報告

#### REQ-SOURCING-010 Directory Connector の呼び出しは、登録した鍵で署名した短命の JWT だけを認証する

- `Active` の Connector が登録した鍵で署名した JWT を提示して接続を報告したとき、Sourcing は、Connector の最終接続時刻を記録し、204 を返す。
- Sourcing は、`iss` と `sub` が Connector の ID であり、`aud` が登録の応答の値であり、`alg` が `ES256` か `PS256` であり、`exp` が検証の時刻の 5 分後までにあり、`jti` が未使用である JWT だけを、時計のずれを前後 60 秒まで許して認証する。
- JWT を認証したとき、Sourcing は、`jti` を使用済みとして 6 分間記録する。
- JWT がないか、形式、署名、`aud`、`exp`、`alg` のいずれかが条件を満たさない場合、Sourcing は、401 と `invalid_token` で拒否し、最終接続時刻を変えない。
- 使用済みの `jti` を持つ JWT を提示された場合、Sourcing は、401 と `invalid_token` で拒否し、最終接続時刻を変えない。
- JWT の `iss` が要求したテナントの `Active` の Connector でない場合、Sourcing は、401 と `invalid_token` で拒否し、最終接続時刻を変えない。

### 管理者による登録トークンの再発行

#### REQ-SOURCING-011 登録トークンの再発行は、登録済みの鍵を破棄して Connector を `AwaitingEnrollment` に戻す

- **上位の要件**：[REQ-SOURCING-008](directory.md#管理者による-connector-の作成)
- `AwaitingEnrollment` か `Active` の Connector の登録トークンを管理者が再発行したとき、Sourcing は、Connector を `AwaitingEnrollment` にし、以前の登録トークンと公開鍵を破棄し、201 で Connector と新しい登録トークンを返し、`DirectoryConnectorEnrollmentReissued` を発行する。
- `Disabled` の Connector の再発行を要求された場合、Sourcing は、409 と `directory_connector_disabled` で拒否し、Connector を変えない。
- 存在しないか別のテナントの Connector の ID を指定された場合、Sourcing は、404 と `directory_connector_not_found` で拒否する。
- `admin` または `system_admin` のロールを持たない利用者が再発行を要求した場合、Sourcing は、403 と `access_denied` で拒否し、Connector を変えない。
- **判断**：鍵の更新と、漏えいが疑われる鍵の失効を、同じ一つの操作で行えるようにする。

### 管理者による Connector の無効化

#### REQ-SOURCING-012 Directory Connector の無効化は、以後の登録と呼び出しを拒否する

- `AwaitingEnrollment` か `Active` の Connector を管理者が無効化したとき、Sourcing は、Connector を `Disabled` にし、登録トークンのハッシュを消し、無効化時刻を記録し、200 で Connector を返し、`DirectoryConnectorDisabled` を発行する。
- `Disabled` の Connector を管理者が無効化したとき、Sourcing は、200 で Connector を返し、Connector を変えず、イベントを発行しない。
- 存在しないか別のテナントの Connector の ID を指定された場合、Sourcing は、404 と `directory_connector_not_found` で拒否する。
- `admin` または `system_admin` のロールを持たない利用者が無効化を要求した場合、Sourcing は、403 と `access_denied` で拒否し、Connector を変えない。

### Connector による取り込みの実行の開始

#### REQ-SOURCING-015 取り込みの実行の開始は、同じ Connector の進行中の実行を打ち切り、新しい実行を返す

- **上位の要件**：[REQ-SOURCING-010](directory.md#connector-による接続の報告)
- `Active` の Connector が `full` か `incremental` を指定して取り込みの実行を始めたとき、Sourcing は、`running` の実行を作り、201 で実行の ID、種類、状態、開始時刻を返す。
- Connector が取り込みの実行を始めたとき、Sourcing は、同じ Connector の `running` と `awaiting_approval` の実行を `superseded` にする。
- 同じ Connector の `applying` の実行があるか、開始、バッチ、完了、承認、破棄の処理が競合している場合、Sourcing は、409 と `ingestion_run_busy` で拒否し、要求の作用を行わない。
- 種類が `full` でも `incremental` でもない場合、Sourcing は、400 と `invalid_request` で拒否し、実行を作らない。
- **判断**：打ち切るのは、古い完全な再同期の完了が、新しい実行にだけ現れた User を無効にしないためである。

### Connector による User のバッチの送信

#### REQ-SOURCING-016 User のバッチは、Connector と外部の不変 ID で対応する User へ、作成、変更、無効化、削除の予約を反映する

- **上位の要件**：[REQ-SOURCING-010](directory.md#connector-による接続の報告)
- Connector が `running` の実行へ 1 件から 100 件の User の項目のバッチを送ったとき、Sourcing は、項目を送られた順に一件ずつ適用して確定し、200 でバッチの ID と、項目ごとの外部の不変 ID、結果、`failed` のエラーコードを返す。
- 対応のない外部の不変 ID の、削除でない項目を適用するとき、Sourcing は、IdManagement の作成を通し、項目の有効かどうかに合わせた `Active` か `Disabled` の User を作り、User と対応を一緒に確定し、`created` を返す。
- `ad_object_sid` を受け取ったとき、Sourcing は、Connector と外部の不変 ID の対応に保存する。
- 削除でない項目で `ad_object_sid` が省略された場合、Sourcing は、対応の SID を空にする。
- SID が変わる場合、Sourcing は、古い SID を失効させ、成功した項目の SID だけを認証に使えるようにする。
- 不正な SID を受け取った場合、Sourcing は、項目を `invalid_attribute` で拒否する。
- 対応のある外部の不変 ID の、削除でない項目を適用するとき、Sourcing は、項目にない任意の属性を空として User の属性を IdManagement の変更を通して置き換え、項目の有効かどうかに合わせて IdManagement の無効化か再有効化を通し、`updated` を返す。
- 対応のある User の属性と有効かどうか、および SID が項目と同じとき、Sourcing は、User を書かず、`unchanged` を返す。
- `custom_attributes` が指定されたとき、Sourcing は、カスタム属性を User へ投影し、省略されたキーの値を維持する。
- `custom_attributes` の値が空の場合、Sourcing は、その属性の値を消す。
- 定義のないキー、組み込み属性のキー、または単一値の文字列以外の定義を指定した項目を受け取ったとき、Sourcing は、`invalid_attribute` で拒否する。
- 対応のある外部の不変 ID の削除の項目を適用するとき、Sourcing は、IdManagement の削除の予約を通して User を `PendingDeletion` にし、`deleted` を返す。
- 対応のない外部の不変 ID の削除の項目か、対応の User が `PendingDeletion` か削除済みの削除の項目を適用するとき、Sourcing は、User を変えず、`unchanged` を返す。
- Sourcing が User を作成または変更するとき、Sourcing は、管理 API と同じ使用量の確認、作成または変更のイベント、ライフサイクルワークフローの捕捉と下流への通知を伴わせ、イベントの actor を `directory_connector` にする。
- 対応のある外部の不変 ID の項目を適用したとき、Sourcing は、結果が `failed` でもその対応にこの実行に現れた印を付ける。
- 対応のない既存の User か別の対応の User とユーザー名が衝突する項目の場合、Sourcing は、User を結び付けも作成も変更もせず、`failed` と `username_conflict` を返す。
- 同じテナントのほかの User とメールアドレスが衝突する項目の場合、Sourcing は、User を作成も変更もせず、`failed` と `email_conflict` を返す。
- 同じテナントのほかの User と `unique` の属性の値が衝突する項目の場合、Sourcing は、User を作成も変更もせず、`failed` と `attribute_conflict` を返す。
- 属性がテナントの属性スキーマに違反する項目の場合、Sourcing は、User を作成も変更もせず、`failed` と `invalid_attribute` を返す。
- User の Hard Quota を超える作成の項目の場合、Sourcing は、User と対応を作らず、使用量を変えず、`failed` と `quota_exceeded` を返す。
- 対応の User が `PendingDeletion` か削除済みである、削除でない項目の場合、Sourcing は、User を変えず、`failed` と `user_deleted` を返す。
- 作成で対応の保存に失敗した場合、Sourcing は、User を残さず、要求を失敗させる。
- JSON として読めない本文、空か 128 文字を超える `batch_id`、0 件か 101 件以上の項目、空か 256 文字を超えるかバッチの中で重複する外部の不変 ID、`preferred_username` のない削除でない項目のどれかを受けた場合、Sourcing は、400 と `invalid_request` で拒否し、どの項目も適用しない。
- 存在しないか、別の Connector か別のテナントの実行を指定された場合、Sourcing は、404 と `ingestion_run_not_found` で拒否する。
- **判断**：項目ごとに確定し、バッチを不可分にしない。途中で失敗したバッチは、同じバッチの再送が適用済みの項目を `unchanged` として回収する。
- **判断**：変わらない項目で User を書かないのは、完全な再同期で全件を送っても、変わらない User にイベントと下流への通知を出さないためである。

#### REQ-SOURCING-017 同じバッチの再送は、適用をやり直さずに最初の結果を返す

- **上位の要件**：[REQ-SOURCING-016](directory.md#connector-による-user-のバッチの送信)
- Sourcing がバッチのすべての項目を適用したとき、Sourcing は、バッチの ID、項目のダイジェスト、項目ごとの結果を実行に記録する。
- 実行に記録したバッチと同じ ID と同じ項目のバッチを受けたとき、Sourcing は、実行の状態を問わず、項目を適用し直さず、記録した結果を 200 で返す。
- 実行に記録したバッチと同じ ID で、項目の異なるバッチを受けた場合、Sourcing は、409 と `batch_conflict` で拒否し、どの項目も適用しない。
- `completed` か `superseded` の実行へ、記録していないバッチを送られた場合、Sourcing は、409 と `ingestion_run_closed` で拒否し、どの項目も適用しない。

### Connector による Group のバッチの送信

#### REQ-SOURCING-030 Group のバッチは、Connector と外部の不変 ID で対応する Group へ、作成、改名、所属の追加、削除を反映する

- **上位の要件**：[REQ-SOURCING-010](directory.md#connector-による接続の報告)
- Connector が `running` の実行へ 1 件から 100 件の Group の項目のバッチを送ったとき、Sourcing は、項目を送られた順に一件ずつ適用して確定し、200 でバッチの ID と、項目ごとの外部の不変 ID、結果、`failed` のエラーコードを返す。
- 対応のない外部の不変 ID の、削除でない項目を適用するとき、Sourcing は、IdManagement の作成を通して `name` の上流管理の Group を作り、Group と対応を一緒に確定し、`created` を返す。
- 対応の Group が存在しない、削除でない項目を適用するとき、Sourcing は、その対応を捨てて、対応のない項目と同じく Group を作る。
- 対応のある外部の不変 ID の、削除でない項目の `name` が Group の名前と異なるとき、Sourcing は、IdManagement の変更を通して Group の名前を `name` にする。
- 削除でない項目を適用するとき、Sourcing は、`members` のうち、この Connector の対応を持つ User を IdManagement の所属の操作を通して Group へ加え、対応のない外部の不変 ID を無視する。
- 対応のある Group の名前か所属を削除でない項目で変えたとき、Sourcing は、`updated` を返す。
- 対応のある Group の名前と所属を削除でない項目が変えなかったとき、Sourcing は、`unchanged` を返す。
- 対応のある外部の不変 ID の削除の項目を適用するとき、Sourcing は、IdManagement の削除を通して Group を削除し、対応を消し、`deleted` を返す。
- 対応のない外部の不変 ID か、対応の Group が存在しない削除の項目を適用するとき、Sourcing は、Group を変えず、`unchanged` を返す。
- Sourcing が Group を作成、変更、削除するか所属を変えるとき、Sourcing は、管理 API と同じ使用量の確認、イベント、下流への通知を伴わせ、イベントの actor を `directory_connector` にする。
- 削除でない項目を適用したとき、Sourcing は、結果が `failed` でもその対応にこの実行に現れた印を付け、項目の `members` をこの実行のその Group のメンバーとして記録する。
- 対応のないか別の対応の Group と名前が衝突する項目の場合、Sourcing は、Group を結び付けも作成も改名もせず、`failed` と `group_name_conflict` を返す。
- Group の Hard Quota を超える作成の項目の場合、Sourcing は、Group と対応を作らず、使用量を変えず、`failed` と `quota_exceeded` を返す。
- JSON として読めない本文、空か 128 文字を超える `batch_id`、0 件か 101 件以上の項目、空か 256 文字を超えるかバッチの中で重複する外部の不変 ID、前後の空白を除いた `name` が空か 100 文字を超える削除でない項目、空か 256 文字を超えるか項目の中で重複する `members` の値、バッチ全体で 1,001 件以上の `members` のどれかを受けた場合、Sourcing は、400 と `invalid_request` で拒否し、どの項目も適用しない。
- 同じバッチの再送、同じ ID で項目の異なるバッチ、閉じた実行へのバッチ、存在しない実行を受けた場合、Sourcing は、User のバッチ（[REQ-SOURCING-017](directory.md#connector-による-user-のバッチの送信)）と同じ応答を返す。
- **判断**：メンバーの多い Group を一つの項目に収めず、複数の項目の和にするのは、AD のグループが数万のメンバーを持ち、要求の本文の上限（64 KiB）に収まらないからである。

### Connector による取り込みの実行の完了

#### REQ-SOURCING-018 実行の完了は、完全な再同期に現れなかった対応済みの User を無効にする

- **上位の要件**：[REQ-SOURCING-010](directory.md#connector-による接続の報告)
- Connector が、`running` の実行の完了を、記録したバッチの項目数の和と同じ項目数で報告したとき、Sourcing は、以下のしきい値判定を行い、200 で実行を返す。
- 実行を `completed` にしたとき、Sourcing は、完了時刻を記録する。
- `full` の完了で、同じ Connector の対応を持つ `Active` の User のうち、この実行に現れなかった候補の件数が `accidental_deletion_count_threshold` を超えるか、その Active の User の総数に対する割合が `accidental_deletion_percent_threshold` を超える場合、Sourcing は、実行を `awaiting_approval` にし、User と Group（[REQ-SOURCING-031](directory.md#connector-による取り込みの実行の完了)）の候補と総数、判定したしきい値と保留時刻を保存し、候補の User を変更せず、200 で保留状態の実行を返し、`DirectoryIngestionRunHeld` を発行する。
- User の候補と Group の候補がどちらも 0 件か両方のしきい値以下の場合、Sourcing は、User の候補だけを IdManagement の無効化を通して `Disabled` にし、無効にした件数を実行に記録して `completed` にする。
- `awaiting_approval` の完了を再送されたとき、Sourcing は、候補と User とイベントを変えずに、200 で保留状態の実行を返す。
- `awaiting_approval` の実行では、Sourcing は、完了時刻を記録せず、後から送られた新しいバッチを 409 と `ingestion_run_closed` で拒否する。
- `incremental` の実行を完了したとき、Sourcing は、どの User も無効にしない。
- `completed` の実行の完了を報告されたとき、Sourcing は、実行も User も変えず、200 で実行を返す。
- 報告した項目数が、記録したバッチの項目数の和と一致しない場合、Sourcing は、409 と `ingestion_run_incomplete` で拒否し、実行も User も変えない。
- `superseded`、`applying`、`discarded` の実行の完了を報告された場合、Sourcing は、409 と `ingestion_run_closed` で拒否し、実行も User も変えない。
- 存在しないか、別の Connector か別のテナントの実行を指定された場合、Sourcing は、404 と `ingestion_run_not_found` で拒否する。
- **判断**：項目数を照合するのは、取りこぼしたバッチの User を、現れなかったものとして無効にしないためである。
- **判断**：削除ではなく無効にとどめるのは、取り込み元の検索範囲の設定の誤りで多数の User が現れなかったとき、取り込み元を直した次の同期で回復できるようにするためである。

#### REQ-SOURCING-031 実行の完了は、現れた Group の所属を取り込み元に合わせ、完全な再同期に現れなかった Group を削除する

- **上位の要件**：[REQ-SOURCING-018](directory.md#connector-による取り込みの実行の完了)
- Connector が `running` の実行の完了を受理されたとき、Sourcing は、しきい値の判定の前に、この実行に現れた Group ごとに、この Connector の対応を持つ User のうちこの実行でその Group のメンバーとして送られなかった User の所属を、IdManagement の所属の操作を通して外す。
- 所属を外すとき、Sourcing は、この Connector の対応を持たない User の所属を変えない。
- `full` の完了で、同じ Connector の対応を持ち存在する Group のうち、この実行に現れなかった Group を削除の候補とし、候補の件数が `accidental_deletion_count_threshold` を超えるか、その Group の総数に対する割合が `accidental_deletion_percent_threshold` を超える場合、Sourcing は、User の候補によらず実行を `awaiting_approval` にし、User と Group の候補と総数を保存し、どちらの候補も変更しない。
- User の候補と Group の候補がどちらも 0 件かしきい値以下の `full` の完了の場合、Sourcing は、Group の候補を IdManagement の削除を通して削除し、対応を消し、削除した Group の数を実行に記録する。
- `incremental` の実行を完了したとき、Sourcing は、どの Group も削除しない。
- **判断**：Group の削除をしきい値で止めるのは、Group の削除でアプリケーションの割り当てが失われ、取り込み元を直しても戻らないからである。User と別に判定するのは、Group の数が User より桁違いに少なく、User の総数に対する割合では検出できないからである。

### 管理者による取り込みの実行の照会

#### REQ-SOURCING-019 管理者は Connector の取り込みの実行の件数と失敗を照会できる

- 管理者が Connector の取り込みの実行を一覧したとき、Sourcing は、開始時刻の新しい順に最大 50 件の実行を、ID、種類、状態、開始と完了の時刻、バッチの数、項目の数、結果ごとの項目の数、無効にした User の数、削除した Group の数とともに返す。
- 管理者が取り込みの実行を取得したとき、Sourcing は、一覧と同じ項目に加え、`failed` の項目の種類、外部の不変 ID、エラーコード、バッチの ID を、バッチを記録した順に最大 100 件返す。
- 保留を記録した実行を照会したとき、Sourcing は、User と Group それぞれの候補件数と総数、判定時のしきい値、保留時刻、承認者、承認時刻、破棄時刻を返す。
- 管理者が候補を照会したとき、Sourcing は、その実行に保存した候補の種類、User か Group の ID と外部の不変 ID を、User の候補、Group の候補の順に、保存した順で、保存した順に、0 以上の `offset` と 1 以上 100 以下の `limit`（省略時 100）で返し、総件数を返す。
- 不正なページ指定を受けた場合、Sourcing は、400 と `invalid_request` で拒否する。
- 存在しないか別のテナントの Connector の ID を指定された場合、Sourcing は、404 と `directory_connector_not_found` で拒否する。
- 存在しないか別の Connector の実行の ID を指定された場合、Sourcing は、404 と `ingestion_run_not_found` で拒否する。
- `admin` または `system_admin` のロールを持たない利用者が照会を要求した場合、Sourcing は、403 と `access_denied` で拒否する。

### 管理者による無効化のしきい値の更新

#### REQ-SOURCING-020 管理者は Connector ごとに件数と割合のしきい値を変更できる

- Connector を作成したとき、Sourcing は、`accidental_deletion_count_threshold` を 500、`accidental_deletion_percent_threshold` を 20 にする。
- 管理者が Connector を取得または一覧したとき、Sourcing は、両方の設定値を返す。
- 管理者が両方のしきい値を更新したとき、Sourcing は、Connector の設定を保存して 200 で Connector を返し、`DirectoryConnectorThresholdsUpdated` を発行する。
- 件数が 0 以上 2,147,483,647 以下の整数でないか、割合が 1 以上 100 以下の整数でない場合、Sourcing は、400 と `invalid_request` で拒否し、設定を変えない。
- 設定を変更したとき、Sourcing は、保存済みの保留とその候補を変えず、自動で承認しない。
- 存在しないか別テナントの Connector を指定された場合、Sourcing は、404 と `directory_connector_not_found` で拒否する。
- 管理者でない要求の場合、Sourcing は、403 と `access_denied` で拒否する。

### 管理者による保留した無効化の承認

#### REQ-SOURCING-021 承認は保存した候補だけを無効化か削除する

- 管理者が `awaiting_approval` の実行を承認したとき、Sourcing は、承認者と承認時刻を保存して `applying` にし、`DirectoryIngestionRunApproved` を発行し、保存した User の候補だけを IdManagement の無効化操作へ、Group の候補だけを IdManagement の削除操作へ渡し、全候補の処理後に `completed` と完了時刻を記録して 200 で実行を返す。
- 承認時に候補の User が不在、別テナント、対応を失っている、または `Active` でない場合、Sourcing は、その候補を無効化せずに処理済みにする。
- 承認時に候補の Group が不在か、その Group の対応を失っている場合、Sourcing は、その候補を削除せずに処理済みにする。
- Group の候補を削除したとき、Sourcing は、その対応を消し、削除した Group の数を実行に記録する。
- 適用が失敗した場合、Sourcing は、`applying` と候補を保持し、承認の再送で未処理の候補から再開する。
- `completed` の承認を再送されたとき、Sourcing は、User と実行を変えず 200 で実行を返す。
- `running`、`superseded`、`discarded` の承認の場合、Sourcing は、409 と `ingestion_run_closed` で拒否し、User を変えない。
- 操作が競合している場合、Sourcing は、409 と `ingestion_run_busy` で拒否し、User を変えない。
- 存在しないか別テナントの Connector を指定された場合、Sourcing は、404 と `directory_connector_not_found` で拒否する。
- 別 Connector か存在しない実行を指定された場合、Sourcing は、404 と `ingestion_run_not_found` で拒否する。
- 管理者でない要求の場合、Sourcing は、403 と `access_denied` で拒否する。

### 管理者による保留した無効化の破棄

#### REQ-SOURCING-022 破棄は候補の User と Group を変更しない

- 管理者が `awaiting_approval` の実行を破棄したとき、Sourcing は、実行を `discarded` にし、破棄時刻を保存して 200 で実行を返し、`DirectoryIngestionRunDiscarded` を発行し、候補の User と Group を変更しない。
- `discarded` の破棄を再送されたとき、Sourcing は、実行と User とイベントを変えずに 200 で実行を返す。
- その他の状態では、Sourcing は、409 と `ingestion_run_closed` で拒否し、実行と User を変えない。
- 操作が競合している場合、Sourcing は、409 と `ingestion_run_busy` で拒否し、実行と User を変えない。
- 対象の不在か権限不足の場合、Sourcing は、承認と同じ条件で拒否する。

### 管理画面での Connector の管理

#### REQ-SOURCING-023 管理画面の登録トークンは、発行の応答を受けた画面にだけ表示する

- 管理者が管理画面で Connector を作成するか登録トークンを再発行したとき、Sourcing は、応答の登録トークンを、その画面に再表示できない値として表示する。
- 管理者が画面を再読み込みするか別の画面へ移ったとき、Sourcing は、登録トークンを再び表示しない。
- 登録トークンを表示するとき、Sourcing は、登録トークンを URL とブラウザーの保存領域に置かない。
- `Active` の Connector の再発行を管理者が選んだとき、Sourcing は、登録済みの鍵を破棄して同期が止まることの確認を求め、確認の前に再発行を要求しない。
- 管理者が Connector の無効化を選んだとき、Sourcing は、取り消せないことの確認を求め、確認の前に無効化を要求しない。
- `Disabled` の Connector を表示するとき、Sourcing は、再発行と無効化の操作を表示しない。
- 作成、再発行、無効化が拒否された場合、Sourcing は、エラーを表示し、登録トークンを表示しない。
- **判断**：トークンがあれば偽の Connector を登録できるため、利便性のために画面の間で引き継がない。失くしたときは再発行で回復する。

#### REQ-SOURCING-024 管理画面の Connector の詳細は、状態、最終接続時刻、実行の件数と失敗を表示する

- **上位の要件**：[REQ-SOURCING-019](directory.md#管理者による取り込みの実行の照会)
- 管理者が Connector の詳細を開いたとき、Sourcing は、状態、作成時刻、最終接続時刻と、記録した登録時刻と無効化時刻を表示する。
- `AwaitingEnrollment` の Connector の登録トークンの有効期限の時刻以降に詳細を表示するとき、Sourcing は、期限が切れたことと再発行で回復できることを表示する。
- 管理者が Connector の詳細を開いたとき、Sourcing は、取り込みの実行を、種類、状態、開始と完了の時刻、結果ごとの項目の数、削除した Group の数とともに開始時刻の新しい順に表示する。
- 実行が保留を記録しているとき、Sourcing は、User と Group それぞれの候補件数と総数を表示する。
- 管理者が `failed` の項目を持つ実行の失敗の一覧を開いたとき、Sourcing は、項目の種類、外部の不変 ID、エラーコードの説明、バッチの ID を表示する。
- 実行の `failed` の項目の数が取得した項目の数より多い場合、Sourcing は、表示していない項目の数を表示する。
- 実行の取得に失敗した場合、Sourcing は、エラーを表示し、失敗が 0 件であるように表示しない。

### Connector による委譲認証の要求の取得と結果の送信

#### REQ-SOURCING-026 委譲の要求は暗号化して一度だけ配信し期限内の結果だけを受理する

- 有効な Connector が暗号化能力を登録したとき、Sourcing は、署名用とは別の公開 P-256 の JWK とその鍵の ID を登録済みの署名鍵に束縛する。
- 委譲対象の User の照合を求められたとき、Sourcing は、一意な要求 ID、tenant、Connector、鍵の ID、操作 `verify_password`、外部の不変 ID、パスワードと発行から 5 秒の期限を JWE `ECDH-ES` と `A256GCM` で暗号化し、Connector の要求キューへ置く。
- 指定された Connector に対応する代替識別子の照合を求められたとき、Sourcing は、操作 `verify_password_for_identifier` と、カスタム属性キーおよび提示された識別子を暗号化する。
- SCIM User の AD アカウントの関連付けの検証を求められたとき、Sourcing は、操作 `verify_source_anchor` と、objectGUID および sourceAnchor を暗号化する。
- 対応する Connector が異なるか委譲認証が無効の場合、Sourcing は、要求を作らず拒否する。
- 要求を保存するとき、Sourcing は、暗号文と相関用の情報だけを短期保持し、平文とパスワードのハッシュを保存せず、平文と暗号文をログとイベントに出さない。
- Connector が取得を要求したとき、Sourcing は、既存の JWT の認証を適用し、その tenant、Connector、鍵と設定の世代の未配信かつ期限内の要求を一件だけ返し、配信と同時に保存先の暗号文を消す。
- 取得できる要求がない場合、Sourcing は、最大 20 秒待ち、204 を返す。
- Connector が結果を送ったとき、Sourcing は、tenant、Connector、鍵と設定の世代、配信済みと期限内を検査し、最初の結果だけを確定する。
- 期限内で同じ世代の同じ結果を再送された場合、Sourcing は、成功を返す。
- 相反する結果、未知の結果値、未配信の要求、別の Connector、別テナントまたは期限切れの結果を受けた場合、Sourcing は、結果を拒否する。
- Connector が停止、再登録または設定変更した場合、Sourcing は、それ以前の要求の成功を認証へ使わない。
- 期限に達するか呼び出し元が切断した場合、Sourcing は、照合を失敗させ、要求を削除し、再配送しない。
- 過去の期限切れの要求を検出したとき、Sourcing は、残った暗号文と結果を削除する。
- 同じ Connector の期限内の未完了要求が 64 件に達した場合、Sourcing は、新しい照合を通信不能として拒否し、キューを増やさない。

### 認証専用 Connector の作成

#### REQ-SOURCING-032 管理者は信頼する SCIM の取り込み元を Connector に束縛できる

- 管理者が Connector の作成で SCIM API トークンの ID と任意の AD UPN の保存先カスタム属性キーを指定したとき、Sourcing は、それらを認証専用 Connector の設定として保存する。
- 同じテナントで同じ取り込み元を構成済みの場合、Sourcing は、作成を拒否する。
- 認証専用 Connector から取り込みの実行の開始を受けた場合、Sourcing は、409 で拒否する。

### SCIM User の委譲認証の関連付け

#### REQ-SOURCING-034 管理者は検証済みの AD アカウントを SCIM User に関連付けられる

- 管理者が認証専用 Connector と User ID、AD の objectGUID の標準 base64 表記を指定したとき、Sourcing は、User にローカルパスワードがなく、同じテナントの SCIM の対応に信頼する取り込み元と不変 ID が記録され、Connector が有効な委譲能力を持つことを確認する。
- 関連付けの検証を求められたとき、Sourcing は、Connector に objectGUID と sourceAnchor の照合を依頼する。
- 対象範囲に sourceAnchor を持つ AD エントリが一つだけあり、その objectGUID と指定値が一致した場合、Sourcing は、認証の対応を保存する。
- 不変 ID の欠落、重複、不一致または別の User に関連付け済みの AD アカウントを検出した場合、Sourcing は、関連付けを拒否し User を変更しない。
- 関連付け済みの User のパスワード照合を求められたとき、Sourcing は、objectGUID を使って照合を依頼する。
- Connector が停止したか委譲が無効の場合、Sourcing は、照合を拒否する。
- 管理者が関連付けの解除を要求したとき、Sourcing は、その認証の対応を消し、保留中の照合結果を無効にし、User と SCIM の対応を保持する。

### 管理者による委譲認証の設定

#### REQ-SOURCING-027 委譲の有効化は有効な暗号化鍵とローカルパスワードの不在を要求する

- テナントの管理者が委譲を有効にするとき、Sourcing は、Connector が有効で暗号化能力が現在の署名鍵に束縛され、対応する全 User がローカルパスワードを持たないことを検査してから設定する。
- いずれかの条件を満たさない場合、Sourcing は、409 と `delegation_unavailable` で拒否し、設定を変えない。
- 設定を変更したとき、Sourcing は、設定の世代を進め、未完了の要求を後から認証へ使わせない。
- 設定と資格情報の書き込みが競合したとき、Sourcing は、Authentication と同じテナント単位の排他でローカルパスワードの検査と設定の保存を実行する。
- Connector が停止または再登録した場合、Sourcing は、委譲対象であることをローカル認証への切り替えと解釈せず、新しい有効な能力が登録されるまで照合を拒否する。
- 権限不足、別テナントまたは CSRF の検査に失敗した場合、Sourcing は、既存の Connector 管理 API と同じ境界で拒否する。

### 管理者による委譲認証の診断

#### REQ-SOURCING-028 委譲認証の試験はシークレットを記録せず管理者だけへ結果を返す

- 管理者が対象 Connector の User の試験を要求したとき、Sourcing は、本番と同じ暗号化、配送と LDAP 照合で結果を求め、受理、資格情報の拒否、アカウントのロック、無効化、アカウントの期限切れ、パスワードの期限切れ、変更要求、Connector の通信不能またはディレクトリの通信不能の結果を返す。
- 対象の User がそのテナントと Connector に属さない場合、Sourcing は、404 と `directory_connector_not_found` で拒否し、要求を配送しない。
- 管理者が試験を要求したとき、Sourcing は、User と IP の認証の試行制限を適用し、制限中は AD へ送らず、429 と `rate_limited` を `Retry-After` とともに返す。
- 診断を実行したとき、Sourcing は、Cookie、ログインセッションと署名トークンを発行せず、パスワードと LDAP の診断原文を応答、永続状態、ログとイベントへ含めない。
- 管理者が詳細画面で委譲を操作するとき、Sourcing は、現在の有効性、暗号化能力の有無、設定と試験の成功または失敗を表示し、入力したパスワードを結果に再表示せず送信後に消す。

## セキュリティ上の考慮

Connector の管理 API は、`admin` または `system_admin` のロールを持つ、有効かつ認証済みの利用者の対話のセッションに限り、API アクセストークンでは到達できない。
作成と再発行は Connector の資格情報の元になるシークレットを返すので、API アクセストークンの発行と同じ扱いにする。

Connector の呼び出しのテナントは、要求の経路が解決したテナントで決まる。
JWT の `iss` は、そのテナントの Connector の ID として引き、別のテナントの Connector は存在しないものとして扱う。
`aud` を発行者識別子そのものにしないので、Connector の JWT は、同じ発行者の別の経路の受け手に通用しない。

IdMagic が保存するのは、登録トークンのハッシュと公開鍵だけである。
Connector の秘密鍵、AD のサービスアカウントの資格情報と利用者の平文のパスワードは、IdMagic のデータベース、API の応答、イベントのどれにも含まれない。
委譲認証では利用者の資格情報を含む暗号文を配送まで短期保持し、認証済みの Connector にだけ渡す（REQ-SOURCING-026）。
期限は暗号文を利用できる上限であり、WAL とバックアップを含む物理消去は保証しない。

取り込みの実行と対応は、それを作った Connector に属する。
Connector は、別の Connector の実行へバッチを送れず、別の Connector の対応の User と Group を変えられない。
外部の不変 ID が同じでも Connector が違えば別の対応であり、別の Connector の User にはユーザー名の衝突として、別の Connector の Group には名前の衝突として失敗する。
Group の所属に加えるのは、同じ Connector の対応を持つ User だけであり、Connector は別の Connector の User と、取り込んでいない User を Group に加えられない。

## 実現方式

### 委譲認証の配送と確定

未配信の暗号文、単回の配信と結果は Sourcing の PostgreSQL の配送状態で共有する。
Connector ごとの投入だけを短い advisory lock で直列化して上限を検査し、取得は `FOR UPDATE SKIP LOCKED` と配信状態の更新で一回に確定する。
取得の確定後に通信が切れた要求は再配送せず、元のログインを失敗させる。
同じ結果の再送に答えられるよう、結果だけは期限まで保持する。
要求の終了時の回収に加え、取得、投入と既存の保持期間のバッチが期限切れの状態を掃除する。
API プロセス単位のキューは、本番の別レプリカに接続した Connector へ配送できないため使わない。

設定とローカル資格情報の変更は別のテナント単位の排他を共有し、資格情報の書き込み中に委譲の有効化が追い越さないようにする。
この排他は LDAP と認証結果の待機中には保持しない。
Connector の revision が変わると未完了の要求は利用できなくなる。

### 無効化の保留と再開


しきい値はテナント一括ではなく、同期設定である Connector に保存する。
件数と割合の項目名、厳密な超過と論理和の比較は下流の Provisioning の設定とそろえる。
今回の保護は完全再同期の不在を理由とする無効化に適用し、バッチの明示的な無効化と削除、SCIM、下流の既存ガードの適用範囲は変えない。

同じ Connector の開始、バッチ、完了、承認、破棄は PostgreSQL のトランザクション単位の advisory lock で排他する。
排他用のトランザクションは作用の実行中保持し、競合は待たずに拒否する。
User のライフサイクル操作は既存の所有者が確定するため、この排他は全 User と実行の変更を一つのトランザクションにはしない。
メモリ構成では同じ単位の mutex で排他する。

保留では判定時の候補としきい値を保存し、承認では候補を再計算しない。
`applying` は新しい同期による失効を防ぎ、候補ごとの進捗によって承認の再送で再開できる。
無効化を試みた印を先に記録し、User の保存後に作用が失敗した場合も、再送は所有者の無効化操作へ戻る。
部分適用と無効化件数の制限は [Sourcing のリスク](../risks.md) が扱う。

保留の通知は監査イベントを使い、監査画面と実行の照会で確認できる。
メール通知は今回見送るが、恒久的な対象外にはせず、メール通知全般の追加、拡充時には対応対象に含める。
共有の通知基盤は既にあり、後続の対応では通知先の設定とテンプレートをその基盤へ接続する。
