# ログイン

## 概要

この文書は、ブラウザーでのパスワードによるログイン、ログインの流量の制限、無効なユーザーの拒否、ブラウザーの初期化の情報の仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | パスワードによる認証と認可の継続、アカウント単位と IP 単位の流量の制限、無効な主体の拒否、認証の状態と CSRF の境界を保つ初期化の情報 |
| 行為者 | ResourceOwner、EndUser、本人（認証済みのセッション） |
| 扱わないもの | 第二要素は[多要素認証](mfa.md)が、セッションの一覧と失効は[ログインセッション](session.md)が、外部 IdP によるログインは[外部 IdP との連携](federation.md)が扱う |

## モデル

ログインの試行は、アカウント単位と IP 単位で独立に抑制する。

| 単位 | 閾値 | 抑止するもの |
| --- | --- | --- |
| アカウント | 900 秒間に 10 回の失敗で 900 秒間拒否する | 特定のアカウントへの辞書攻撃 |
| IP | 900 秒間に 30 回の失敗で 900 秒間拒否する | 一つの発信元から多数のアカウントを狙う credential stuffing |

どちらかの閾値を超えれば 429 を返す。

- **判断**：二つの単位を独立に数え、恒久的な締め出しを使わない理由は、[ログインの流量の制限をアカウントと IP で独立に数え恒久的な締め出しを使わない](../decisions.md#ログインの流量の制限をアカウントと-ip-で独立に数え恒久的な締め出しを使わない)。

## 操作

### リソースオーナーによるパスワードのログイン

#### REQ-AUTHENTICATION-007 ResourceOwner はブラウザーでパスワード認証し、認可を継続する

- `Active` の User が認可のトランザクションの中で正しいユーザー名とパスワードをログインの API に送ったとき、Authentication は、`pwd` の認証方式のログインセッションを作ってセッションの Cookie を発行し、`UserAuthenticated` を発行し、認可を続けて `redirect_uri` へ認可コードを返させる。
- 正しいパスワードでログインしたとき、Authentication は、アカウントのログインの失敗の回数を消し、IP のログインの失敗の回数を残す。
- 取り込み元が委譲認証を有効にしている場合、Authentication は、REQ-AUTHENTICATION-044 の照合を使う。
- ログインに成功した User が必須操作 `update_password` を持つとき、Authentication は、認可を続けずにパスワードの変更の画面へ進ませる。
- ユーザー名かパスワードを送らないか、JSON として読めない本文を受けた場合、Authentication は、400 と `invalid_request` で拒否する。
- 認可のトランザクションが存在しないか、別テナントに属するか、期限切れか処理済みで、`return_to` が指定されていない場合、Authentication は、401 と `transaction_unavailable` で拒否する。
- 認可のトランザクションが存在しないか利用できず、同じテナントの許可した画面を指す `return_to` がある場合、Authentication は、その画面への直接ログインとして認証を続ける。
- 認可のトランザクションが存在しないか利用できず、許可した画面以外の `return_to` が指定された場合、Authentication は、400 と `invalid_request` で拒否する。
- 認可のトランザクションの読み取りで内部障害が起きた場合、Authentication は、`return_to` の有無によらず REQ-SYSTEM-023 に従って拒否し、セッションの発行と認証の完了、認証器と復旧コードの変更、認可要求の更新、認可コードとイベントの発行を行わない。
- SameSite の Cookie と要求の CSRF トークンが一致しない場合、Authentication は、403 と `csrf_failed` で拒否し、セッションを作らない。
- 存在しないユーザー名か誤ったパスワードを受けた場合、Authentication は、401 と `invalid_credentials` で拒否し、ログインの失敗を数え、`AuthenticationFailed` を発行する。
- 正しいパスワードが現在のパスワードのポリシーを満たさない場合、Authentication は、401 と `password_policy` で拒否し、セッションを作らない。
- 900 秒の間にアカウントのログインの失敗が 10 回に達した間、そのアカウントのログインを受けたとき、Authentication は、パスワードを検証せずに 429 と `rate_limited` を `Retry-After` とともに返し、`LoginThrottled` を発行する。
- 900 秒の間に同じ IP からのログインの失敗が 30 回に達した間、その IP からのログインを受けたとき、Authentication は、429 と `rate_limited` を `Retry-After` とともに返し、`LoginThrottled` を発行する。
- 抑制の閾値を超えた後のログインの失敗を記録するとき、Authentication は、失敗を 5 分の窓ごとに集約し、各窓の最初の失敗で件数を載せた `AuthenticationEventAggregated` を発行する。
- 失敗の回数の共有のストアへ到達できない場合、Authentication は、ログインを抑制なしに通さずに失敗させる。
- **例**：EX-AUTHENTICATION-007-01、EX-AUTHENTICATION-007-02、EX-AUTHENTICATION-007-03、EX-AUTHENTICATION-007-04

#### REQ-AUTHENTICATION-044 委譲対象のパスワード認証は取り込み元の照合結果だけを使う

- 委譲を有効にした Directory Connector の User がパスワードを提示したとき、Authentication は、アカウントと IP の試行の制限を先に適用し、Sourcing の対応が指す外部の不変 ID について Connector に照合を求める。
- WS-Trust で属性の照合が設定されている場合、Authentication は、指定された Connector の対応と LDAP の識別子が一致することも委譲認証で確認し、解決した User の通常のユーザー名の試行制限を使う。
- Connector が受理し、認証の完了時にも User と Connector と設定の世代が有効な場合、Authentication は、ローカルのパスワードポリシーを重ねずにパスワード認証を成立させ、既存の MFA、必須操作とアプリケーションの関門へ進ませる。
- パスワードが空か、AD が照合を拒否するか、AD のアカウントがロック、無効または期限切れか、AD がパスワードの変更を求めるか、Connector または AD と通信できない場合、Authentication は、ブラウザーでは 401 と `invalid_credentials` で拒否し、セッションを発行しない。
- 委譲を有効にした User の照合を行うとき、Authentication は、残っているローカルハッシュへ退避せず、提示されたパスワードのハッシュと履歴を保存しない。
- 委譲を有効にした User のパスワードの設定、変更または再設定を要求された場合、Authentication は、ローカルの資格情報を変更せずに拒否する。
- 委譲の有効化とパスワードの保存が競合する場合、Authentication は、Sourcing と共通の排他を通して検査から保存までを実行し、ローカルの資格情報を持つ User に委譲を有効にしない。
- AD が資格情報を拒否したとき、Authentication は、既存の失敗回数と認証失敗のイベントを記録する。
- 通信または配送の障害で照合できない場合、Authentication は、AD の資格情報の誤りとして失敗回数を増やさず、利用者への応答で障害の詳細を区別しない。

#### REQ-AUTHENTICATION-009 無効なユーザーは新規ログインも既存セッションも拒否される

無効化そのものは IdManagement の操作であり、無効化から到達経路が閉じるまでの連鎖は REQ-PLATFORM-001 で定める。ここは、無効な主体を Authentication が単独で拒否することだけを述べる。

- `Active` でない User が正しいパスワードでログインしようとした場合、Authentication は、401 と `invalid_credentials` で拒否し、理由 `account_disabled` の `AuthenticationFailed` を発行し、セッションを作らない。
- User が `Active` でない間、その User の既存のセッションで認証を要する API を呼び出されたとき、Authentication は、セッションを失効させ、未認証として 401 と `authentication_required` で拒否する。
- **例**：EX-AUTHENTICATION-009-01

### 本人によるブラウザーの初期化

#### REQ-AUTHENTICATION-005 ブラウザーの初期化情報は認証状態と CSRF 境界を保持する

- 認証済みのセッション、`idmagic.admin` か `idmagic.account` のトークン、`account:read` の API アクセストークンでアカウントの文脈を要求されたとき、Authentication は、subject、realm、実効ロール、CSRF トークンを返す。
- 未認証の利用者がパスワードのリセットの文脈を要求したとき、Authentication は、CSRF トークンを含む文脈を返す。
- セッションが未認証か認証の途中の場合、Authentication は、アカウントの文脈の要求を 401 と `authentication_required` で拒否する。
- 許可したポータルのスコープも `account:read` も持たないトークンでアカウントの文脈を要求された場合、Authentication は、403 と `insufficient_scope` で拒否する。
- **例**：EX-AUTHENTICATION-005-01、EX-AUTHENTICATION-005-02、EX-AUTHENTICATION-005-03

## セキュリティ上の考慮

アカウント単位のカウンターは、アカウントが存在するかを確かめる前に加算する。
存在しない場合は、パスワードの検証の段で固定の番人のハッシュを使う。
そうしないと、処理の時間（Argon2 の検証が起きるかどうか）や 429 のレスポンスの形から、どの利用者名が存在するかが漏れるからである。

ログインの成功はアカウントのカウンターを消すが、IP 単位のカウンターは意図的に残す。
共有のオフィスや NAT の IP から一回ログインが成功しても、その IP の残りの通信が信頼できることにはならないからである。

共有のスロットルのストアへ到達できない場合、ログインは抑制なしに通すのではなく、失敗させる。
IP 単位の軸に使うクライアント IP は、[REQ-SYSTEM-032](../../system/features/http-api.md) の規則で解決する。
デフォルトでは直接の接続の相手から読み、`X-Forwarded-For` は信頼する代理の範囲（`TRUSTED_PROXY_CIDRS`）を設定した場合だけ読む。
無条件に信頼すると、攻撃者が IP 単位の軸を偽装で回避できるからである。

## 実現方式

### パスワード認証の共有

パスワードの照合、アカウント単位と IP 単位の試行の制限、失敗の記録と集約、`AuthenticationFailed` の発行は、セッションを作らない一つの操作にまとめる。
ログインの API と WsFederation の能動的な STS がこの操作を呼び、応答の形は拒否の理由から各経路が決める。
経路ごとに照合を書き写すと、片方の防御を強めたときにもう片方が追従しないためである。

### データ

カウンターは PostgreSQL の共有のテーブル `login_throttle_counters` に保存し、すべてのレプリカで共有する。
カウンターは平文ではなく、識別子の SHA-256 のハッシュを鍵とするので、平文の利用者名や IP は保持しない。
テーブルは `LOGGED` である。切り替えのときに失うことが、多層防御の後退にあたるからである。
カウンターが頻繁に受ける同じ行への `UPDATE`（HOT の更新）のために、`fillfactor = 80` で余地を残す。

### オブザーバビリティ

締め出しのたびに `LoginThrottled` を発行し、そこには平文ではなく、認証のイベントの集計と同じ、テナントのソルトを効かせた `keyHash` を載せる。
アカウントまたは IP が制限値に達した後は、失敗ごとの `AuthenticationFailed` を発行せず、集計の側へ回す（[認証のイベントの記録](../observability.md#認証のイベントの記録)）。
