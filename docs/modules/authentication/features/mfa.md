# 多要素認証

## 概要

この文書は、第二要素を求める条件、MFA の強制と登録の専用の流れ、管理者による認証器のリセットの仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 第二要素を求めるかの判定、MFA の強制の前後の未登録のユーザーの扱い、登録の専用の流れ、管理者による認証器の全リセットと一部リセット |
| 行為者 | EndUser、テナント管理者 |
| 扱わないもの | 個々の認証の要素の登録と照合は、[TOTP](totp.md)、[WebAuthn](webauthn.md)、[復旧コード](recovery.md)が扱う |

## モデル

`User.mfa_enrolled` は、TOTP の要素または WebAuthn の資格情報が一つ以上あることから導く。要素を登録、解除、リセットするたびに、その変更と同じトランザクションで、残った要素から決める。
復旧コードは数えない。

| 時期 | 未登録のユーザー |
| --- | --- |
| MFA の強制の開始の前 | 通常のパスワードのセッションを得て、ステップアップ認証で保護されたアカウントのセキュリティ設定の画面から、認証の要素を先に登録するよう促される |
| MFA の強制の開始の後 | 管理者が発行した、未消費、未失効、期限内の `MfaEnrollmentBypass` がある場合に限り、登録の専用の流れに到達できる |

強制の開始日と猶予期間は運用の上の時刻にすぎず、誰が登録しているかを信頼する根拠にはならない。

