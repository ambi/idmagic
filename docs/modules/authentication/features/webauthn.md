# WebAuthn

## 概要

この文書は、WebAuthn の資格情報による第二要素とステップアップ認証のセレモニーの仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | WebAuthn の資格情報の登録、第二要素とステップアップ認証のアサーションの検証 |
| 行為者 | 本人 |
| 扱わないもの | パスワードレス認証と Discoverable Credential の流れは範囲の外である |

## モデル

WebAuthn は、パスワードと組み合わせるフィッシング耐性の高い第二要素として扱う。
一つのアカウントへ複数の認証器を登録できる。

| 項目 | 値 |
| --- | --- |
| RP ID と許可するオリジン | デプロイの設定（`WEBAUTHN_RP_ID`、`WEBAUTHN_RP_ORIGINS`）。起動時に検証し、セレモニーごとに確かめ直す |
| アテステーション | `none`（端末の機種の強制よりプライバシーを優先する） |
| ユーザーの検証 | `preferred` |
| 常駐の鍵 | `discouraged` |
| challenge | 32 バイト、120 秒 |

返された `sign_count` が保存値以下の場合（0 から 0 を除く）は、認証器が複製された証拠とみなし、アサーションをその場で拒否する。
真正な認証器のカウンターは増える一方だからである。
第二要素の検証に成功すると、`acr` は `urn:idmagic:acr:mfa` へ上がり、`amr` に `webauthn`（RFC 8176 の登録値）が加わる。

## 操作

### 利用者によるログインの第二要素

#### REQ-AUTHENTICATION-040 WebAuthn の資格情報を登録したユーザーはアサーションで認証を継続できる

- 第二要素の照合を待つログインセッションの間、WebAuthn の資格情報を登録した User がチャレンジを要求したとき、Authentication は、200 と、そのログインセッションに束縛した `PublicKeyCredentialRequestOptions` を返す。
- 第二要素の照合を待つログインセッションの間、そのチャレンジへのアサーションの検証に成功したとき、Authentication は、`amr` に `webauthn` を加えて認証を成立させ、`factorType=webauthn` の `MfaChallengeSucceeded` と `UserAuthenticated` を発行し、認可を続けさせる。
- WebAuthn の資格情報を登録していない User がチャレンジを要求した場合、Authentication は、404 と `webauthn_not_enrolled` で拒否する。
- アサーションを検証できない場合、Authentication は、401 と `invalid_webauthn` で拒否し、`factorType=webauthn` の `MfaChallengeFailed` を発行し、認証を成立させない。
- 照合を待つログインセッションがない場合、Authentication は、401 と `authentication_required` で拒否する。

### 本人によるステップアップ認証のチャレンジ

#### REQ-AUTHENTICATION-006 ユーザーは WebAuthn でステップアップ認証のチャレンジを開始できる

- 本人が WebAuthn の資格情報を登録した認証済みのセッションで、正しい CSRF トークンとともにステップアップ認証のチャレンジを要求したとき、Authentication は、200 と、現在のセッションに束縛した 120 秒の challenge の `PublicKeyCredentialRequestOptions` を返す。
- 本人がそのチャレンジへのアサーションの検証に成功したとき、Authentication は、`amr` に `webauthn` を加え、`acr` を `urn:idmagic:acr:mfa` にし、`step_up_at` を進める。
- 保存値以下の `sign_count`（0 から 0 を除く）のアサーションを受けた場合、Authentication は、認証器の複製の証拠としてアサーションを拒否する。
- WebAuthn を構成していない場合、Authentication は、503 と `webauthn_unavailable` で拒否し、チャレンジを発行しない。
- CSRF トークンが一致しない場合、Authentication は、403 と `csrf_failed` で拒否し、チャレンジを発行しない。
- セッションが未認証か認証の途中の場合、Authentication は、401 と `authentication_required` で拒否する。
- **例**：EX-AUTHENTICATION-006-01、EX-AUTHENTICATION-006-02

### 本人による WebAuthn の資格情報の登録と解除

#### REQ-AUTHENTICATION-038 本人は、ステップアップ認証のうえで WebAuthn の資格情報を登録し、解除できる

