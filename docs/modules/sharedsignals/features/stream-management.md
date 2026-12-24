# 受信側によるストリームの管理

## 概要

この文書は、外部の受信側が SSF 1.0 の標準の手順で IdMagic に接続し、自身のストリームを管理する仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 送信側の設定メタデータの公開、受信側によるストリームの作成、参照、更新、置換、削除、状態の参照と変更、検証イベントの要求 |
| 行為者 | 受信側（`ssf.read` または `ssf.manage` を許可した登録済みのクライアント） |
| 扱わないもの | 管理者によるストリームの管理は[SSF ストリームの管理](stream.md)が、配送と SET の形は[SET の配送](transmitter.md)が扱う |

## モデル

受信側が作ったストリームは、作ったクライアントの `client_id` を持ち、SET の `aud` もその `client_id` である。
状態を最後に変えた者（管理者、受信側、System）を持ち、管理者が止めたストリームを受信側が動かせないようにする。
受信側のストリームも、管理者が登録するストリームと同じ `ssf_streams` の上限を使う。

イベントの種類は、標準の URI で受け渡す。
IdMagic が送るのは `session-revoked`、`account-disabled`、`account-enabled`、`account-purged` の 4 種類である。

ストリームの状態は [SsfStreamLifecycle](stream.md#ssfstreamlifecycle) に従う。

## 操作

### 受信側による接続先の発見

#### REQ-SHAREDSIGNALS-021 送信側の設定メタデータは、発行者に対応する二つの場所で同じ内容になる

- 受信側が `/.well-known/ssf-configuration` を発行者のホストとパスの間に挟んだ URL か、発行者の後に続けた URL を取得したとき、SharedSignals は、認証を求めず、同じ設定メタデータを 200 で返す。
- 設定メタデータを返すとき、SharedSignals は、テナントの発行者、テナントの JWKS の URL、設定、状態、検証のエンドポイント、`spec_version` の `1_0`、Push だけの `delivery_methods_supported`、OAuth 2.0 の `authorization_schemes`、`ALL` の `default_subjects` を含める。
- **判断**：主体の追加を求めない受信側がすべての失効を受け取れるよう、すべての主体を初めからストリームに含める。
- **例**：EX-SHAREDSIGNALS-021-01

### 受信側の認可

#### REQ-SHAREDSIGNALS-022 ストリームの管理は、許可した登録済みのクライアントが自身のストリームにだけ行える

- 受信側がストリームの設定か状態を参照するとき、SharedSignals は、`ssf.read` か `ssf.manage` のスコープを求める。
- 受信側がストリームを作成、更新、置換、削除するか、状態を変えるか、検証を要求するとき、SharedSignals は、`ssf.manage` のスコープを求める。
- アクセストークンがない要求を受けた場合、SharedSignals は、401 で拒否し、`Bearer` のチャレンジを返す。
- 無効か失効したトークン、`audience` にテナントの発行者を含まないトークン、クライアント自身を主体としないトークンを受けた場合、SharedSignals は、401 と `invalid_token` で拒否し、ストリームを変えない。
- 必要なスコープを持たないトークンか、その許可をすでに外したクライアントのトークンを受けた場合、SharedSignals は、403 と `insufficient_scope` で拒否し、ストリームを変えない。
- 存在しないストリームか、別のクライアントか別のテナントか管理者が登録したストリームを指定された場合、SharedSignals は、404 と `ssf_stream_not_found` で拒否し、ストリームを変えない。
- **判断**：ストリームはテナントのすべての利用者と Agent の失効を渡すので、利用者の同意ではなく、管理者がクライアントに与えた許可だけを根拠にする。
- **例**：EX-SHAREDSIGNALS-022-01、EX-SHAREDSIGNALS-022-02

### 受信側によるストリームの作成と変更

#### REQ-SHAREDSIGNALS-023 受信側は一つのクライアントに一つのストリームを作り、設定を変えられる

- 受信側が Push の配送先と送れる種類を含む `events_requested` でストリームを作成したとき、SharedSignals は、`enabled` のストリームを作り、テナントの `ssf_streams` の使用量を一つ増やし、201 とストリームの設定を返し、`SsfStreamRegistered` を発行する。
- ストリームの設定を返すとき、SharedSignals は、`events_requested` を受け取った値のまま、`events_delivered` を送る種類だけにし、`authorization_header` を含めない。
- クライアントがすでにストリームを持つ間、受信側が作成を要求したとき、SharedSignals は、409 と `ssf_stream_already_exists` で拒否する。
- 受信側が `stream_id` を付けずに設定を参照したとき、SharedSignals は、そのクライアントのストリームを配列で返し、ストリームを持たないクライアントには空の配列を返す。
- 受信側が PATCH で更新したとき、SharedSignals は、含まれる項目だけを変え、200 と変更後の設定を返し、`SsfStreamUpdated` を発行する。
- 受信側が PUT で置換したとき、SharedSignals は、省かれた `description` を消し、200 と変更後の設定を返し、`SsfStreamUpdated` を発行する。
- 受信側がストリームを削除したとき、SharedSignals は、ストリームと付随する設定を消し、使用量を一つ減らし、204 を返し、`SsfStreamDeleted` を発行する。
- 配送先を変えずに `authorization_header` を省いた更新か置換を受けたとき、SharedSignals は、保存した値を保つ。
- 配送先を変えて `authorization_header` を省いた更新か置換を受けたとき、SharedSignals は、保存した値を消し、新しい配送先へ送らない。
- 100 件を超える `events_requested` か、1024 文字を超える `description` を受けた場合、SharedSignals は、400 と `invalid_request` で拒否し、ストリームを変えない。
- `delivery` を省いた作成か置換、Poll を含む Push 以外の配送方法、[配送先の要件](transmitter.md#req-sharedsignals-017-配送先は公開の-https-に限り接続のたびに検査する)を満たさない配送先、送れる種類を一つも含まない `events_requested`、現在の値と異なる送信側の項目のどれかを受けた場合、SharedSignals は、400 と `invalid_request` で拒否し、ストリームを変えない。
- **判断**：標準は `delivery` の省略を Poll とみなす。Push と読み替えると、受信側が意図しない配送先のないストリームができるので拒否する。
- **例**：EX-SHAREDSIGNALS-023-01、EX-SHAREDSIGNALS-023-02

### 受信側による状態の変更

#### REQ-SHAREDSIGNALS-024 受信側は自身のストリームを止めて再開できるが、管理者が止めたストリームは動かせない

- 受信側が状態を `enabled`、`paused`、`disabled` のどれかへ変えたとき、SharedSignals は、ストリームをその状態にし、200 と `stream_id`、`status`、受け取った `reason` を返し、対応する `SsfStreamEnabled`、`SsfStreamPaused`、`SsfStreamDisabled` を発行する。
- 受信側が状態を参照したとき、SharedSignals は、200 と `stream_id`、`status`、最後の変更の `reason` を返す。
- 管理者が無効化したストリームの間、受信側が別の状態への変更か削除を要求したとき、SharedSignals は、403 と `ssf_stream_held_by_administrator` で拒否し、ストリームを変えない。
- 管理者が無効化したストリームの間、受信側が `disabled` への変更を要求したとき、SharedSignals は、ストリームを変えずに 200 を返す。
- 未知の状態か、1024 文字を超える `reason` を受けた場合、SharedSignals は、400 と `invalid_request` で拒否し、ストリームを変えない。
- **判断**：削除を許すと、受信側は削除と再作成で管理者の停止を外せる。
- **例**：EX-SHAREDSIGNALS-024-01

### 受信側による検証

#### REQ-SHAREDSIGNALS-025 検証の要求は、要求の state を持つ検証イベントを一つ届ける

- 受信側が検証を要求したとき、SharedSignals は、要求の `state` をそのまま持つ検証イベントの配送を一つ作り、204 を返す。
- 前の検証の要求から 60 秒が過ぎない間、受信側が検証を要求したとき、SharedSignals は、429 と `rate_limited` と `Retry-After` を返し、配送を作らない。
- ストリームが `paused` の間、受信側が検証を要求したとき、SharedSignals は、検証イベントの配送を作って再有効化まで保持する。
- `disabled` のストリームへの検証の要求か、1024 文字を超える `state` を受けた場合、SharedSignals は、400 と `invalid_request` で拒否し、配送を作らない。
- **例**：EX-SHAREDSIGNALS-025-01

## セキュリティ上の考慮

`ssf.manage` を許可したクライアントは、テナントのすべての利用者と Agent の失効を任意の公開 HTTPS の宛先で受け取れる。
許可できるのは管理者だけであり、[動的クライアント登録](../../oauth2/features/client.md#req-oauth2-141-動的クライアント登録は-ssf-のスコープを拒否する)は `ssf.` で始まるスコープを拒否する。
許可を外すと、管理は次の要求から、配送は[次の試行から](transmitter.md#req-sharedsignals-026-許可を失ったクライアントのストリームへは配送しない)止まる。
