# SCIM による取り込み

## 概要

この文書は、SCIM 2.0 のサーバーとして、Okta、Google Cloud Identity、Entra ID などの外部の IdP から User と Group の同期を受ける仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | `/Users` と `/Groups` の検索、作成、置換、部分更新、削除と、`/ServiceProviderConfig`、`/ResourceTypes`、`/Schemas` の Discovery |
| 行為者 | `ScimClient`（テナント単位の Bearer トークンを提示する外部のエージェント） |
| 扱わないもの | トークンの発行は `ApiTokens` が、User の無効化と削除の後の扱いは `IdManagement` が扱う |

## モデル

各テナントは `/realms/{realm_id}/scim/v2` を持つ。
サーバーは `/Users` と `/Groups`（GET、POST、GET/{id}、PUT/{id}、PATCH/{id}、DELETE/{id}）、`/ServiceProviderConfig`、`/ResourceTypes`、`/Schemas` を実装する。

属性は、User と Group の Aggregate へ直接対応付ける。

| SCIM | IdMagic |
| --- | --- |
| `Users.id` | `User.sub` |
| `Users.userName` | `User.preferred_username` |
| `Users.name.formatted` / `displayName` | `User.name` |
| `Users.emails` | `User.email`（primary、work、通信上の順序の優先順位で 1 件へ投影） |
| `Users.active` | `UserLifecycle.status == Active` |
| `Groups.id` | `Group.id` |
| `Groups.displayName` | `Group.name` |
| `Groups.members` | `GroupMember` のメンバーシップ |
| enterprise extension `employeeNumber` | `User.Attributes["employee_number"]` |
| enterprise extension `department` | `User.Attributes["department"]` |
| enterprise extension `manager.value` | `User.Attributes["manager_sub"]`（内部 `User.sub`。SCIM id 経由で解決） |

SCIM の `emails` は複数の値を持てるが、IdMagic の正規の User は、認証と通知に使う単一のメールアドレスだけを持つ。
User のレスポンスは、正規のメールアドレスがある場合だけ、単一の `type=work, primary=true` の要素へ正規化して返す。
入力の配列の全体を損失なく往復できることは保証しない。

スキーマの Discovery では、実装した範囲だけを広告する。
Group のメンバーシップは、直接所属する User だけを表し、Group の間の入れ子は保存しない。

Enterprise 拡張は `employeeNumber`、`department`、`manager` の三つの属性だけに対応し、`costCenter`、`division`、`organization` は対象外とする。
PATCH の `path` は、`employeeNumber` などの単純な名前と、Enterprise 拡張の URN で修飾した完全なパスの両方を受け付ける。

- **判断**：SCIM の多値のプロフィールのデータは、プロトコル専用の副次的なストアに持たず、IdMagic の正規の Aggregate へ投影する。ワイヤ表現を保存すると、正規のユーザー像が二つできてしまうからである。
- **判断**：未対応の複合属性（`phoneNumbers`、`addresses`）と入れ子の Group は、黙って捨てずに明示的に拒否する。気付かれないデータの損失と、認可の上で意味を持たない Group のグラフを生まないためである。

## 操作

### SCIM クライアントによるコレクションの検索

#### REQ-SOURCING-001 SCIM クライアントは Users と Groups のコレクションを検索できる