- **上位の要件**：[REQ-AUTHENTICATION-039](account-portal.md#本人によるステップアップ認証)
- 本人がステップアップ認証を経たセッションで登録を始めたとき、Authentication は、200 と、アテステーション `none`、ユーザーの検証 `preferred`、常駐の鍵 `discouraged` の `PublicKeyCredentialCreationOptions` を返す。
- 本人がステップアップ認証を経たセッションで登録の challenge へのアテステーションの検証に成功したとき、Authentication は、204 を返し、資格情報を保存し、`mfa_enrolled` を計算し直し、本人のすべての信頼済みデバイスを失効させ、`WebAuthnCredentialRegistered` を発行する。
- 本人がステップアップ認証を経たセッションで自分の資格情報の解除を要求したとき、Authentication は、204 を返し、資格情報を消し、`mfa_enrolled` を計算し直し、本人のすべての信頼済みデバイスを失効させ、`WebAuthnCredentialRemoved` を発行する。
- 登録の challenge がないか期限を過ぎた確定を受けた場合、Authentication は、400 と `webauthn_challenge_expired` で拒否する。
- アテステーションを検証できない場合、Authentication は、400 と `invalid_webauthn` で拒否し、資格情報を保存しない。
- 確定した資格情報の credential ID が、本人か他人かを問わず既に登録されている場合、Authentication は、400 と `invalid_webauthn` で拒否し、既存の資格情報を変えず、`WebAuthnCredentialRegistered` を発行しない。
- 本人のものでないか存在しない資格情報の解除を受けた場合、Authentication は、404 と `webauthn_not_found` で拒否する。
- ステップアップ認証を満たさない登録の開始か確定を受けた場合、Authentication は、REQ-AUTHENTICATION-039 の応答で拒否し、challenge を発行せず、資格情報を保存しない。
- ステップアップ認証を満たさない解除を受けた場合、Authentication は、REQ-AUTHENTICATION-039 の応答で拒否し、資格情報を残す。
- **判断**：登録にも解除と同じ再認証を求める。盗んだセッションで攻撃者が自分のパスキーを足せると、セッションが切れた後も第二要素を満たせるからである。
- WebAuthn を構成していない場合、Authentication は、503 と `webauthn_unavailable` で拒否する。

## 実現方式

### アーキテクチャ

CBOR と COSE の解析、署名の検証といったセレモニーの論理は自作せず、`go-webauthn/webauthn` に全面的に委ねる。
自作のアテステーションとアサーションの検証器では、わずかな誤りがそのままセキュリティの回避につながるからである。

ライブラリの型は WebAuthn のユースケースの内側に閉じ、ポート、永続化、HTTP 層、組み立て地点へ出さない。
ライブラリを更新したときに直す場所を一か所に限るためである。
セレモニーの開始から完了までの状態は、ライブラリが直列化した JSON のまま、ストアが中身を解釈せずに保存する。
開始と完了の間にデプロイをまたいでも、旧いバージョンが書いた状態を新しいバージョンが読めるようにするためである。

登録と認証のチャレンジは、WebAuthn 専用の短命なストアにテナントごとに置く。
登録では `sub`、認証では保留中のログインセッションの ID を鍵とし、期限は 120 秒である。
取り出しは取得と削除を一度に行い、同じチャレンジを二度使えないようにする。
チャレンジは一つのセレモニーの完了で役目を終える値で、ログインセッションと寿命が異なるからである。

### データ

WebAuthn の資格情報は `mfa_factors` へ押し込めず、`credential_id` を鍵とする専用のテーブル `webauthn_credentials` に置く。
`mfa_factors` の `(user_id, type)` という同一性では、ユーザーごと、種類ごとに一つの要素しか持てないが、WebAuthn の価値は一つのアカウントへ複数の認証器を登録できることにあるためである。
`public_key` は COSE の公開鍵（base64url）を持つ。

`webauthn_sessions` は WebAuthn のセレモニーの challenge のストアであり、一度きりの取り出しは `DELETE ... WHERE expires_at > now() RETURNING data` である。
