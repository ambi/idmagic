# Provisioning の標準仕様

## System for Cross-domain Identity Management Core Schema

RFC 7643 — https://www.rfc-editor.org/rfc/rfc7643.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7643-OUT-CORE-RESOURCES | partial | MUST | 下流へ送る User リソースの作成 (POST) と置換 (PUT) の本文は、`urn:ietf:params:scim:schemas:core:2.0:User` の 1 要素の `schemas` を対応付けの外側で載せ、残りを接続の属性対応付けが解決した属性で組み立てる（`schemas` はリソース表現の必須属性であり、管理者が編集できる表に置いて消せてよいものではない）。 |
| RFC7643-OUT-PATCH-SCHEMAS | required | MUST | 下流へ送る PATCH の本文は `PatchOp` のメッセージ URN を `schemas` に持ち、部分断片である `Operations[].value` には `schemas` を持たせない。 |
| RFC7643-OUT-DEFAULT-MAPPING | required | MUST | 属性対応付けのデフォルトは、`externalId`、`userName`、`active`、`name.givenName`、`name.familyName`、`displayName`、`emails[type eq "work"].value` の 7 つである。 |
| RFC7643-OUT-REQUIRED-MAPPING | required | MUST | `required` の対応付けが値を解決できないプロビジョニングタスクは、部分的な本文を送らずに失敗させる。 |
| RFC7643-OUT-EXTERNAL-ID | required | MUST | User の作成要求にだけ IdMagic 側の識別子を `externalId` として送り、更新要求では送り直さない（以後の相関は保存した対応関係が担う）。 |
| RFC7643-OUT-GROUP-RESOURCES | partial | MUST | 接続の `push_groups` が有効なとき、Group を、必須属性 `schemas` (`urn:ietf:params:scim:schemas:core:2.0:Group` の 1 要素) と接続の属性対応付けが解決した属性で組み立てた SCIM の Group リソースとして送る。 |
| RFC7643-OUT-GROUP-DISPLAY-NAME | required | MUST | Group の `displayName` の取得元は、`GroupPushConfig.display_name_source` が Group の名前、説明、メールアドレスの 3 つから選び、デフォルトは名前である。 |
| RFC7643-OUT-GROUP-DISPLAY-NAME-FALLBACK | required | MUST | 選んだ取得元の属性を Group が持たないときは `displayName` を名前へ落とし、プロビジョニングタスクを失敗させない（表示名は fail-closed の判断ではない）。 |
| RFC7643-OUT-GROUP-MEMBERS-ADD | required | MUST | Group のメンバーシップはリソース本文には載せず、`members` に対する増分 `add` の PATCH として別に送る。 |
| RFC7643-OUT-GROUP-MEMBERS-PROVISIONED | required | MUST | `members` に送るのは既に下流へ provision 済みのメンバーだけで、対応関係を持たないメンバーの識別子をこちら側で作らない。 |
| RFC7643-OUT-GROUP-NO-MEMBER-REMOVAL | partial | MUST | Group のメンバーの除去は送らない（下流の現在のメンバー集合を読み戻していないので除くべき相手を知る手段が無く、全置換はこの接続が追加していないメンバーを消す）。 |
| RFC7643-OUT-SCHEMA-EXTENSIONS | excluded | MUST NOT | 拡張スキーマ（Enterprise 拡張 `urn:ietf:params:scim:schemas:extension:enterprise:2.0:User` を含む）の属性を送らない（属性対応付けの対象パスとして書けるのは `.` で区切った単純パスと 1 段の多値フィルターパスだけであり、拡張スキーマの URN で修飾したパスは表現できない）。 |

## System for Cross-domain Identity Management Protocol