- SCIM クライアントが `/Users` または `/Groups` を検索したとき、Sourcing は、`filter` に一致するリソースの総数を `totalResults` に、`startIndex` から `count` 件のリソースを `Resources` に、返した件数を `itemsPerPage` に載せた SCIM の ListResponse を返す。
- `count` を省略した検索を受けたとき、Sourcing は、`ServiceProviderConfig` が広告する上限の 100 件を `count` として使う。
- 100 を超える `count` を受けたとき、Sourcing は、100 件まで返す。
- `count` に 0 を受けたとき、Sourcing は、リソースを返さず `totalResults` だけを返す。
- 1 未満の `startIndex` を受けたとき、Sourcing は、1 として扱う。
- Sourcing は、User の `userName`、`active`、`name.formatted`、`name.givenName`、`name.familyName`、`emails.value`、`id`、`meta.created`、`meta.lastModified`、`emails` の要素を選ぶ `emails[...]` と、Group の `displayName`、`id`、`meta.created`、`meta.lastModified`、`members` の要素を選ぶ `members[...]` を、属性ごとに許した演算子と `pr`、`and`、`or` でだけ絞り込む（RFC7644-VALUE-PATH）。
- 許していない属性か演算子を使う `filter`、または構文が不正な `filter` を受けた場合、Sourcing は、400 と scimType `invalidFilter` の SCIM のエラーで拒否する。
- 整数として読めない `startIndex` か `count`、または負の `count` を受けた場合、Sourcing は、400 と scimType `invalidValue` の SCIM のエラーで拒否する。
- 失効したか、期限を過ぎたか、別のテナントで発行したトークンを受けた場合、Sourcing は、401 の SCIM のエラーで拒否し、リソースを作成も変更もしない。
- 操作に必要な `scim:users:*` または `scim:groups:*` のスコープを持たないトークンを受けた場合、Sourcing は、403 の SCIM のエラーで拒否し、`WWW-Authenticate` に必要なスコープを示す。
- **例**：EX-SOURCING-001-01、EX-SOURCING-001-02、EX-SOURCING-001-03、EX-SOURCING-001-04

### SCIM クライアントによる Discovery

#### REQ-SOURCING-029 SCIM クライアントはスキーマとリソースの型の一覧を ListResponse で取得できる

- SCIM クライアントが `/Schemas` または `/ResourceTypes` を取得したとき、Sourcing は、対応するすべてのスキーマまたはリソースの型を `Resources` に、その件数を `totalResults` と `itemsPerPage` に、1 を `startIndex` に載せた SCIM の ListResponse を返す。
- `/Schemas` または `/ResourceTypes` の取得に `startIndex`、`count`、`sortBy`、`sortOrder` の引数を受けたとき、Sourcing は、それらを無視してすべてを返す。
- `/Schemas` または `/ResourceTypes` の取得に `filter` の引数を受けた場合、Sourcing は、値が空でも 403 の SCIM のエラーで拒否する。
- **判断**：RFC 7644 の 4 節は、照会の引数を無視することに加え、`filter` に 403 を返すことを勧める。絞り込んでいない全件を返すと、クライアントが条件を満たしたと誤解するためである。

### SCIM クライアントによる User の同期

#### REQ-SOURCING-033 SCIM の AD 連携拡張は取り込み元と不変 ID を対応に記録する

