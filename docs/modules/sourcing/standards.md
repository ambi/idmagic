# Sourcing の標準仕様

## System for Cross-domain Identity Management Core Schema

RFC 7643 — https://www.rfc-editor.org/rfc/rfc7643.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7643-SERVICE-PROVIDER-CONFIG | required | MUST | ServiceProviderConfig は authenticationSchemes を含み Bearer トークン方式を広告する。 |
| RFC7643-CORE-RESOURCES | partial | MUST | User と Group リソースを SCIM Core Schema に従って表現する。 |
| RFC7643-ENTERPRISE-EXTENSION | partial | SHOULD | User リソースは Enterprise 拡張（`urn:ietf:params:scim:schemas:extension:enterprise:2.0:User`）の employeeNumber、department、manager に、Discovery と CRUD / PATCH で対応する。 |

## System for Cross-domain Identity Management Protocol

RFC 7644 — https://www.rfc-editor.org/rfc/rfc7644.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7644-RESOURCE-OPERATIONS | required | MUST | User と Group リソースに作成、参照、置換、削除の操作を提供する。 |
| RFC7644-DELETE-SEMANTICS | partial | MUST | 削除した User の id に対する以後の操作は 404 を返し、コレクションの照会結果、Group の `members`、Enterprise 拡張の `manager` のいずれにも現れない。 |
| RFC7644-DELETE-USERNAME-RESERVED | partial | MUST | 削除済みの User は `userName` の一意性判定に残り、同じ `userName` での再作成は 409 の `uniqueness` になる（内部の User レコードは soft delete として残す）。 |
| RFC7644-PATCH | partial | SHOULD | User と Group リソースの部分更新を PATCH 操作で提供する。 |
| RFC7644-PATCH-PATH-OPTIONAL | required | MUST | User と Group の PATCH で `path` を省いた `add` と `replace` を受け入れ、`value` のオブジェクトの各メンバーを、その名前を `path` にした操作として、指定したときと同じ許可の一覧と値の検査で適用する。 |
| RFC7644-PATCH-PATH-OPTIONAL-ENTERPRISE | required | MUST | `path` を省いた `add` と `replace` の `value` で Enterprise 拡張の URN をキーにしたオブジェクトは、各メンバーを URN で修飾した `path` の操作として適用する。 |
| RFC7644-PATCH-PATH-OPTIONAL-INVALID | required | MUST | `path` を省いた `add` と `replace` の `value` が空でないオブジェクトでなければ `invalidValue`、`path` を省いた `remove` は `noTarget` で拒否する。 |
| RFC7644-PATCH-PATH-OPTIONAL-ID | required | MUST | `path` を省いた操作の `value` の `id`（名前の大文字と小文字は区別しない）は、文字列で、PATCH の対象のリソースの今の `id` と大文字と小文字を含めて一致するときだけ、変更のない項目として無視して残りのメンバーを適用する（Okta は Group の名前を変えるとき、`value` に今の `id` を含めて送る）。 |
| RFC7644-PATCH-PATH-OPTIONAL-READ-ONLY | required | MUST | `path` を省いた操作の `value` の、一致しない `id` と、`meta` と `schemas` は `mutability` で拒否する。 |
| RFC7644-VALUE-PATH | partial | SHOULD | 複合の複数値属性の要素を選ぶ `valuePath`（`attrPath "[" valFilter "]"`）を、User の `emails`（副属性 `value`、`type`、`primary`）と Group の `members`（副属性 `value`、`type`）で受け付け、要素のどれかが角括弧の中の条件を満たすかで判定する。 |
| RFC7644-VALUE-PATH-FILTER | partial | SHOULD | `filter` では ABNF のとおり `valuePath` の後に副属性を置かない。 |
| RFC7644-VALUE-PATH-PATCH-TARGETS | partial | SHOULD | PATCH の `path` では `valuePath` の後に副属性を一つ置け、User の `emails` への add、replace、remove と、Group の `members` への remove を受け付ける。 |
| RFC7644-VALUE-PATH-PATCH-APPLY | partial | SHOULD | `valuePath` の PATCH の replace は一致した要素を `value` のオブジェクトで置き換え、add は一致した要素へ `value` の副属性を足し、副属性付きの add と replace は一致した要素の副属性を `value` にし、remove は一致した要素を外し、副属性付きの remove はその副属性を消す。 |
| RFC7644-VALUE-PATH-EMPTY-ELEMENT | partial | SHOULD | `valuePath` の PATCH で `value` の副属性を消した `emails` の要素は外す。 |
| RFC7644-VALUE-PATH-PRIMARY | partial | SHOULD | `valuePath` の PATCH で `primary` を真にした操作は、ほかの要素の `primary` を偽にする。 |
| RFC7644-VALUE-PATH-REMOVE-NO-MATCH | partial | SHOULD | 一致する要素がない `valuePath` の remove は、リソースを変えずに成功する。 |
| RFC7644-VALUE-PATH-CREATE-ON-NO-MATCH | partial | SHOULD | 一致する要素がない `valuePath` の add と replace は、角括弧の中が `eq` を `and` でつないだ条件だけなら、その値を持つ要素を末尾に作ってから操作を適用し、そうでなければ `noTarget` で拒否する（RFC 7644 §3.5.2.3 は `noTarget` を求めるが、Microsoft Entra ID はメールアドレスのない User へ `emails[type eq "work"].value` の Replace を送り、要素の作成を期待する）。 |
| RFC7644-VALUE-PATH-INVALID-FILTER | partial | SHOULD | 角括弧の中の構文の誤りと、許可にない副属性または演算子は、`filter` でも PATCH の `path` でも `invalidFilter` にする。 |
| RFC7644-VALUE-PATH-INVALID-PATH | partial | SHOULD | 親の属性が `emails` と `members` でない `path`、閉じ括弧の後が副属性でない `path`、許可にない副属性を後に置いた `path`、Group の `members` への add と replace と副属性付きの操作は `invalidPath` にする。 |
| RFC7644-VALUE-PATH-LIMITS | partial | SHOULD | `valuePath` の入力の長さと入れ子の深さは、`filter` と同じ上限で拒否する。 |
| RFC7644-BEARER-AUTHORIZATION | required | MUST | SCIM プロトコルのエンドポイントは、ApiTokens Context が発行するテナント単位の API アクセストークンを Bearer トークンとして認証・認可し、SCIM 操作には `scim:users:read` / `scim:users:write` / `scim:groups:read` / `scim:groups:write` のうち該当するスコープを要求する。 |
| RFC7644-BEARER-DISCOVERY | required | MUST | SCIM の Discovery エンドポイントは、`scim:*` のいずれかのスコープで参照できる。 |
| RFC7644-ERROR-RESPONSE | required | MUST | プロトコル上の失敗は、HTTP ステータスと detail を持つ SCIM エラーレスポンスで返す。 |
| RFC7644-FILTERING | partial | SHOULD | コレクション一覧のエンドポイントは、`filter` クエリパラメーターによる絞り込みを提供する。 |
| RFC7644-FILTER-STRING | partial | SHOULD | `filter` の比較値の文字列は RFC 7159 の JSON の文字列として解釈し、制御文字をそのまま含む文字列と、`\u` の後が 16 進の 4 桁でない文字列は `invalidFilter` で拒否し、`\u` で書いたサロゲートペアは一つの文字として比べる。 |
| RFC7644-FILTER-CASE | partial | SHOULD | `filter` の `id` の比較は大文字と小文字を区別し (RFC 7643 §3.1 の caseExact)、ほかの文字列の属性は区別しない。 |
| RFC7644-FILTER-LENIENT | partial | SHOULD | `filter` は ABNF より寛容に、字句の間の空白の有無と量 (タブを含む) と、`true` と `false` の大文字と小文字を問わない（受理する入力を ABNF に絞ると、これまで受理していたクライアントの要求が 400 になる）。 |
