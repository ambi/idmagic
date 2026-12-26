# Authentication のデータ

この文書は、Authentication の Aggregate を扱う。

## 集約

| Aggregate | 境界の内側にあるもの | 他の Aggregate との関係 |
| --- | --- | --- |
| `LoginSession` | 認証時刻、`amr` と `acr`、ステップアップの時刻、保留の目的、有効期限、失効 | `User` を参照する |
| `MfaFactor` | TOTP の要素と、暗号化した seed | `User` を参照する |
| `WebAuthnCredential` | `credential_id`、COSE の公開鍵、`sign_count` | `User` を参照する |
| `RecoveryCode` | コードのハッシュと使用の時刻 | `User` を参照する |
| `TrustedDevice` | selector、verifier のハッシュ、ブラウザーと OS の系統のラベル、時刻、失効 | `User` を参照する |
| `MfaEnrollmentBypass` | 管理者が発行する、単回限りの登録の許可 | `User` を参照する |
| `RiskySignIn` | リスクの水準と信号、日時、IP、国コード、User-Agent、見慣れた性質のハッシュ、確認の状態、確認した管理者と時刻 | `User` と `LoginSession` を参照する |
| `UserRisk` | 利用者のリスクの水準、理由、最後に変わった時刻 | `User` を参照する |
| `PasswordHistory` | 直近のパスワードのハッシュ | `User` を参照する |
| `IdentityProviderConnection` | テナント単位の上流の OIDC と SAML の接続 | `Tenant` を `tenant_id` で参照する |
| `FederatedIdentity` | テナント、プロバイダー、外部の不変な subject の組 | `IdentityProviderConnection` と `User` を参照する |

いずれの Aggregate も `User` の識別子を参照するが、`User` の Aggregate には含まれない。
User の削除がこれらへどう連鎖するかは、[ユーザーの設計](../identity-management/features/user.md#実現方式)で定める。

User の CSV がパスワードを設定する場合は、`PasswordHistoryWriterInTx` が行と同じ Tx へ履歴を追加する。
通常の履歴の Add と同じ処理を使い、IdManagement は履歴の保存表現と SQL を持たない。

Kerberos の principal の対応付けは運用管理者がデプロイする設定に置き、User のプロフィール属性としては保存しない。
認証応答の共有ストアは、SAML の応答に加えて `krb5:` の名前空間で Kerberos の再送を拒否する。
詳細は [Kerberos の実現方式](features/negotiate.md#実現方式)を参照する。

- **判断**：`users.id` を正式で全体で一意なユーザーの識別子とし、プロトコルの `sub` のクレームはここから導く。その逆ではない。
- **判断**：このモジュールの大半は認証の完了の前の要求を扱うので、ロールではなく、そのセッションで確かめた認証の要素と認証の時刻が境界になる。

## テーブルの説明

### `password_reset_tokens`

パスワード再設定のアクショントークン。

- `token_hash`：生のトークンではなく、その SHA-256 を 16 進で表したダイジェストだけを保存する。
- `purpose`：用途の束縛を、どの表を引いたかではなく保存した値で決めるために行に持たせる。
- `used_at`：消費は行の削除ではなくこの時刻の設定なので、作用が失敗して巻き戻したとき、トークンは未使用のまま残る。

### `webauthn_credentials`

- `credential_id`：authenticator が決める。WebAuthn は credential ID を 1,023 バイト以下と定めるので、base64url では 1,364 文字以下になる。長さの制約の上限 2,048 は、これに余裕を持たせた値である。

### `notification_preferences`

セキュリティ通知の設定。
利用者が無効にした種別だけを保存するので、後で追加した種別は既存の行でも有効になる。
行がなければすべての種別が有効で、最初の変更で行を作る。
`users.id` が全体で一意なので `tenant_id` を持たない。

### `known_sign_in_devices`

User がサインインに使ったことのあるブラウザー。
挿入または時刻の更新が「新しい端末」の判定であり、`new_device_sign_in` の通知の重複の除去を兼ねる。

- `device_hash`：テナントの salt と User-Agent から作る `SaltedHash`。User-Agent そのものと IP アドレスは保存しない。
- `known_sign_in_devices_idle_idx`：保持期限の削除が、サインイン履歴の期間を過ぎて使われていない端末を消すための索引。履歴から外れたブラウザーを既知として扱い続けない。

### `familiar_sign_in_properties`

User がサインインを完了した端末、ネットワーク、国、ASN。
サインインのリスクの算出が、見慣れない性質の判定に読む（[サインインのリスク](features/sign-in-risk.md)）。
`known_sign_in_devices` と違い、User-Agent ではなく端末の識別子の Cookie を照合するので、同じ型のブラウザーを持つ攻撃者を見慣れた端末と取り違えない。

- `kind`：`device` は端末の識別子、`network` は IPv4 の /24 または IPv6 の /48 の接頭辞、`country` は国コード、`asn` は AS 番号である。
- `value_hash`：テナントの salt と種類と値から作る `SaltedHash`。識別子と IP アドレスそのものは保存しない。
- `last_seen_at`：照合は 90 日より古い行を読まず、保持期限の削除が同じ境界で消す。種類ごとに新しい 50 件だけを残す。
- `familiar_sign_in_properties_idle_idx`：保持期限の削除が、使われなくなった行を消すための索引。

### `last_sign_in_locations`

User が最後に完了したサインインの、IP から推定した位置。
サインインのリスクの算出が、ありえない移動の判定に読む（[サインインのリスク](features/sign-in-risk.md)）。

- `user_id`：主キー。User ごとに一行だけを持ち、履歴を残さない。
- `latitude`、`longitude`：0.1 度に丸めた値。IP アドレスは保存しない。
- `accuracy_radius_km`：データが持つ精度の半径。持たないデータでは 0 にする。
- `last_sign_in_locations_idle_idx`：保持期限の削除が、90 日を過ぎた行を消すための索引。
- User の完全削除では Tombstone の行が残り、外部キーの連鎖が働かないので、資格情報と一緒に明示して消す。

### `risky_sign_ins`

管理者が確認する、水準が `none` でないサインイン。

- `session_id`：侵害の確認で終わらせるログインセッション。セッションの行は先に消え得るので、外部キーにしない。Cookie の値なので API では返さない。
- `ip`、`user_agent`：平文で保存する。User の完全削除では Tombstone の行が残り、外部キーの連鎖が働かないので、資格情報と一緒に明示して消す。
- `country_code`：IP の国コード。得られなければ空文字列にする。
- `device_hash`、`network_hash`、`country_hash`、`asn_hash`：`familiar_sign_in_properties` の `value_hash` と同じ計算の値。値を得られなかったサインインと、匿名の IP の国と ASN では空文字列にする。
- `reviewed_by_user_id`：確認した管理者。管理者の削除の後も記録を残すので、外部キーにしない。
- `risky_sign_ins_tenant_state_idx`：確認の状態で絞り込んだ一覧の索引。
- `risky_sign_ins_detected_idx`：保持期限の削除が、90 日を過ぎた行を消すための索引。

### `user_risks`

解消していない[利用者のリスク](features/user-risk.md)。

- `user_id`：主キー。User ごとに一行だけを持ち、解消すると行を消す。履歴は監査のイベントが持つ。
- `reasons`：重複のない理由の集合。
- User の完全削除では Tombstone の行が残り、外部キーの連鎖が働かないので、資格情報と一緒に明示して消す。
