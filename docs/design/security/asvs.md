# OWASP ASVS 5.0.0 との対応表

## 概要

[OWASP ASVS 5.0.0](https://github.com/OWASP/ASVS/tree/v5.0.0/5.0/en) の 273 件の要件について、IdMagic の文書がそうすべきと定めているかを判定した表である。
内訳は、定めあり 218 件、定めなし 0 件、不適合 30 件、対象外 25 件である。
不適合のうち 26 件は、満たさない理由を脅威モデル、判断記録、設計文書か、この表の根拠の列に書いて受け入れている。
残る 4 件（6.3.1、6.4.1、6.4.6、10.4.9）は直しておらず、受け入れてもいない。
「定めあり」は文書に定めがあることを示し、実装が守っていることは保証しない。

## 採用する基準とレベル

対応表の軸は ASVS 5.0.0 にする。要件ごとに、満たすかを判定できるためである。
目標は Level 2 とし、V6（認証）、V7（セッション）、V9（自己完結型トークン）、V10（OAuth と OIDC）は Level 3 も判定する。
IdMagic は ID 基盤であり、この分野の侵害は接続先のすべてに及ぶためである。

次の基準は、ASVS の抜けを確認するために使う。表の行は作らない。

- [OWASP Top 10:2025](https://top10.owasp.org/2025)
- [OWASP API Security Top 10 2023](https://api-security.owasp.org/editions/2023/en/0x11-t10)
- [NIST SP 800-218 SSDF 1.1](https://csrc.nist.gov/projects/ssdf)

実装の指針には [OWASP Cheat Sheet Series](https://cheatsheetseries.owasp.org/) を使う。

## 表の読み方

要件の本文は写さず、番号で参照する。「項目」の列は、番号を探すための短い見出しで、要件の言い換えではない。
`THREAT-NNN` は[脅威モデル](threat-model.md)の行である。

| 判定 | 意味 | 根拠の列に書くもの | 直すとき |
| --- | --- | --- | --- |
| 定めあり | そうすべきと文書に定めている | 定めている文書か脅威の番号 | その定めを変えたとき |
| 定めなし | どの文書にも定めていないか、一部の箇所にしか定めていない | 定めがある範囲 | ルールを足したとき |
| 不適合 | 満たしていないと分かっている | 欠けている点。受け入れたなら理由の場所と「受容済み」、まだ決めていないなら「判断待ち」 | 直したとき、受け入れるかを決めたとき |
| 対象外 | 要件の対象を持たない | 理由 | 構成が大きく変わったとき |

判定はルールを変える変更と同じ変更で直す。実装を読み直して判定を保つことはしない。

## V1 エンコードと無害化

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 1.1.1 | 復号は一度だけ行う | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 1.1.2 | 出力の直前にエスケープする | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 1.2.1 | HTTP、HTML、XML の文脈に合うエンコード | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 1.2.2 | URL の組み立てとプロトコルの制限 | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 1.2.3 | JavaScript と JSON の組み立て | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 1.2.4 | 問い合わせのパラメーター化 | 定めあり | THREAT-073 |
| 1.2.5 | OS コマンドの注入 | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 1.2.6 | LDAP の注入 | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 1.2.7 | XPath の注入 | 対象外 | XPath を使わない |
| 1.2.8 | LaTeX の注入 | 対象外 | LaTeX を使わない |
| 1.2.9 | 正規表現の特殊文字 | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 1.3.1 | WYSIWYG の HTML の無害化 | 対象外 | 利用者が HTML を編集する欄を持たない |
| 1.3.2 | 動的なコードの実行を避ける | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 1.3.3 | 危険な文脈へ渡す値の無害化 | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 1.3.4 | SVG の無害化 | 定めあり | [ブランディングの実行例](../../modules/tenancy/features/branding.feature.md) |
| 1.3.5 | 利用者が書くテンプレートや式の無害化 | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 1.3.6 | SSRF の防御 | 定めあり | THREAT-050、THREAT-088、THREAT-115、THREAT-144 |
| 1.3.7 | テンプレートの注入 | 定めあり | [通知テンプレート](../../modules/tenancy/features/notification-template.md)。通知テンプレートの差し込み変数は許可した集合に限る |
| 1.3.8 | JNDI の注入 | 対象外 | Java を使わない |
| 1.3.9 | memcache の注入 | 対象外 | memcache を使わない |
| 1.3.10 | 書式文字列 | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 1.3.11 | SMTP の注入 | 定めあり | [パスワード](../../modules/authentication/features/password.md)。SMTP に渡す前に CRLF と NUL を除く |
| 1.4.1 | メモリ安全な文字列の操作 | 対象外 | メモリ安全な言語（Go、TypeScript）だけを使う |
| 1.4.2 | 整数のあふれ | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 1.4.3 | 解放済みメモリの参照 | 対象外 | ガベージコレクションを持つ言語だけを使う |
| 1.5.1 | XML パーサーの制限 | 定めあり | [SAML の XML の処理](../../modules/saml/security.md#xml-の処理) |
| 1.5.2 | 安全でない逆シリアル化 | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |

## V2 検証と業務ロジック

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 2.1.1 | 入力の検証規則の文書化 | 定めあり | [外部入力の扱い](../../development/coding-style.md#外部入力の扱い)、[文字列長の上限](../application/api-guidelines.md#文字列長の上限) |
| 2.1.2 | 組み合わせの整合の文書化 | 定めあり | [項目の組み合わせと操作の順序](../../development/coding-style.md#項目の組み合わせと操作の順序) |
| 2.1.3 | 業務上の上限の文書化 | 定めあり | [クォータ](../../modules/tenancy/features/quota.md)、[上限とレートリミット](../application/api-guidelines.md#上限とレートリミット) |
| 2.2.1 | すべての入力の検証 | 定めあり | [外部入力の扱い](../../development/coding-style.md#外部入力の扱い) |
| 2.2.2 | 信頼できる層での検証 | 定めあり | [外部入力の扱い](../../development/coding-style.md#外部入力の扱い) |
| 2.2.3 | 関連する項目の組み合わせ | 定めあり | [項目の組み合わせと操作の順序](../../development/coding-style.md#項目の組み合わせと操作の順序) |
| 2.3.1 | 手順の順序の強制 | 定めあり | [項目の組み合わせと操作の順序](../../development/coding-style.md#項目の組み合わせと操作の順序) |
| 2.3.2 | 業務上の上限の実装 | 定めあり | [クォータ](../../modules/tenancy/features/quota.md) |
| 2.3.3 | 業務操作のトランザクション | 定めあり | [一貫性の境界と永続化](../application/design-guidelines.md#一貫性の境界と永続化) |
| 2.3.4 | 限りある資源の排他 | 定めあり | [同時の更新と排他](../data/database.md#同時の更新と排他) |
| 2.4.1 | 自動化への対策 | 定めあり | [上限とレートリミット](../application/api-guidelines.md#上限とレートリミット) |

## V3 Web フロントエンド

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 3.2.1 | 応答が別の文脈で描画されない | 定めあり | [メディアタイプと文字集合](../application/api-guidelines.md#メディアタイプと文字集合)、[セキュリティレスポンスヘッダー](../application/api-guidelines.md#セキュリティレスポンスヘッダー) |
| 3.2.2 | テキストを安全に描画する | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 3.3.1 | Cookie の Secure と接頭辞 | 定めあり | [セッション](../../modules/authentication/features/session.md#セキュリティ) |
| 3.3.2 | Cookie の SameSite | 定めあり | THREAT-001 |
| 3.3.3 | Cookie の `__Host-` 接頭辞 | 不適合 | THREAT-154。パス形式のテナントは `__Secure-` 接頭辞を使う。受容済み |
| 3.3.4 | Cookie の HttpOnly | 定めあり | [Cookie の属性](../application/api-guidelines.md#cookie-の属性) |
| 3.4.1 | HSTS | 定めあり | [HSTS](../application/api-guidelines.md#hsts)、THREAT-011 |
| 3.4.2 | CORS の許可元 | 定めあり | [ほかのオリジンからの読み取り](../application/api-guidelines.md#ほかのオリジンからの読み取り) |
| 3.4.3 | Content-Security-Policy | 定めあり | [セキュリティレスポンスヘッダー](../application/api-guidelines.md#セキュリティレスポンスヘッダー) |
| 3.4.4 | すべての応答の nosniff | 定めあり | [HTTP API の共通の要件](../../modules/system/features/http-api.md)、[セキュリティレスポンスヘッダー](../application/api-guidelines.md#セキュリティレスポンスヘッダー) |
| 3.4.5 | Referrer-Policy | 定めあり | [セキュリティレスポンスヘッダー](../application/api-guidelines.md#セキュリティレスポンスヘッダー)、THREAT-005 |
| 3.4.6 | frame-ancestors | 定めあり | [セキュリティレスポンスヘッダー](../application/api-guidelines.md#セキュリティレスポンスヘッダー)、THREAT-002 |
| 3.5.1 | CSRF の防御 | 定めあり | THREAT-001 |
| 3.5.2 | プリフライトに頼る場合の確認 | 対象外 | CSRF はトークンと Origin で防ぎ、プリフライトに頼らない |
| 3.5.3 | 安全でないメソッドで機微な操作をする | 定めあり | [HTTP メソッドの割り当て](../application/api-guidelines.md#http-メソッドの割り当て) |
| 3.5.4 | 別のアプリケーションは別のホスト名 | 定めあり | [同一オリジンへの集約](../infrastructure/network.md#同一オリジンへの集約) |
| 3.5.5 | postMessage の送信元の確認 | 定めあり | [状態の置き場所](../application/frontend.md#状態の置き場所) |
| 3.7.1 | 保守されている技術だけを使う | 定めあり | [フロントエンドの設計](../application/frontend.md#採用するライブラリ) |
| 3.7.2 | 外部への自動の転送は許可したものだけ | 定めあり | THREAT-043 |

## V4 API

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 4.1.1 | Content-Type と文字集合 | 定めあり | [メディアタイプと文字集合](../application/api-guidelines.md#メディアタイプと文字集合) |
| 4.1.2 | HTTP から HTTPS への自動の転送 | 不適合 | [エッジの TLS 終端と L7 の防御](../infrastructure/network.md#エッジの-tls-終端と-l7-の防御)。画面と API が同じホスト名なので、API の経路も HTTPS へ転送する。受容済み |
| 4.1.3 | 中継が付けるヘッダーを利用者が偽れない | 定めあり | THREAT-100、THREAT-009 |
| 4.2.1 | リクエストスマグリング | 定めあり | [エッジの TLS 終端と L7 の防御](../infrastructure/network.md#エッジの-tls-終端と-l7-の防御) |
| 4.3.1 | GraphQL の問い合わせの制限 | 対象外 | GraphQL を使わない |
| 4.3.2 | GraphQL の内省 | 対象外 | GraphQL を使わない |
| 4.4.1 | WebSocket の暗号化 | 対象外 | WebSocket を使わない |
| 4.4.2 | WebSocket の Origin | 対象外 | WebSocket を使わない |
| 4.4.3 | WebSocket のトークン | 対象外 | WebSocket を使わない |
| 4.4.4 | WebSocket への移行 | 対象外 | WebSocket を使わない |

## V5 ファイル

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 5.1.1 | 受け付けるファイルの文書化 | 定めあり | [ブランディング](../../modules/tenancy/features/branding.md)、[アプリケーションカタログ](../../modules/application/features/catalog.md)、[CSV の一括転送](../application/api-guidelines.md#csv-の一括転送) |
| 5.2.1 | 受け付ける大きさの上限 | 定めあり | THREAT-007 |
| 5.2.2 | 拡張子と中身の一致 | 定めあり | [ブランディング](../../modules/tenancy/features/branding.md)、[CSV の転送](../../modules/identity-management/features/csv-transfer.md) |
| 5.2.3 | 圧縮ファイルの展開の上限 | 定めあり | [SAML の XML の処理](../../modules/saml/security.md#xml-の処理) |
| 5.3.1 | 保存したファイルを実行しない | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 5.3.2 | ファイルパスを入力から作らない | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 5.4.1 | ファイル名の検証 | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 5.4.2 | 配るファイル名のエンコード | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 5.4.3 | ウイルス検査 | 不適合 | 検査しない。受け付けるのは、中身から形式を判定する小さな画像と、値だけを読み取る CSV だけで、配る画像はブラウザーに実行させない。受容済み |

## V6 認証

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 6.1.1 | 総当たりへの対策の文書化 | 定めあり | [上限とレートリミット](../application/api-guidelines.md#上限とレートリミット)、[サインインのセキュリティ上の考慮](../../modules/authentication/features/sign-in.md#セキュリティ上の考慮) |
| 6.1.2 | パスワードに使えない固有の語の一覧 | 定めあり | [パスワード](../../modules/authentication/features/password.md) |
| 6.1.3 | 認証経路の一覧と強度の文書化 | 定めあり | [認証の経路](../../modules/authentication/README.md#認証の経路) |
| 6.2.1 | パスワードの最小の長さ | 定めあり | [Authentication の標準](../../modules/authentication/standards.md) |
| 6.2.2 | パスワードを変更できる | 定めあり | [パスワード](../../modules/authentication/features/password.md) |
| 6.2.3 | 変更に現在のパスワードを求める | 定めあり | [パスワード](../../modules/authentication/features/password.md) |
| 6.2.4 | よく使われるパスワードの拒否 | 定めあり | [パスワード](../../modules/authentication/features/password.md) |
| 6.2.5 | 文字の種類の規則を課さない | 定めあり | [文字種の規則を設けない判断](../../modules/authentication/decisions.md#パスワードに文字種の構成の規則を設けない) |
| 6.2.6 | 入力欄を伏せる | 定めあり | [検証の分担](../application/user-interface.md#検証の分担) |
| 6.2.7 | 貼り付けとパスワードマネージャーを許す | 定めあり | [検証の分担](../application/user-interface.md#検証の分担) |
| 6.2.8 | 受け取ったまま照合する | 定めあり | [認証の経路](../../modules/authentication/README.md#認証の経路) |
| 6.2.9 | 64 文字以上を許す | 定めあり | [パスワード](../../modules/authentication/features/password.md) |
| 6.2.10 | 定期変更を強制しない | 定めあり | [パスワード](../../modules/authentication/features/password.md) |
| 6.2.11 | 固有の語の拒否 | 定めあり | [パスワード](../../modules/authentication/features/password.md) |
| 6.2.12 | 漏えいしたパスワードの拒否 | 不適合 | THREAT-034。辞書にない漏えいパスワードとの照合は、設定で有効にする。受容済み |
| 6.3.1 | 総当たりと使い回しへの対策 | 不適合 | パスワードのサインインは THREAT-033 が定める。第二要素のコードとステップアップ認証には試行回数の制限がない。未解決で、直し方は判断待ち |
| 6.3.2 | デフォルトのアカウントがない | 定めあり | [認証の経路](../../modules/authentication/README.md#認証の経路)、THREAT-078 |
| 6.3.3 | 多要素認証 | 不適合 | THREAT-159。新しいテナントは第二要素を求めない。制御面の操作には求める。受容済み |
| 6.3.4 | 文書にない認証経路がない | 定めあり | [認証の経路](../../modules/authentication/README.md#認証の経路) |
| 6.3.5 | 不審な認証の通知 | 定めあり | [セキュリティ通知](../../modules/authentication/features/security-notification.md) |
| 6.3.6 | メールを認証要素にしない | 定めあり | [認証の経路](../../modules/authentication/README.md#認証の経路) |
| 6.3.7 | 認証情報の変更の通知 | 定めあり | THREAT-040 |
| 6.3.8 | 利用者の存在を推測できない | 定めあり | THREAT-038 |
| 6.4.1 | 初期パスワードと有効化コード | 不適合 | CSV で作った User には初回のパスワードの変更を求めるが、管理画面と管理 API で作った User には求めない。未解決で、直すかは判断待ち |
| 6.4.2 | 秘密の質問を使わない | 定めあり | [認証の経路](../../modules/authentication/README.md#認証の経路) |
| 6.4.3 | 再設定が多要素認証を迂回しない | 定めあり | [パスワード](../../modules/authentication/features/password.md)、[認証の経路](../../modules/authentication/README.md#認証の経路) |
| 6.4.4 | 要素を失ったときの本人確認 | 定めあり | [認証の経路](../../modules/authentication/README.md#認証の経路)、[多要素認証](../../modules/authentication/features/mfa.md) |
| 6.4.5 | 期限のある認証手段の更新の案内 | 不適合 | [認証の経路](../../modules/authentication/README.md#認証の経路)。期限を過ぎてもサインインでき、その場で変えられるので、事前の通知を送らない。受容済み |
| 6.4.6 | 管理者はパスワードを選べない | 不適合 | 管理者は User の作成時に初期パスワードを決めるので、値を知っている。未解決で、6.4.1 と合わせて判断待ち |
| 6.5.1 | 一回限りのコードの再利用の拒否 | 定めあり | [TOTP](../../modules/authentication/features/totp.md)、[復旧コード](../../modules/authentication/features/recovery.md) |
| 6.5.2 | エントロピーの低いコードの保存 | 定めあり | [復旧コード](../../modules/authentication/features/recovery.md) |
| 6.5.3 | 暗号論的な乱数で作る | 定めあり | [推測されてはならない値](../../development/coding-style.md#推測されてはならない値) |
| 6.5.4 | 20 ビット以上のエントロピー | 定めあり | [復旧コード](../../modules/authentication/features/recovery.md)、[TOTP](../../modules/authentication/features/totp.md) |
| 6.5.5 | コードの有効時間 | 不適合 | THREAT-153。TOTP は前後 1 ステップを許し、最長 90 秒受け付ける。受容済み |
| 6.5.6 | 認証要素の失効 | 定めあり | [多要素認証](../../modules/authentication/features/mfa.md)、[WebAuthn](../../modules/authentication/features/webauthn.md) |
| 6.5.7 | 生体認証は補助にだけ使う | 対象外 | 生体情報を扱わない。WebAuthn の利用者の確認は認証器の中で行う |
| 6.5.8 | TOTP の時刻は信頼できる源 | 定めあり | [推測されてはならない値](../../development/coding-style.md#推測されてはならない値) |
| 6.6.1 | 電話網の OTP | 対象外 | SMS と電話の OTP を提供しない |
| 6.6.2 | 帯域外の要求の束縛 | 定めあり | THREAT-041、THREAT-112、[パスワード](../../modules/authentication/features/password.md) |
| 6.6.3 | 帯域外のコードの総当たりへの対策 | 定めあり | [上限とレートリミット](../application/api-guidelines.md#上限とレートリミット)、THREAT-041 |
| 6.6.4 | プッシュ通知の繰り返し | 定めあり | [リソースアクセス](../../modules/oauth2/features/resource-access.md)、THREAT-041 |
| 6.7.1 | 検証用の証明書の改ざんの防止 | 定めあり | [機微の区分と保護](../data/lifecycle.md#機微の区分と保護)。公開鍵と証明書は、書き込みの権限を限る |
| 6.7.2 | チャレンジの長さと一意性 | 定めあり | [WebAuthn](../../modules/authentication/features/webauthn.md) |
| 6.8.1 | 別の IdP による詐称の防止 | 定めあり | [フェデレーション](../../modules/authentication/features/federation.md) |
| 6.8.2 | アサーションの署名の検証 | 定めあり | [フェデレーション](../../modules/authentication/features/federation.md) |
| 6.8.3 | SAML アサーションの再利用の拒否 | 定めあり | [一回限りの資格情報と保存](../../development/coding-style.md#一回限りの資格情報と保存) |
| 6.8.4 | 外部 IdP の認証の強度の確認 | 定めあり | [認証の強度](../../modules/authentication/features/session.md#認証の強度)、[認証の経路](../../modules/authentication/README.md#認証の経路) |

## V7 セッション

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 7.1.1 | 無操作と絶対の期限の文書化 | 定めあり | [期限と同時セッション](../../modules/authentication/features/session.md#期限と同時セッション) |
| 7.1.2 | 同時セッション数の文書化 | 定めあり | [期限と同時セッション](../../modules/authentication/features/session.md#期限と同時セッション) |
| 7.1.3 | 連携先とのセッションの調整の文書化 | 定めあり | [期限と同時セッション](../../modules/authentication/features/session.md#期限と同時セッション)、[ログアウト](../../modules/oauth2/features/logout.md) |
| 7.2.1 | サーバーでの検証 | 定めあり | [セッション](../../modules/authentication/features/session.md) |
| 7.2.2 | 動的に作るセッション識別子 | 定めあり | [セッション](../../modules/authentication/features/session.md) |
| 7.2.3 | 128 ビット以上の乱数 | 不適合 | THREAT-155。セッションの ID は 122 ビットの乱数の UUID である。受容済み |
| 7.2.4 | 認証のたびに作り直す | 不適合 | THREAT-155。サインインで新しい ID を作るが、前のセッションを終えず、ステップアップ認証では ID を変えない。受容済み |
| 7.3.1 | 無操作の期限 | 定めあり | [期限と同時セッション](../../modules/authentication/features/session.md#期限と同時セッション)。1 時間の固定の期限が無操作の期限を兼ねる |
| 7.3.2 | 絶対の期限 | 定めあり | [セッション](../../modules/authentication/features/session.md) |
| 7.4.1 | 終了後は使えない | 定めあり | [セッション](../../modules/authentication/features/session.md) |
| 7.4.2 | 無効化と削除でセッションを終える | 定めあり | THREAT-029 |
| 7.4.3 | 要素の変更の後にほかのセッションを終える選択 | 定めあり | [期限と同時セッション](../../modules/authentication/features/session.md#期限と同時セッション) |
| 7.4.4 | ログアウトの操作が見える | 定めあり | [外枠とタイトル](../application/user-interface.md#外枠とタイトル) |
| 7.4.5 | 管理者がセッションを終える | 定めあり | [セッション](../../modules/authentication/features/session.md) |
| 7.5.1 | 機微な変更の前の再認証 | 定めあり | [ステップアップ認証](authorization.md#ステップアップ認証) |
| 7.5.2 | 本人の一覧と終了（再認証のうえ） | 不適合 | THREAT-155。ほかのすべてのセッションの一括の失効には再認証を求めるが、個別の失効には求めない。受容済み |
| 7.5.3 | 特に機微な操作の追加の認証 | 定めあり | [ステップアップ認証](authorization.md#ステップアップ認証) |
| 7.6.1 | RP と IdP の間の期限と終了 | 定めあり | [期限と同時セッション](../../modules/authentication/features/session.md#期限と同時セッション)、[認証の保証](authorization.md#認証の保証) |
| 7.6.2 | 利用者の操作なしにセッションを作らない | 不適合 | THREAT-155。統合 Windows 認証は、利用者の操作なしにセッションを作る。受容済み |

## V8 認可

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 8.1.1 | 機能とデータの認可規則の文書化 | 定めあり | [認可設計](authorization.md) |
| 8.1.2 | 項目単位の認可規則の文書化 | 定めあり | [受け付ける項目と返す項目](../application/api-guidelines.md#受け付ける項目と返す項目) |
| 8.2.1 | 機能単位の認可 | 定めあり | [認可設計](authorization.md)、THREAT-024 |
| 8.2.2 | データ単位の認可 | 定めあり | THREAT-017、THREAT-013 |
| 8.2.3 | 項目単位の認可 | 定めあり | [受け付ける項目と返す項目](../application/api-guidelines.md#受け付ける項目と返す項目)、[レスポンスが決して含まないもの](authorization.md#レスポンスが決して含まないもの) |
| 8.3.1 | 信頼できる層で強制する | 定めあり | [認可設計](authorization.md) |
| 8.4.1 | テナントの分離 | 定めあり | [テナント境界](authorization.md#テナント境界)、THREAT-013、THREAT-019 |

## V9 自己完結型トークン

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 9.1.1 | 署名の検証の後に中身を使う | 定めあり | THREAT-052 |
| 9.1.2 | アルゴリズムの許可一覧 | 定めあり | THREAT-052 |
| 9.1.3 | 検証鍵は信頼した源から | 定めあり | THREAT-060 |
| 9.2.1 | 有効期間の検証 | 定めあり | [API トークンの認証](../../modules/api-tokens/features/authentication.md) |
| 9.2.2 | トークンの種類と用途の検証 | 定めあり | [その他の境界の規則](authorization.md#その他の境界の規則) |
| 9.2.3 | audience の検証 | 定めあり | [スコープの語彙](authorization.md#スコープの語彙) |
| 9.2.4 | audience の限定 | 定めあり | THREAT-116、THREAT-138 |

## V10 OAuth と OIDC

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 10.1.1 | 必要な部品だけがトークンを持つ | 不適合 | THREAT-004。SPA がアクセストークンを持つ。受容済み |
| 10.1.2 | クライアントは自分が始めた応答だけを受ける | 定めあり | [フェデレーション](../../modules/authentication/features/federation.md) |
| 10.2.1 | コードフローの CSRF の防御 | 定めあり | THREAT-042 |
| 10.2.2 | mix-up の防御 | 定めあり | THREAT-044、THREAT-140 |
| 10.2.3 | 必要なスコープだけを求める | 定めあり | [その他の境界の規則](authorization.md#その他の境界の規則) |
| 10.3.1 | リソースサーバーの audience の検証 | 定めあり | [その他の境界の規則](authorization.md#その他の境界の規則)、[スコープの語彙](authorization.md#スコープの語彙)。ポータルのトークンは、`aud` ではなく境界のスコープで宛先を確かめる |
| 10.3.2 | 委任のクレームで認可する | 定めあり | THREAT-006、THREAT-027 |
| 10.3.3 | 再割り当てされない値で利用者を特定する | 定めあり | [User](../../modules/identity-management/features/user.md) |
| 10.3.4 | 認証の強度の確認 | 定めあり | [認証の保証](authorization.md#認証の保証) |
| 10.3.5 | 送信者制約の要求 | 不適合 | THREAT-138。送信者制約を求めない接続先がある。受容済み |
| 10.4.1 | リダイレクト先の完全一致 | 定めあり | THREAT-043 |
| 10.4.2 | 認可コードは一回だけ | 定めあり | THREAT-042 |
| 10.4.3 | 認可コードの寿命 | 定めあり | [認可](../../modules/oauth2/features/authorization.md)。60 秒以下 |
| 10.4.4 | 許可するグラントの限定 | 定めあり | [トークン](../../modules/oauth2/features/token.md)、[デバイス認可](../../modules/oauth2/features/device.md) |
| 10.4.5 | リフレッシュトークンの再生への対策 | 定めあり | THREAT-045 |
| 10.4.6 | PKCE の必須 | 不適合 | [PKCE の必須化の判断](../../modules/oauth2/decisions.md#pkce-の必須化を公開クライアントと-fapi-のクライアントに限る)。PKCE の必須は公開クライアントと FAPI に限る。受容済み |
| 10.4.7 | 認証なしの動的登録の対策 | 定めあり | THREAT-150 |
| 10.4.8 | リフレッシュトークンの絶対の期限 | 定めあり | [トークン](../../modules/oauth2/features/token.md) |
| 10.4.9 | 利用者の画面からの失効 | 不適合 | 利用者は同意を取り消せるが、取り消す前に発行したリフレッシュトークンは期限まで使える。未解決で、直すかは判断待ち |
| 10.4.10 | confidential クライアントの認証 | 定めあり | [クライアント](../../modules/oauth2/features/client.md) |
| 10.4.11 | 必要なスコープだけを割り当てる | 定めあり | [その他の境界の規則](authorization.md#その他の境界の規則) |
| 10.4.12 | response_mode の限定 | 不適合 | THREAT-158。クライアントごとに限定しない。受容済み |
| 10.4.13 | PAR の必須 | 不適合 | THREAT-158。PAR は FAPI のクライアントにだけ求める。受容済み |
| 10.4.14 | 送信者制約付きのトークンだけを発行する | 不適合 | THREAT-138。Bearer トークンも発行する。受容済み |
| 10.4.15 | authorization_details の改ざんの防止 | 不適合 | THREAT-158。PAR を使わない要求も受け、内容を同意の画面で確かめさせる。受容済み |
| 10.4.16 | 強いクライアント認証の必須 | 不適合 | THREAT-158。公開クライアントと `client_secret` も受け付ける。受容済み |
| 10.5.1 | ID トークンの再生の防止 | 定めあり | [フェデレーション](../../modules/authentication/features/federation.md) |
| 10.5.2 | 利用者を `sub` で特定する | 定めあり | [フェデレーション](../../modules/authentication/features/federation.md) |
| 10.5.3 | 発行者の詐称の拒否 | 定めあり | [上流の OAuth の接続](../../modules/upstream-oauth/features/connector.md) |
| 10.5.4 | ID トークンの audience の検証 | 定めあり | [Authentication の標準](../../modules/authentication/standards.md) |
| 10.5.5 | バックチャネルログアウトの受信 | 対象外 | IdMagic は RP としてバックチャネルログアウトを受信しない |
| 10.6.1 | response mode の限定 | 定めあり | [プロトコルエンドポイント](../../modules/oauth2/features/protocol-endpoints.md) |
| 10.6.2 | 強制ログアウトへの対策 | 定めあり | [ログアウト](../../modules/oauth2/features/logout.md) |
| 10.7.1 | 要求ごとの同意 | 不適合 | THREAT-158。期限内の同意に含まれるスコープと、製品自身のポータルでは、同意の画面を省く。受容済み |
| 10.7.2 | 同意の画面の情報 | 定めあり | [同意](../../modules/oauth2/features/consent.md) |
| 10.7.3 | 同意の確認と取り消し | 定めあり | [管理コンソール](../../modules/frontend/features/admin-console.md) |

## V11 暗号

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 11.1.1 | 鍵の管理方針 | 定めあり | [シークレット設計](secrets.md) |
| 11.1.2 | 暗号の棚卸し | 定めあり | [暗号の棚卸し](secrets.md#暗号の棚卸し) |
| 11.2.1 | 検証された実装を使う | 定めあり | [暗号とプロトコルの処理を自作しない](README.md#暗号とプロトコルの処理を自作しない) |
| 11.2.2 | 暗号の入れ替え可能性 | 定めあり | [暗号の棚卸し](secrets.md#暗号の棚卸し) |
| 11.2.3 | 128 ビット以上の強度 | 不適合 | THREAT-157。RSA 2048 ビットの強度は約 112 ビットである。受容済み |
| 11.3.1 | 弱いモードと詰め物を使わない | 定めあり | [暗号の棚卸し](secrets.md#暗号の棚卸し) |
| 11.3.2 | 承認された暗号とモード | 定めあり | [エンベロープ暗号](../data/database.md#可逆な秘密情報のエンベロープ暗号) |
| 11.3.3 | 認証付き暗号 | 定めあり | [エンベロープ暗号](../data/database.md#可逆な秘密情報のエンベロープ暗号)、THREAT-055 |
| 11.4.1 | 承認されたハッシュ | 定めあり | [暗号の棚卸し](secrets.md#暗号の棚卸し) |
| 11.4.2 | パスワードの保存 | 定めあり | THREAT-035 |
| 11.4.3 | 署名のハッシュの長さ | 不適合 | THREAT-157。SAML の SP の要求では RSA-SHA1 の署名も検証する。受容済み |
| 11.4.4 | パスワードからの鍵の導出 | 対象外 | パスワードから暗号の鍵を導かない |
| 11.5.1 | 推測できない値は 128 ビット以上 | 不適合 | [推測されてはならない値](../../development/coding-style.md#推測されてはならない値)、THREAT-155。セッションの ID だけが 122 ビットである。受容済み |
| 11.6.1 | 鍵の生成と署名のアルゴリズム | 定めあり | [OAuth2 の標準](../../modules/oauth2/standards.md) |

## V12 通信

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 12.1.1 | TLS のバージョン | 定めあり | [エッジの TLS 終端と L7 の防御](../infrastructure/network.md#エッジの-tls-終端と-l7-の防御) |
| 12.1.2 | 暗号スイート | 定めあり | [エッジの TLS 終端と L7 の防御](../infrastructure/network.md#エッジの-tls-終端と-l7-の防御) |
| 12.1.3 | mTLS の証明書の検証 | 定めあり | [トークン](../../modules/oauth2/features/token.md) |
| 12.2.1 | 外部との通信はすべて TLS | 定めあり | [ネットワーク設計](../infrastructure/network.md) |
| 12.2.2 | 公開の証明書 | 定めあり | [ネットワーク設計](../infrastructure/network.md) |
| 12.3.1 | すべての接続の暗号化 | 不適合 | THREAT-156。TLS を終端した内側の通信は平文である。受容済み |
| 12.3.2 | クライアントの証明書の検証 | 定めあり | [外向きの接続に共通する条件](../../development/coding-style.md#外向きの接続に共通する条件) |
| 12.3.3 | 内部の HTTP の暗号化 | 不適合 | THREAT-156。ゲートウェイと API の間は平文である。受容済み |
| 12.3.4 | 内部の証明書の限定 | 定めあり | [内側の通信](../infrastructure/network.md#内側の通信) |

## V13 構成

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 13.1.1 | 通信先の文書化 | 定めあり | [接続先の一覧](../infrastructure/network.md#接続先の一覧) |
| 13.2.1 | 部品の間の認証 | 不適合 | THREAT-156。PostgreSQL、OpenBao、Vault へは期限の長い資格情報で接続する。受容済み |
| 13.2.2 | 部品の最小権限 | 定めあり | [内側の通信](../infrastructure/network.md#内側の通信)、[プラットフォーム設計](../infrastructure/platform.md) |
| 13.2.3 | デフォルトの資格情報を使わない | 定めあり | [内側の通信](../infrastructure/network.md#内側の通信) |
| 13.2.4 | 外向きの通信の許可一覧 | 定めあり | [Egress の制御](../infrastructure/network.md#egress-の制御)、[接続先の一覧](../infrastructure/network.md#接続先の一覧) |
| 13.2.5 | サーバーの通信先の許可一覧 | 定めあり | [Egress の制御](../infrastructure/network.md#egress-の制御)、[接続先の一覧](../infrastructure/network.md#接続先の一覧) |
| 13.3.1 | シークレット管理の仕組み | 定めあり | [シークレット設計](secrets.md) |
| 13.3.2 | シークレットの最小権限 | 定めあり | [プラットフォーム設計](../infrastructure/platform.md) |
| 13.4.1 | ソース管理の情報を配らない | 定めあり | [本番に含めないもの](README.md#本番に含めないもの) |
| 13.4.2 | 本番でのデバッグの無効化 | 定めあり | [本番に含めないもの](README.md#本番に含めないもの) |
| 13.4.3 | ディレクトリの一覧を見せない | 定めあり | [本番に含めないもの](README.md#本番に含めないもの) |
| 13.4.4 | TRACE を受け付けない | 定めあり | [受け付けるメソッド](../application/api-guidelines.md#受け付けるメソッド) |
| 13.4.5 | 文書と監視の入口の非公開 | 定めあり | THREAT-080 |

## V14 データ保護

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 14.1.1 | 機微なデータの分類 | 定めあり | [機微の区分と保護](../data/lifecycle.md#機微の区分と保護) |
| 14.1.2 | 分類ごとの保護の要件 | 定めあり | [機微の区分と保護](../data/lifecycle.md#機微の区分と保護) |
| 14.2.1 | URL に機微な値を載せない | 定めあり | [URL に載せない値](../application/api-guidelines.md#url-に載せない値) |
| 14.2.2 | 中間のキャッシュに残さない | 定めあり | [レスポンスの保存の禁止](../application/api-guidelines.md#レスポンスの保存の禁止)、[エッジの TLS 終端と L7 の防御](../infrastructure/network.md#エッジの-tls-終端と-l7-の防御) |
| 14.2.3 | 信頼しない相手に送らない | 定めあり | [機微の区分と保護](../data/lifecycle.md#機微の区分と保護)、[状態の置き場所](../application/frontend.md#状態の置き場所) |
| 14.2.4 | 定めた保護の実装 | 定めあり | [機微の区分と保護](../data/lifecycle.md#機微の区分と保護) |
| 14.3.1 | 終了後にブラウザーの保存を消す | 定めあり | [状態の置き場所](../application/frontend.md#状態の置き場所) |
| 14.3.2 | Cache-Control: no-store | 定めあり | [レスポンスの保存の禁止](../application/api-guidelines.md#レスポンスの保存の禁止) |
| 14.3.3 | ブラウザーの保存に機微な値を置かない | 定めあり | [状態の置き場所](../application/frontend.md#状態の置き場所) |

## V15 安全な実装と設計

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 15.1.1 | 脆弱な依存を直す期限の文書化 | 定めあり | [直すまでの期限](../../../SECURITY.md#直すまでの期限) |
| 15.1.2 | 依存の一覧（SBOM） | 定めあり | [検知と真正性](../../../SECURITY.md#検知と真正性は別の面です) |
| 15.1.3 | 重い機能の文書化 | 定めあり | [スケーリング・負荷設計](../performance/scaling.md) |
| 15.2.1 | 期限を超えた依存がない | 定めあり | [本番に含めないもの](README.md#本番に含めないもの)、[脆弱性の報告](../../../SECURITY.md) |
| 15.2.2 | 重い機能への防御 | 定めあり | [スケーリング・負荷設計](../performance/scaling.md) |
| 15.2.3 | 本番に不要な機能を含めない | 定めあり | [本番に含めないもの](README.md#本番に含めないもの) |
| 15.3.1 | 必要な項目だけを返す | 定めあり | [受け付ける項目と返す項目](../application/api-guidelines.md#受け付ける項目と返す項目) |
| 15.3.2 | 外向きの呼び出しは転送を追わない | 定めあり | [外向きの接続に共通する条件](../../development/coding-style.md#外向きの接続に共通する条件)、[起動時設定](../../modules/system/features/startup-configuration.md) |
| 15.3.3 | マスアサインメント | 定めあり | [受け付ける項目と返す項目](../application/api-guidelines.md#受け付ける項目と返す項目) |
| 15.3.4 | 送信元の IP アドレスの扱い | 定めあり | THREAT-100 |
| 15.3.5 | 型の確認と厳密な比較 | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て)、[外部入力の扱い](../../development/coding-style.md#外部入力の扱い) |
| 15.3.6 | プロトタイプ汚染 | 定めあり | [値の復号と組み立て](../../development/coding-style.md#値の復号と組み立て) |
| 15.3.7 | パラメーター汚染 | 定めあり | [引数の読み取り元](../application/api-guidelines.md#引数の読み取り元) |

## V16 ログとエラー処理

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 16.1.1 | ログの一覧の文書化 | 定めあり | [ログ設計](../observability/logging.md)、[監査](../../modules/audit/README.md) |
| 16.2.1 | ログの必須の情報 | 定めあり | [出力と共通フィールド](../observability/logging.md#出力と共通フィールド) |
| 16.2.2 | 時刻の同期と UTC | 定めあり | [出力と共通フィールド](../observability/logging.md#出力と共通フィールド) |
| 16.2.3 | 定めた出力先だけに書く | 定めあり | [ログ設計](../observability/logging.md) |
| 16.2.4 | 機械が読める共通の形式 | 定めあり | [ログ設計](../observability/logging.md) |
| 16.2.5 | 保護の水準に応じた記録 | 定めあり | [機微の区分と保護](../data/lifecycle.md#機微の区分と保護)、[ログ設計](../observability/logging.md#秘密情報個人情報保存容量) |
| 16.3.1 | 認証の成否の記録 | 定めあり | [サインインのセキュリティ上の考慮](../../modules/authentication/features/sign-in.md#セキュリティ上の考慮) |
| 16.3.2 | 認可の失敗の記録 | 定めあり | [ログレベルと記録する事象](../observability/logging.md#ログレベルと記録する事象) |
| 16.3.3 | 防御の回避の試みの記録 | 定めあり | [ログレベルと記録する事象](../observability/logging.md#ログレベルと記録する事象) |
| 16.3.4 | 想定外のエラーの記録 | 定めあり | [ログ設計](../observability/logging.md) |
| 16.4.1 | ログへの注入の防止 | 定めあり | THREAT-010 |
| 16.4.2 | ログの保護 | 定めあり | [保持と閲覧権限](../observability/logging.md#保持と閲覧権限) |
| 16.4.3 | 別の系への転送 | 定めあり | [保持と閲覧権限](../observability/logging.md#保持と閲覧権限)、[収集経路](../observability/logging.md#収集経路) |
| 16.5.1 | 内部の情報を返さない | 定めあり | [エラーレスポンス](../application/api-guidelines.md#エラーレスポンス) |
| 16.5.2 | 外部の障害で安全を保つ | 定めあり | [その他の境界の規則](authorization.md#その他の境界の規則)、[可用性設計](../reliability/availability.md) |
| 16.5.3 | 失敗を許可にしない | 定めあり | THREAT-031 |

## V17 WebRTC

| 番号 | 項目 | 判定 | 根拠 |
| --- | --- | --- | --- |
| 17.1.1 | TURN | 対象外 | WebRTC を使わない |
| 17.2.1 | DTLS の鍵 | 対象外 | WebRTC を使わない |
| 17.2.2 | DTLS の暗号スイート | 対象外 | WebRTC を使わない |
| 17.2.3 | SRTP の認証 | 対象外 | WebRTC を使わない |
| 17.2.4 | 壊れた SRTP | 対象外 | WebRTC を使わない |
| 17.3.1 | シグナリングの過負荷 | 対象外 | WebRTC を使わない |
| 17.3.2 | 壊れたシグナリング | 対象外 | WebRTC を使わない |