RFC 7644 — https://www.rfc-editor.org/rfc/rfc7644.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7644-OUT-RESOURCE-OPERATIONS | partial | MUST | User リソースに対して、作成 (`POST /Users`)、更新 (`PATCH` または `PUT /Users/{id}`)、削除 (`DELETE /Users/{id}`)、および衝突解決のための照会 (`GET /Users`) を送る。 |
| RFC7644-OUT-MEDIA-TYPE | required | MUST | 下流への要求は `Accept: application/scim+json` を持ち、本文を伴う要求は `Content-Type: application/scim+json` を持つ。 |
| RFC7644-OUT-DELETE-NOT-FOUND | required | MUST | 削除に対する 404 は、目的の状態に既に到達しているものとして成功に数える。 |
| RFC7644-OUT-PATCH | optional | MUST | 更新を PATCH で送るのは、接続テストが取得した下流の `patch.supported` が真のときだけで、偽のときと対応可否を取得していないときは PUT でリソース全体を置換する。 |
| RFC7644-OUT-PATCH-SHAPE | optional | MUST | 送る PATCH は、対象パスを持たない `replace` 操作 1 件だけで構成する。 |
| RFC7644-OUT-PATCH-NO-CONTENT | optional | MUST | 下流が PATCH (属性の更新と Group のメンバーの追加) に返す 200 と 204 No Content は、どちらも成功として扱う（RFC 7644 §3.5.2 は本文を返さない 204 を許す）。 |
| RFC7644-OUT-DISCOVERY | partial | MUST | 接続テストで取得するのは `/ServiceProviderConfig` だけであり、`patch`、`bulk`、`filter`、`etag`、`sort` の対応可否を接続に保存する（`/ResourceTypes` と `/Schemas` は取得せず、下流が広告するスキーマに送出内容を合わせることはしない）。 |
| RFC7644-OUT-FILTERING | partial | MUST | 組み立てるフィルターは `<属性> eq "<値>"` という比較 1 つだけであり、論理演算子、グループ化、複合値のブラケット構文は組み立てない。 |
| RFC7644-OUT-FILTER-ENCODING | partial | MUST | 組み立てるフィルターの値は、JSON の文字列として符号化する (RFC 7644 §3.4.2.2 の `compValue`)。 |
| RFC7644-OUT-FILTER-USE | partial | MUST | フィルターを使うのは、作成が 409 で衝突したときに一致判定の属性で既存リソースを探す場面に限る。 |
| RFC7644-OUT-ERROR-RESPONSE | partial | MUST | 下流の応答のうち、409 は既存リソースへの関連付けとして、404 は再作成として、429 と 5xx は `Retry-After` に従う再試行として扱い、それ以外の 2xx 以外の応答は再試行しない失敗として扱う。 |
| RFC7644-OUT-ERROR-DETAIL | partial | MUST | 下流の SCIM のエラー本文からは `detail` だけを読み、`scimType` は解釈しない。 |
| RFC7644-OUT-AUTHENTICATION | required | MUST | 下流への要求は、接続の認証方式が決める値を `Authorization: Bearer` ヘッダーに載せて認証する。 |
| RFC7644-OUT-BEARER-TOKEN | required | MUST | `bearer_token` の接続は保存した資格情報をそのまま載せ、資格情報を得るための別の要求は送らない。 |
| RFC7644-OUT-CLIENT-CREDENTIALS | required | MUST | `oauth2_client_credentials` の接続は、クライアント資格情報フロー (RFC 6749 §4.4) で取得したアクセストークンを載せ、保存した `client_secret` をそのまま提示しない。 |
| RFC7644-OUT-TOKEN-TYPE | required | MUST | トークン応答の `token_type` が大文字小文字を区別せずに `Bearer` と一致しない応答と、`token_type` を持たない応答は、取得の失敗として扱い、得た値を下流へ載せない (RFC 6749 §5.1、§7.1)。 |
| RFC7644-OUT-TOKEN-REUSE | required | MUST | 取得したトークンは失効の 60 秒手前まで再利用し、それを過ぎるか下流が 401 を返したら取り直す。 |
| RFC7644-OUT-TOKEN-RETRY-ONCE | required | MUST | 下流の 401 によるトークンの取り直しは 1 度だけで、2 度目も 401 なら失敗として扱う。 |
| RFC7644-OUT-BULK | excluded | MUST NOT | `/Bulk` を使わず、下流が `bulk.supported` を広告していても、プロビジョニングタスク 1 件につき 1 リソースの要求を送る。 |
| RFC7644-OUT-SORT | excluded | MUST NOT | 照会に `sortBy` と `sortOrder` を送らない。 |
| RFC7644-OUT-ETAG | excluded | MUST NOT | 条件付き要求を送らず、更新にも削除にも `If-Match` と `If-None-Match` を付けずに、応答の `ETag` を後続の要求の前提条件に使わない。 |
