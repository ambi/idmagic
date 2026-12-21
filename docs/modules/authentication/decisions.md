# Authentication の設計判断

| ID | 判断 |
| --- | --- |
| [ADR-AUTHENTICATION-001](#adr-authentication-001) | Kerberos の検証と利用者の同期を分ける |
| [ADR-AUTHENTICATION-002](#adr-authentication-002) | 機微な自己操作に CSRF の防御に加えてステップアップ認証を求める |
| [ADR-AUTHENTICATION-003](#adr-authentication-003) | ログインの流量の制限をアカウントと IP で独立に数え恒久的な締め出しを使わない |
| [ADR-AUTHENTICATION-004](#adr-authentication-004) | パスワードに文字種の構成の規則を設けない |
| [ADR-AUTHENTICATION-005](#adr-authentication-005) | MFA の強制の後の登録を管理者が発行した単回限りの許可に限る |
| [ADR-AUTHENTICATION-006](#adr-authentication-006) | 信頼済みデバイスを端末の指紋ではなくサーバーが発行するシークレットで識別する |
| [ADR-AUTHENTICATION-007](#adr-authentication-007) | 外部 IdP の接続の管理を対話のセッションに限る |
| [ADR-AUTHENTICATION-008](#adr-authentication-008) | ログインの時点のアイデンティティブローカーを Authentication に置く |
| [ADR-AUTHENTICATION-009](#adr-authentication-009) | セキュリティ通知を配送の基盤なしの最大限の努力にする |
| [ADR-AUTHENTICATION-010](#adr-authentication-010) | 既知でない端末の判定に専用の表の upsert を使う |

<a id="adr-authentication-001"></a>

## Kerberos の検証と利用者の同期を分ける

### 背景

Kerberos のサービスチケットはサービス鍵で検証できるが、検証した principal と内部 User の同一性は別の信頼判断である。
Okta の Agentless Desktop SSO はクラウドで Kerberos を検証する一方、製品の前提として AD の統合と delegated authentication を求め、Classic Engine の JIT では AD Agent に UPN を照会する。
「agentless」をディレクトリーへの照会も不要という意味では使わない。
出典は [Okta の前提条件](https://help.okta.com/en-us/content/topics/directory/ad-dsso-prerequisites.htm)と [DSSO と JIT](https://help.okta.com/en-us/Content/Topics/Directory/ad-dsso-about-jit.htm)（2026-10-24 参照）である。

### 決定

Authentication は keytab で直接チケットを検証し、最初は運用管理者が確認した principal と User ID の明示的な対応付けを使う。
API から AD への常時接続は置かない。
この構成は、ディレクトリーの同期と認証の導入を分けるための選択であり、Okta の AD 連携全体と同じ構成ではない。
keytab の利用には [Keycloak の Kerberos 構成](https://www.keycloak.org/docs/latest/server_admin/#_kerberos)の先例がある（2026-10-24 参照）。

AD の同期を利用する場合は、検証済みチケットの PAC の利用者 SID と、指定した Connector から取り込んだ `objectSid` を照合する。
[Microsoft Entra Seamless SSO](https://learn.microsoft.com/en-us/entra/identity/hybrid/connect/how-to-connect-sso) もチケット内の SID で同期済み利用者を検索する。
[Keycloak の LDAP ストレージ](https://github.com/keycloak/keycloak/blob/main/federation/ldap/src/main/java/org/keycloak/storage/ldap/LDAPStorageProvider.java) は principal 属性と LDAP UUID を確認し、Okta は AD Agent で UPN を検索する（2026-12-21 参照）。
IdMagic は非同期取り込みのため、名前の再利用による誤った対応付けを防ぐ SID を採用する。
対応は Sourcing が所有し、Authentication の利用者検索に組み立て地点から渡す。

自動試行はデフォルトで無効とし、Windows のサインインを明示的に選べるようにする。
任意の出口の公開 IP 条件は自動試行にだけ使う。
Okta のルーティングにも `Anywhere` とネットワークゾーンの選択があり、固定 IP の登録は Kerberos の信頼の成立条件ではない。
出典は [Okta のルーティング設定](https://help.okta.com/oie/en-us/content/Topics/directory/ad-dsso-update-default-idp.htm)（2026-10-24 参照）である。

### 検討した代替案

| 案 | 採否と理由 |
| --- | --- |
| LDAP の同期を先に必須にする | 採らない。明示的な対応付けで既存 User の本人確認を提供できるため、同期の運用を認証の前提に増やさない |
| メールアドレスかユーザー名で自動リンクする | 採らない。KDC の principal と同じ文字列でも、既存 User の同一性の根拠にはならない |
| プロキシの利用者名ヘッダーを信頼する | 採らない。ヘッダーの消毒とプロキシの認証という別の信頼境界を増やす |
| OS の GSSAPI を使う | 採らない。静的バイナリと distroless の配布に追加の実行時依存を持ち込む |

### 結果と再検討の条件

同期の導入前は、AD の無効化と名前の再利用を自動検出しないため、運用管理者が対応付けまたは User を失効させる。
同期管理へ移す際は、外部の不変 ID と既存 User を確認し、手動の書き手から明示的に管理を移す。

channel binding は必須とし、未対応クライアントを受け付けない。
ブラウザーの許可設定によっては OS の資格情報ダイアログが表示されるため、一度のチャレンジでダイアログを防げるとは保証しない。
[Okta のブラウザー設定](https://help.okta.com/oie/en-us/Content/Topics/Directory/ad-dsso-configure-browsers.htm)と [Keycloak の注意点](https://www.keycloak.org/docs/latest/server_admin/#_kerberos)（2026-10-24 参照）に従い、対象 OS とブラウザーで実際の無音ログインを検証してから自動試行を広げる。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-AUTHENTICATION-042 | [Kerberos による無音サインイン](features/negotiate.md) |
| REQ-AUTHENTICATION-043 | [Kerberos による無音サインイン](features/negotiate.md) |

この文書は、Authentication の設計判断のうち、代替案を比べたものと、見直す条件が要るものを扱う。
一つの要件やモデルだけを正当化する判断は、機能仕様のその要件またはモデルの判断の欄に置く。

<a id="adr-authentication-002"></a>

## 機微な自己操作に CSRF の防御に加えてステップアップ認証を求める

### 背景

CSRF と同一オリジンの検査は、自己管理の変更の操作を保護するが、セッションの Cookie そのものが盗まれた後には役立たない。
Cookie を持つ攻撃者は、パスワードの変更、MFA の解除、通知先の変更で、アカウントを乗っ取れる。

### 決定

機微な自己操作（`ChangePassword`、`RemoveTotpFactor`、`RequestEmailChange`、`RevokeMyOtherSessions`）には、CSRF と同一オリジンの検査に加えて、直近の再認証（ステップアップ認証）を求める。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| CSRF の防御だけで保護する | 利用者の再認証の手間がない | 盗んだセッションの Cookie で、そのままアカウントを乗っ取れる | Cookie の窃取に対する防御がない |

### 結果と再検討の条件

セッションの Cookie を盗んだ攻撃者が、そのままアカウントを乗っ取れない。
その代わり、利用者は機微な操作の前に再認証する。ログインの直後の 5 分は再認証済みとみなす。
パスキーのように、操作ごとの再認証が利用者の手間にならない方式が標準になった場合に、対象の操作を見直す。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-AUTHENTICATION-012 | [TOTP](features/totp.md) |
| REQ-AUTHENTICATION-029 | [信頼済みデバイス](features/trusted-device.md) |

<a id="adr-authentication-003"></a>

## ログインの流量の制限をアカウントと IP で独立に数え恒久的な締め出しを使わない

### 背景

辞書攻撃は特定のアカウントを、credential stuffing は一つの発信元から多数のアカウントを狙う。
恒久的な締め出しは、攻撃者が正当な利用者を締め出す手段にもなる。

### 決定

ログインの流量の制限は、アカウント単位と IP 単位の失敗を独立に数え、ハッシュ化した識別子を鍵とし、恒久的な締め出しは使わない。
共有のスロットルのストアへ到達できないときは、抑制のない試行を通さず失敗させる。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| 一定回数の失敗でアカウントを恒久的に締め出す | 総当たりを確実に止める | 攻撃者が、正当な利用者を任意に締め出せる | 可用性への攻撃になる |
| アカウント単位だけで数える | 実装が単純になる | 一つの発信元から多数のアカウントを試す攻撃を止められない | credential stuffing を抑止できない |

### 結果と再検討の条件

二つの攻撃の形を、時間の窓で自然に回復する制限で抑止する。
その代わり、分散した発信元からの低速な攻撃は、この制限だけでは止められない。
分散した攻撃への対策（リスクに基づく認証など）を加える場合に見直す。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-AUTHENTICATION-007 | [ログイン](features/sign-in.md) |

<a id="adr-authentication-004"></a>

## パスワードに文字種の構成の規則を設けない

### 背景

「記号を含める」「大文字を含める」などの構成の規則は、多くの製品が採用している。
NIST SP 800-63B-4 は、これを SHALL NOT としている。

### 決定

文字種の構成の規則と、強制的な定期の変更は要求しない。
代わりに、長さ、漏洩と辞書との照合、ログインのスロットル、MFA を適用する。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| 構成の規則を強制する | 監査の確認項目を満たしやすい | `password` を `Password1!` に変えるような予測しやすい対応を促し、問い合わせの負荷やパスワードの使い回しを増やす | 推測への耐性ではなく、予測しやすさを上げる |

### 結果と再検討の条件

パスワードのポリシーは NIST SP 800-63B-4 に従う。
PCI DSS v4.0 のような適合の確認項目のために、デフォルトで無効なテナントごとの選択として後から加える可能性は残る。
その場合、そのテナントにとって `NIST63B4-NO-COMPOSITION` の採否は、明示的な逸脱になる。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-AUTHENTICATION-010 | [パスワード](features/password.md) |

<a id="adr-authentication-005"></a>

## MFA の強制の後の登録を管理者が発行した単回限りの許可に限る

### 背景

ある時点から MFA を強制すると、鶏と卵の問題が生じる。
未登録のユーザーをすべて拒むと、正当な新規のユーザーと、認証の要素を失った利用者の復旧が止まる。

### 決定

MFA の強制の開始の後、未登録のユーザーが登録の専用の流れに到達できるのは、管理者が発行した単回限りの `MfaEnrollmentBypass` を通じてだけとする。
素のパスワードの成功だけでは、決して到達できない。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| パスワードの検証に成功すれば、誰でも認証の要素を登録できる | 管理者の手間がない | パスワードを知る攻撃者が自身の認証の要素を登録し、MFA の要件を無効にできる | MFA を強制する意味がなくなる |

### 結果と再検討の条件

パスワードだけを知る攻撃者は、認証の要素を登録できない。
その代わり、強制の開始の後に未登録のユーザーが登録するには、管理者が許可を発行する。
本人確認を管理者に頼らない登録の手段（検証済みのメールと組み合わせる方式など）を入れる場合に見直す。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-AUTHENTICATION-018 | [多要素認証](features/mfa.md) |
| REQ-AUTHENTICATION-020 | [多要素認証](features/mfa.md) |

<a id="adr-authentication-006"></a>

## 信頼済みデバイスを端末の指紋ではなくサーバーが発行するシークレットで識別する

### 背景

信頼済みデバイスは、端末を識別できなければ成り立たない。

### 決定

信頼済みデバイスは、端末の指紋ではなく、selector と verifier に分けたサーバーが発行するシークレットで識別し、利用のたびに回転させる。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| User-Agent や画面の解像度の組み合わせ（端末の指紋）で識別する | cookie が要らない | 攻撃者が複製でき、正規の利用者の側では更新のたびに変わる | どちらの方向にも外れる |

### 結果と再検討の条件

盗まれた古い cookie は、正規の利用者が次に同じ端末でログインした時点で無効になる。
その代わり、cookie を消した端末は、改めて記憶させる必要がある。
端末に束縛された鍵（Device Bound Session Credentials など）が広く使えるようになった場合に見直す。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-AUTHENTICATION-027 | [信頼済みデバイス](features/trusted-device.md) |

<a id="adr-authentication-007"></a>

## 外部 IdP の接続の管理を対話のセッションに限る

### 背景

攻撃者が管理する IdP を登録できることは、任意のユーザーとしてサインインできることと同じであり、認証の迂回そのものである。

### 決定

外部 IdP の接続の参照と変更は、ブラウザーのログインセッションまたは管理ポータルのアクセストークンからだけ行え、API アクセストークンからは到達できない。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| 既存の設定の変更のスコープへ畳み込む | 接続を自動化から管理できる | 設定を更新するために発行したトークンが、黙って認証の迂回の能力を得る | 権限の範囲が、スコープの名前から読み取れなくなる |

### 結果と再検討の条件

認証の迂回の能力は、対話のセッションの管理者にだけある。
その代わり、外部 IdP の接続の構成を自動化できない。
外部 IdP の接続に専用のスコープを設ける場合に見直す。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-AUTHENTICATION-025 | [外部 IdP との連携](features/federation.md) |

<a id="adr-authentication-008"></a>

## ログインの時点のアイデンティティブローカーを Authentication に置く

### 背景

外部の IdP によるログインは、上流の接続、外部 subject の関連付け、関連付けと JIT のポリシー、セッションの発行からなる。
外部からアイデンティティを取り込む `Sourcing` のモジュールがある。

### 決定

ログインの時点のアイデンティティブローカーは、`Sourcing` へ分けず、Authentication が直接担う。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| `Sourcing` に置く | 外部の権威との関係を一つのモジュールに集められる | 相関と JIT の判断は、セッションの発行と不可分である | ログインの判断が、二つのモジュールに分かれる |

### 結果と再検討の条件

相関と JIT の判断は、セッションの発行と同じモジュールで行う。
`Sourcing` が扱うのは、永続的な関連付けを持つ外部の権威からの継続的な取り込みだけである。
ログインの時点の関連付けを、継続的な同期の結果に従わせる要求が出た場合に見直す。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-AUTHENTICATION-001 | [外部 IdP との連携](features/federation.md) |
| REQ-AUTHENTICATION-002 | [外部 IdP との連携](features/federation.md) |

<a id="adr-authentication-009"></a>

## セキュリティ通知を配送の基盤なしの最大限の努力にする

### 背景

セキュリティ通知は、ログインや資格情報の変更の後に送る。
SMTP の待ち時間は最大 10 秒である。

### 決定

通知は最大限の努力とし、送信は配信点から切り離す。
配送の outbox、再送、dead-letter は持たない。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| 通知のために outbox と再送の基盤を設ける | プロセスが落ちても通知が届く | より重要なパスワードのリセットとメールアドレスの検証が、同期の最大限の努力のままである | 通知にだけ配送の基盤を設けても、一貫性がない |

### 結果と再検討の条件

SMTP の待ち時間でログインのレスポンスを延ばさず、送信の失敗が元の操作を巻き戻すこともない。
その代わり、プロセスが落ちれば送信中の通知は失われる。
メールの配送の基盤を製品全体に入れる場合に、通知もそれに載せる。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-AUTHENTICATION-031 | [セキュリティ通知](features/security-notification.md) |

<a id="adr-authentication-010"></a>

## 既知でない端末の判定に専用の表の upsert を使う

### 背景

既知でない端末からのサインインだけを通知したい。
サインイン履歴は、監査のストアに `UserAuthenticated` として残っている。

### 決定

既知でない端末の判定は、専用の `known_sign_in_devices` の upsert で行い、監査のストアの走査に載せない。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| サインイン履歴（`audit_events` の `UserAuthenticated`）を走査する | 表を増やさずに済む | 監査のストアには端末で引く索引がなく、判定のたびに直近のレコードの走査になる。保持期間の掃除が判定の意味を静かに変える | 判定が遅く、意味が不安定になる |

### 結果と再検討の条件

判定は 1 レコードの upsert で済み、判定そのものが通知の重複排除になる。
その代わり、端末の記録を別に保ち、サインイン履歴と同じ保持期間で掃除する。
端末の識別を cookie のような強い手がかりに変える場合に見直す。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-AUTHENTICATION-030 | [セキュリティ通知](features/security-notification.md) |