- SCIM クライアントが User を作成したとき、Sourcing は、認証した API トークンの ID を SCIM の対応と一緒に記録する。
- [認証専用 Connector](directory.md#認証専用-connector-の作成) が信頼するトークンから `urn:ietf:params:scim:schemas:extension:idmagic:2.0:User` の `onPremisesImmutableId` を受けたとき、Sourcing は、16 バイトの標準 base64 表記を検証して SCIM の対応に記録する。
- 同じ取り込み元の別の User に記録した値、取り込み元が異なる User への書き込み、記録済みの値の変更または削除を受けた場合、Sourcing は、拒否する。
- 同じ拡張の `onPremisesUserPrincipalName` を受けたとき、Sourcing は、管理者が設定した文字列型のカスタム属性へ IdManagement の変更を通して保存する。
- 信頼する取り込み元が PUT で AD UPN を省略したとき、Sourcing は、設定済みの保存先属性の値を消し、記録済みの不変 ID を保持する。
- POST または PUT を受けたとき、Sourcing は、拡張のオブジェクトを受け付け、`schemas` に拡張 URN がなくても属性を処理する。
- PATCH を受けたとき、Sourcing は、URN で修飾したパスとパスを省いた拡張オブジェクトを受け付ける。
- 拡張属性を送った取り込み元が信頼されていないか、保存先の設定がない場合、Sourcing は、400 `invalidValue` で拒否する。
- 信頼する取り込み元への User のレスポンスを返すとき、Sourcing は、保存した拡張属性を含める。
- 信頼する取り込み元から Discovery を受けたとき、Sourcing は、拡張を広告する。

#### REQ-SOURCING-002 外部 IdP から SCIM でユーザーのライフサイクルを同期できる

- SCIM クライアントが `active=true` または `active` を省略して User を作成したとき、Sourcing は、`Active` の User を作り、201 と SCIM の User を返す。
- SCIM クライアントが `active=false` を指定して User を作成したとき、Sourcing は、`Disabled` の User を作り、201 と SCIM の User を返す。
- SCIM クライアントが User を作成または属性を変更したとき、Sourcing は、IdManagement の操作を通し、管理 API と同じ使用量の確認、作成または変更のイベント、下流への通知を伴わせる。
- SCIM クライアントが User を作成したとき、Sourcing は、User と SCIM の対応の記録を一緒に確定し、対応の記録の保存に失敗すると User を残さない。
- User の Hard Quota を超える作成を要求された場合、Sourcing は、422 と `scimType` を省略した SCIM のエラーで拒否し、User と対応の記録を作らず、使用量を変えない。
- SCIM クライアントが `active=false` を指定して User を更新したとき、Sourcing は、IdManagement の無効化を通して User を `Disabled` にする。
- SCIM クライアントが `active=true` を指定して `Disabled` の User を更新したとき、Sourcing は、IdManagement の再有効化を通して User を `Active` に戻す。
- SCIM クライアントが User を削除したとき、Sourcing は、IdManagement の削除の予約を通して User を `PendingDeletion` にし、204 を返す。
- User が `PendingDeletion` の間、Sourcing は、その User を取得と検索の結果と `totalResults` に含めず、その `id` への操作を 404 の SCIM のエラーで拒否する。
- 同じテナントのほかの User と同じ `userName` を指定された場合、Sourcing は、409 と scimType `uniqueness` の SCIM のエラーで拒否し、User を作成も変更もしない。
- 長さの上限を超える文字列を指定された場合、Sourcing は、400 と scimType `invalidValue` の SCIM のエラーで拒否し、User を作成も変更もしない。
- 存在しないか別のテナントの `id` を指定された場合、Sourcing は、404 の SCIM のエラーで拒否する。
- JSON として読めない本文を受けた場合、Sourcing は、400 と scimType `invalidSyntax` の SCIM のエラーで拒否する。
- **例**：EX-SOURCING-002-01、EX-SOURCING-002-02、EX-SOURCING-002-03、EX-SOURCING-002-04、EX-SOURCING-002-05

#### REQ-SOURCING-025 SCIM の二つの名前は一つの正規の名前へ投影される

- SCIM クライアントが User を作成または置換したとき、Sourcing は、次の表に従って正規の `User.name` に保存する名前を決める。

| `name.formatted` | `displayName` | 正規の名前 |
| --- | --- | --- |
| 文字列（空文字列を含む） | 文字列、省略、null | `name.formatted` の値 |
| 省略、null | 文字列 | `displayName` の値 |
| 省略、null | 省略、null | 空文字列 |

- 二つの名前のいずれかが文字列でも null でもない場合、Sourcing は、400 と scimType `invalidValue` の SCIM のエラーで拒否し、User を作成も変更もしない。
- 正規の名前が空でない User の SCIM 表現を返すとき、Sourcing は、正規の名前を `name.formatted` と `displayName` に返す。
- 正規の名前が空の User の SCIM 表現を返すとき、Sourcing は、`name.formatted` を空にし、`displayName` を省略する。
- SCIM クライアントがスキーマを取得したとき、Sourcing は、User の `displayName` を書き込み可能な単一の文字列として広告し、`name.formatted` と一つの正規の名前へ投影することを説明する。
- **判断**：既存の `name.formatted` の入力結果を保ち、別の名前の保存先を増やさずに `displayName` 単独の入力を使えるようにする。null は RFC 7643 の 2.5 節に従って未割当とする。

#### REQ-SOURCING-006 SCIM の複数メールアドレスを正規メールアドレスへ決定的に投影する

- SCIM クライアントが複数の `emails` を送ったとき、Sourcing は、`primary=true` の要素、`type` が大文字と小文字を区別せず `work` の最初の要素、通信上の最初の要素の順に一つを選び、その `value` だけを `User.email` に保存する。
- User がメールアドレスを持つ間、SCIM の User を返すとき、Sourcing は、`emails` に `type=work`、`primary=true` の要素を一つだけ返す。
- User がメールアドレスを持たない間、SCIM の User を返すとき、Sourcing は、`emails` を返さない。
- SCIM クライアントが `emails` の要素を選ぶ `path` の PATCH を送ったとき、Sourcing は、返す `emails` と同じ要素の列（メールアドレスのない User では空の列）に操作を適用し、その結果から同じ順位で一つを選び、`User.email` に保存する。
- SCIM クライアントがスキーマを取得したとき、Sourcing は、一件のメールアドレスへの投影と User のメンバーだけを広告し、`phoneNumbers`、`addresses`、Group のメンバーを広告しない。
- `primary=true` の要素が複数ある、要素がオブジェクトでない、`value` が空か文字列でない、`type` が文字列でない、または `primary` が真偽値でない `emails` を受けた場合、Sourcing は、400 と scimType `invalidValue` の SCIM のエラーで拒否し、User を変えない。
- 作成または置換で null か空の配列の `phoneNumbers` か `addresses` を受けたとき、Sourcing は、その属性を省いた要求と同じに扱う。
- 作成または置換で null でも空の配列でもない `phoneNumbers` か `addresses` を受けた場合、Sourcing は、400 と scimType `invalidValue` の SCIM のエラーで拒否し、User を変えない。
- PATCH の `path` に `phoneNumbers` か `addresses` を指定された場合、Sourcing は、400 と scimType `invalidPath` の SCIM のエラーで拒否し、User を変えない。
- **判断**：RFC 7643 の 2.5 節は、未割当、null、空の配列を同じ状態とみなす。値のない `phoneNumbers` と `addresses` は捨てるデータを持たないため、拒否せず省略と同じに扱う。IdMagic は正規のメールアドレスを一つだけ保存するので、`emails[type eq "home"].value` の PATCH が作る home の要素は、作成と置換で同じ要素を送ったときと同じく、既存の primary の要素より後の順位になり、`User.email` を変えない。
- **例**：EX-SOURCING-006-01、EX-SOURCING-006-02、EX-SOURCING-006-03、EX-SOURCING-006-04

#### REQ-SOURCING-007 SCIM Enterprise 拡張の User 組織属性に対応する

- SCIM クライアントが Enterprise 拡張の `employeeNumber`、`department`、`manager` を送ったとき、Sourcing は、それぞれ User の属性 `employee_number`、`department`、`manager_sub`（`manager` が指す SCIM の User の内部の `User.sub`）に保存する。
- User が Enterprise 拡張の属性を一つ以上持つ間、SCIM の User を返すとき、Sourcing は、`schemas` に Enterprise 拡張の URN を含め、その属性のオブジェクトを返す。
- User が Enterprise 拡張の属性を持たない間、SCIM の User を返すとき、Sourcing は、`schemas` に Enterprise 拡張の URN を含めない。
- SCIM クライアントがスキーマまたはリソースの型を取得したとき、Sourcing は、Enterprise 拡張のスキーマを `/Schemas` に、`/ResourceTypes` の User の `schemaExtensions` に広告する。
- PATCH の `path` に単純な名前（`employeeNumber`、`department`、`manager`）か、Enterprise 拡張の URN で修飾した完全なパスを受けたとき、Sourcing は、どちらも同じ属性として扱う。
- 文字列でない `employeeNumber` か `department` を受けた場合、Sourcing は、400 と scimType `invalidValue` の SCIM のエラーで拒否し、User を変えない。
- 空の `manager` か、同じテナントに存在しない SCIM の User を指す `manager` を受けた場合、Sourcing は、400 と scimType `invalidValue` の SCIM のエラーで拒否し、User を変えない。
- **例**：EX-SOURCING-007-01、EX-SOURCING-007-02、EX-SOURCING-007-03

### SCIM クライアントによるリソースの置換

#### REQ-SOURCING-003 外部 IdP は SCIM リソースを PUT で完全に置換できる

- SCIM クライアントが User または Group を PUT で置換したとき、Sourcing は、本文にない属性をデフォルト値（文字列は空、`active` は `true`）に戻し、200 と `id`、`meta.resourceType`、`meta.created`、`meta.lastModified`、`meta.location` を含むリソースを返す。
- 既存の値と異なる `id` を含む PUT を受けたとき、Sourcing は、本文の `id` を無視し、サーバーが割り当てた `id` を保つ。
- User の `userName` か Group の `displayName` のない PUT を受けた場合、Sourcing は、400 と scimType `invalidValue` の SCIM のエラーで拒否し、リソースを変えない。
- **例**：EX-SOURCING-003-01、EX-SOURCING-003-02、EX-SOURCING-003-03

### SCIM クライアントによるリソースの部分更新

#### REQ-SOURCING-004 外部 IdP による未対応の PATCH パスや読み取り専用属性への書き込みを拒否する

- SCIM クライアントが対応するパス（User の `userName`、`name`、`displayName`、`active`、`emails`、Enterprise 拡張の属性、Group の `displayName`、`members`）と、その要素を選ぶ `path`（User の `emails[...]`、Group の `members[...]` の remove。RFC7644-VALUE-PATH）への `add`、`replace`、`remove` を送ったとき、Sourcing は、その属性だけを更新し、ほかの属性を変えず、200 と更新後のリソースを返す。
- User の `displayName` または `name.formatted` への `add` と `replace` を送られたとき、Sourcing は、文字列を正規の名前に保存し、null を空に写し、文字列でも null でもない値を `invalidValue` で拒否する。
- User の `displayName` または `name.formatted` への `remove` を送られたとき、Sourcing は、正規の名前を空にする。
- User の `name` オブジェクトの `formatted` が文字列でも null でもない場合、Sourcing は、`invalidValue` で拒否し、User を変更しない。
- 二つの名前を一つの PATCH 操作列で更新するとき、Sourcing は、操作列の順に同じ正規の名前を更新する。
- `path` を省いた `add` か `replace` を受けたとき、Sourcing は、`value` のオブジェクトの各メンバーを、その名前を `path` にした操作として、`path` 付きの操作と同じ許可の一覧、読み取り専用の検査、値の検査で適用する。
- `path` を省いた操作の `value` が Enterprise 拡張の URN をキーにしたオブジェクトを含むとき、Sourcing は、その各メンバーを URN で修飾した `path` の操作として適用する。
- `path` を省いた操作の `value` が `displayName` と、null でない `name.formatted` を含むとき、Sourcing は、作成と置換と同じく `name.formatted` を正規の名前に保存する。
- `path` を省いた操作の `value` が `displayName` と、`formatted` が null か欠けた `name` を含むとき、Sourcing は、作成と置換と同じく `displayName` を正規の名前に保存する。
- `path` を省いた `add` か `replace` の `value` が空でないオブジェクトでない場合、Sourcing は、400 と scimType `invalidValue` の SCIM のエラーで拒否し、リソースを変えない。
- `path` を省いた `remove` を受けた場合、Sourcing は、400 と scimType `noTarget` の SCIM のエラーで拒否し、リソースを変えない。
- 対応する属性の一覧にないか、存在しない属性を指す `path` を受けた場合、Sourcing は、400 と scimType `invalidPath` の SCIM のエラーで拒否し、リソースを変えない。
- 読み取り専用の `id`、`meta`、`schemas` を指す `path` を受けた場合、Sourcing は、400 と scimType `mutability` の SCIM のエラーで拒否し、リソースを変えない。
- `op` が `add`、`replace`、`remove` のどれでもないか、RFC 7644 の PATCH の要件を満たさない本文を受けた場合、Sourcing は、400 と scimType `invalidValue` の SCIM のエラーで拒否し、リソースを変えない。
- **例**：EX-SOURCING-004-01、EX-SOURCING-004-02、EX-SOURCING-004-03、EX-SOURCING-004-04

### SCIM クライアントによる Group の同期

#### REQ-SOURCING-005 外部 IdP から SCIM でグループとメンバーシップを同期できる

- SCIM クライアントが Group を作成したとき、Sourcing は、Group を作り、201 と SCIM の Group を返す。
- SCIM クライアントが Group を作成、更新、削除するか所属を変えたとき、Sourcing は、IdManagement の操作を通し、管理 API と同じ使用量の確認、イベントと下流への通知を伴わせる。
- SCIM クライアントが Group を作成したとき、Sourcing は、Group、初期の所属と SCIM の対応の記録を一緒に確定し、対応の記録の保存に失敗すると Group と初期の所属を残さない。
- Group の Hard Quota を超える作成を要求された場合、Sourcing は、422 と `scimType` を省略した SCIM のエラーで拒否し、Group と対応の記録を作らず、使用量を変えない。
- SCIM クライアントが Group のメンバーを追加または削除したとき、Sourcing は、直接所属する User のメンバーシップを同期し、User の実効ロールに Group の付与可能なロールを反映する。
- SCIM クライアントが Group を更新したとき、Sourcing は、Group の属性とメンバーの追加と削除を一緒に確定し、途中で失敗するとどれも変えない。
- SCIM の Group を作成したとき、Sourcing は、Group を上流管理として記録し、管理権限を付与せず、IdManagement の REQ-IDMANAGEMENT-092 に従って明示的に委任された業務ロールだけを所属へ反映する。
- SCIM の Group を返すとき、Sourcing は、各メンバーに `type=User` を付ける。
- SCIM クライアントが Group を削除したとき、Sourcing は、Group を削除し、204 を返す。
- 同じテナントのほかの Group と同じ `displayName` を指定された場合、Sourcing は、409 と scimType `uniqueness` の SCIM のエラーで拒否し、Group を作成も変更もしない。
- 長さの上限を超える文字列を指定された場合、Sourcing は、400 と scimType `invalidValue` の SCIM のエラーで拒否し、Group を作成も変更もしない。
- 別のテナントの User を指すメンバーを受けた場合、Sourcing は、400 と scimType `invalidValue` の SCIM のエラーで拒否し、メンバーシップを作らない。
- `type` が `User` 以外のメンバーを受けた場合、Sourcing は、400 と scimType `invalidValue` の SCIM のエラーで拒否し、Group を変えない。
- **例**：EX-SOURCING-005-01、EX-SOURCING-005-02、EX-SOURCING-005-03

## セキュリティ上の考慮

SCIM のエンドポイントは、ユーザーのセッションではなく、`ApiTokens` が発行するテナント単位の API アクセストークンで認証し、操作ごとに `scim:users:*` と `scim:groups:*` のスコープを求める。
Discovery のエンドポイントは、`scim:` で始まるいずれかのスコープで参照できる。
全体で一つのトークンを共有する方式は、テナントの間の分離を破るので採らない。

トークンはテナントを束縛する。
要求したレルムがトークンのテナントと一致しなければ、リソースが存在するかを問わず拒否する。
取り込みの途中で解決する参照（Group のメンバー、Enterprise 拡張の `manager`）も同じテナントの中に限り、別のテナントの識別子を指す参照は `invalidValue` として拒否して保存しない。

`DELETE /Users/{id}` は即座の完全な削除にせず、削除を予約する。
理由は、[SCIM の User の削除を論理削除へ統合する](../decisions.md#scim-の-user-の削除を論理削除へ統合する)。

## 実現方式

### アーキテクチャ

User の変更では、すべてのメールアドレスの要素を検証した後、`primary=true`、大文字と小文字を区別しない `type=work`、ワイヤの上の先頭という優先順位で 1 件へ投影する。

`manager` は SCIM の ID への参照として受け取り、`ScimUserRef` を介して同じテナントの `User.sub` へ解決する。
レスポンスの `schemas` には、いずれかの Enterprise 拡張の属性を持つ場合だけ Enterprise 拡張の URN を含める。

`active` を `false` にする変更と、`DELETE /Users/{id}` による削除の予約は、User を直接保存せず、`UserLifecycle` のポートを通して IdManagement の User の操作で行う。
管理 API で止めたときと同じイベント、記憶済みの端末の失効、下流への通知、所有する Agent の無効化が伴う。

User と Group の作成と属性変更、Group の所属変更と削除は、`IdentityWrites` を通して IdManagement の `SourceCommands` へ渡す。
属性の解析と SCIM の ID の解決は Sourcing が行い、一意性、使用量、イベントと下流通知は既存の管理操作と共有する。
組み立て地点の `sourcingdeps` が両者を結ぶ。

`DELETE /Groups/{id}` は即時かつ完全である。
Group は個人識別情報を持たないからである。

### 信頼性

PostgreSQL では、User の作成と対応表、または Group の作成と初期所属と対応表を同じトランザクションで確定する。
User の使用量の加算も、このトランザクションに含める。
イベントと下流通知はコミット後に発行し、対応表の保存に失敗した作成からは発行しない。
上限超過の監査イベントは、作成を拒否しても発行する。

既存 Group の複数の所属を変更する操作は、一括のトランザクションにはしていない。
途中の失敗では変更済みの所属を補償するが、補償の成功は保証しない。