- **判断**：登録の専用の流れを管理者の許可に限る理由は、[MFA の強制の後の登録を管理者が発行した単回限りの許可に限る](../decisions.md#mfa-の強制の後の登録を管理者が発行した単回限りの許可に限る)。

## 操作

### 利用者による MFA の登録

#### REQ-AUTHENTICATION-018 MFA 未登録のユーザーは管理者が承認した登録を終えて同じ認可処理を継続できる

- MFA の強制の開始の後、未消費、未失効、期限内の登録の許可（`MfaEnrollmentBypass`）を持つ未登録の User が正しいパスワードを送ったとき、Authentication は、許可を消費し、同じログインセッションを `pending_purpose=Enrollment` の未完了の状態にし、`MfaEnrollmentRequired` と `MfaEnrollmentBypassConsumed` を発行し、登録の専用の画面へ進ませる。
- 登録の途中の User が TOTP のシークレットに対する正しいコードで登録を確定したとき、Authentication は、認証の要素を保存し、同じログインセッションの `amr` に `otp` を加えて保留を解き、`MfaEnrollmentCompleted` と `UserAuthenticated` を発行し、元の認可のトランザクションを続けさせる。
- 管理者が未登録の User に登録の許可を発行したとき、Authentication は、201 と許可を返し、`MfaEnrollmentBypassIssued` を発行する。
- 有効な登録の許可を持つ User に管理者が許可を発行し直したとき、Authentication は、以前の許可の取り消しと新しい許可の保存を一緒に確定し、途中で失敗すると以前の許可を有効なまま残す。
- 管理者が登録の許可を取り消したとき、Authentication は、204 を返し、`MfaEnrollmentBypassRevoked` を発行する。
- 登録の許可が期限を過ぎたとき、Authentication は、`MfaEnrollmentBypassExpired` を発行し、その許可を使わせない。
- MFA の強制の開始の後、登録の許可がないか、取り消されたか、消費されたか、期限を過ぎた未登録の User が正しいパスワードを送った場合、Authentication は、ログインを完了させずにアクセスを拒否する。
- 登録の期限を過ぎた開始か確定を受けた場合、Authentication は、403 と `mfa_enrollment_expired` で拒否し、認証の要素を保存せず、セッションを昇格させない。
- 誤った TOTP のコードで登録の確定を受けた場合、Authentication は、400 と `invalid_totp` で拒否し、認証の要素を保存しない。
- すでに TOTP を登録した User の登録を受けた場合、Authentication は、409 と `mfa_already_enrolled` で拒否する。
- 登録を始められない User の登録か許可の発行を要求された場合、Authentication は、`mfa_enrollment_not_allowed`（ブラウザーの経路では 403、管理 API では 422）で拒否する。
- すでに MFA を登録した User への許可の発行を要求された場合、Authentication は、409 と `mfa_already_enrolled` で拒否する。
- **例**：EX-AUTHENTICATION-018-01、EX-AUTHENTICATION-018-02、EX-AUTHENTICATION-018-03、EX-AUTHENTICATION-018-04

#### REQ-AUTHENTICATION-019 MFA の強制開始前は、未登録のユーザーもログインできるが登録を促される

- MFA の強制の開始の前に、未登録の User が正しいパスワードでログインしたとき、Authentication は、パスワードだけのセッションを成立させ、強制の開始の日時と事前の登録を促す警告を表示させる。
- MFA の強制の開始の前に、未登録の User がステップアップ認証を経てアカウントのセキュリティの設定を開いたとき、Authentication は、認証の要素の事前の登録を受け付ける。
- **例**：EX-AUTHENTICATION-019-01

#### REQ-AUTHENTICATION-020 登録待ちのセッションは通常のリソースへアクセスできない

- ログインセッションが登録待ちの間、アカウント、管理、Application のリソースを要求されたとき、Authentication は、未認証として拒否する。
- ログインセッションが登録待ちの間、Authentication は、登録の開始と確定の API と、元の認可のトランザクションだけを許可する。
- **例**：EX-AUTHENTICATION-020-01

### 利用者によるログインでの第二要素の判定

#### REQ-AUTHENTICATION-015 MFA 登録済みでも、ポリシーが要求しない限り第二要素は求めない

- 実効のサインインポリシーが MFA を求めない間、MFA を登録した User がユーザー名とパスワードを送ったとき、Authentication は、`authentication_pending=false` のログインセッションを作り、第二要素の画面へ進めずに同意か認可コードの発行へ進ませる。
- 対象の Application の実効のサインインポリシーが `Mfa` の場合、Authentication は、ログインセッションを `authentication_pending=true` にし、第二要素の画面へ進ませる。
- ログインセッションを第二要素の照合の待ちにしたとき、Authentication は、User が使える第二要素の種類を `factorTypes` に載せた `MfaChallengeIssued` を発行する。
- **例**：EX-AUTHENTICATION-015-01、EX-AUTHENTICATION-015-02

### 利用者による第二要素と再認証の試行

#### REQ-AUTHENTICATION-060 第二要素のコードと再認証のパスワードは、利用者ごとに試行の回数を制限する

- Authentication は、TOTP のコード（ログイン、ステップアップ認証、TOTP の解除）と復旧コード（ログイン、ステップアップ認証）の試行を、利用者ごとに一つにまとめて数える。
- Authentication は、ステップアップ認証とパスワードの変更で受けた現在のパスワードの試行を、第二要素とは別に、利用者ごとに数える。
- 900 秒の間に同じ種類の試行が続けて 10 回失敗したとき、Authentication は、`kind` を `second_factor` か `reauthentication` とした `LoginThrottled` を発行し、その利用者のその種類の試行を 900 秒にわたって止める。
- 試行を止めている間に同じ種類の試行を受けた場合、Authentication は、値を照合せずに 429 と `rate_limited` を `Retry-After` とともに返し、認証の状態、要素、パスワードを変えない。
- 試行に成功したとき、Authentication は、同じ種類の失敗の回数を消し、もう一方の種類の失敗の回数を残す。
- 同じ利用者の試行を並行に受けたとき、Authentication は、制限の回数を超えて値を照合しない。
- 試行の回数を記録できない場合、Authentication は、値を照合せずに失敗させる。
- **判断**：パスワードのログインの失敗とは分けて数える。分けないと、パスワードを知る攻撃者が、ログインの成功で第二要素の失敗の回数を消し、コードを試し続けられる。パスワードを知らない第三者が、ログインの失敗だけで利用者の再認証を止めることもできてしまう。
- **判断**：照合の前に回数を数える。照合の後に数えると、並行に送られた要求が、どれも制限の前の状態を見て照合へ進む。
- **判断**：WebAuthn は推測で突破できないので数えない。コードを制限された利用者も、パスキーがあればサインインできる。

### 管理者による認証器のリセット

#### REQ-AUTHENTICATION-022 管理者は認証器を全リセットしたユーザーに次回ログインで再登録を強制できる

- 管理者が User の認証器のリセットを要求したとき、Authentication は、`AuthenticatorResetRequested` を発行し、指定した種類（`Totp`、`Webauthn`、`RecoveryCode`）の要素を消し、`mfa_enrolled` を計算し直し、`AuthenticatorResetCompleted` を発行する。
- リセットの結果、TOTP の要素も WebAuthn の資格情報も残らないとき、Authentication は、`reenrollment_required=true` と、自動で発行した一度だけ使える登録の許可を 200 で返し、`MfaEnrollmentBypassIssued` を発行する。
- 実効のサインインポリシーが MFA を求める間、再登録が必要な User が次に正しいパスワードでログインしたとき、Authentication は、REQ-AUTHENTICATION-018 の登録の条件に従い、同じログインセッションを `pending_purpose=Enrollment` にする。
- 実効のサインインポリシーが MFA を求めない間、認証器を全リセットされた User が正しいパスワードでログインしたとき、Authentication は、登録の許可を消費せず、パスワードだけのログインセッションを成立させる。
- リセットできない要求を受けた場合、Authentication は、422 と `authenticator_reset_not_allowed` で拒否する。
- 別のテナントの管理者か `admin` のロールを持たない操作者が要求した場合、Authentication は、403 と `access_denied` で拒否し、要素を消さない。
- **判断**：認証器のリセットは MFA の要否を変えない。`reenrollment_required=true` は認証器がなくなり登録の許可を発行した状態を表し、ログインで再登録を求める条件は実効のサインインポリシーが決める。
- **例**：EX-AUTHENTICATION-022-01、EX-AUTHENTICATION-022-02、EX-AUTHENTICATION-022-03

#### REQ-AUTHENTICATION-023 管理者が一部の認証器のみリセットした場合は残存要素でログインを継続できる

- リセットの後に TOTP の要素か WebAuthn の資格情報が残るとき、Authentication は、`mfa_enrolled` を `true` のまま残し、`reenrollment_required=false` を返し、登録の許可を発行しない。
- 残った要素で第二要素の照合を終えたとき、Authentication は、ログインを完了させる。
- **例**：EX-AUTHENTICATION-023-01

## セキュリティ上の考慮

`pending_purpose=Enrollment` の保留中のセッションは、登録の専用の API と元の認可トランザクション以外のすべての場所で、未認証として扱う。
アカウント、管理、アプリケーションのいずれのリソースにも到達できない。
MFA を求めるポリシーでは、期限切れ、発行不可、失効済み、消費済みの許可は、より弱い経路へ退避せず失敗する。

## 実現方式

### アーキテクチャ

`MfaEnrollmentBypass` は、短命で単回限りのサーバーの側の許可であり、配布されるシークレットではない。
登録の専用の流れへ進むときは、パスワードによるログインの成功に伴い、その許可を不可分に消費し、同じ `LoginSession` を `pending_purpose=Enrollment` へ移す。
ユーザーが新しい認証の要素の所持を証明して初めて、セッションは第二要素の AMR を得て、MFA 済みとして再開する。

最初に登録できる認証の要素は TOTP である。
WebAuthn は同じ保留と許可の契約を使うアダプターとして追加でき、別のポリシーやセッションの状態を必要としない。
