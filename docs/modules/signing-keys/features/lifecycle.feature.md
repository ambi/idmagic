# Feature: 署名鍵のライフサイクルの例

## Rule: REQ-SIGNINGKEYS-016 鍵は、それを使う主体と同時に作り、最初の署名より前から公開する

### Example: EX-SIGNINGKEYS-016-01 起動直後に取得した JWKS で最初の ID トークンを検証する

- Given IdP が起動し、default テナントはまだ何にも署名していない
- When RP が default テナントの JWKS を取得して保持する
- And RP が認可コードフローで RS256 の ID トークンと PS256 のアクセストークンを受け取る
- Then 保持した JWKS の公開鍵で、ID トークンとアクセストークンの署名を検証できる

## Rule: REQ-SIGNINGKEYS-001 署名鍵をローテーションしても以前の kid は JWKS に残る

### Example: EX-SIGNINGKEYS-001-01 通常経路

- Given `admin` ロールを持つ "operator" が認証済みである
- And 現在の署名鍵は `kid` "kid-old" を持つ
- When "operator" が管理画面で現在の署名鍵をローテーションする
- Then ローテーションによって `kid` "kid-new" が新しい有効鍵になる
- When クライアントが JWKS を取得する
- Then レスポンスに `kid` "kid-old" と "kid-new" の両方が含まれる

## Rule: REQ-SIGNINGKEYS-002 猶予期間終了後の署名鍵は JWKS から除去してアーカイブする

### Example: EX-SIGNINGKEYS-002-01 通常経路

- Given `kid` "kid-old" の `Verifying` 鍵は `expires_at` を経過している
- When スケジューラーがアーカイブ処理を実行する
- When クライアントが JWKS を取得する
- Then レスポンスに `kid` "kid-old" は含まれない
- Then SigningKeyArchived イベントに `kid`、`retiredAt`、`expiresAt`、`disposedAt` が記録される

## Rule: REQ-SIGNINGKEYS-003 ライフサイクルのバッチは周期を過ぎた鍵の集合だけを回し、不正な設定では起動しない

### Example: EX-SIGNINGKEYS-003-01 通常経路

- Given `grace_days` が `cadence_days` 以上である
- When `system_admin` が `idmagic-batch signing-key-lifecycle` を起動する
- Then 設定エラーで終了し、鍵を回転しない

### Example: EX-SIGNINGKEYS-003-02 XML 鍵は周期を過ぎても準備までに留まる

- Given テナント "tenant-a" の `XmlFederationSigning` の `default` のスコープと SAML 専用プロファイル "profile-x" のスコープに、作成から `cadence_days` を過ぎた有効な鍵がある
- And テナント "tenant-b" は XML 鍵を持たない
- When `system_admin` が `idmagic-batch signing-key-lifecycle` を起動する
- Then 両方のスコープに `Prepared` の鍵が一つずつでき、メタデータに公開される
- Then 両方のスコープの有効な署名鍵は変わらない
- Then "tenant-b" に XML 鍵はできない
- When `system_admin` がもう一度バッチを起動する
- Then 鍵と `SigningKeyPrepared` は増えない

## Rule: REQ-SIGNINGKEYS-010 有効でない署名鍵の無効化は、鍵素材を保持して公開から除き、イベントを残す

### Example: EX-SIGNINGKEYS-010-01 通常経路

- Given 現在の署名鍵 K2 と、回転後に JWKS へ残る検証用鍵 K1 がある
- When 管理者が K1 を無効化する
- Then K1 は JWKS から除去される
- Then K2 は現在の署名鍵のまま残る

### Example: EX-SIGNINGKEYS-010-02 管理者が現在の署名鍵 K2 を無効化しようとする

- Given 現在の署名鍵 K2 と、回転後に JWKS へ残る検証用鍵 K1 がある
- When 管理者が K1 を無効化する
- But 管理者が現在の署名鍵 K2 を無効化しようとする
- Then エラー "InvalidRequestError"

## Rule: REQ-SIGNINGKEYS-011 署名鍵の回転と無効化は自テナントの管理者だけが要求できる

### Example: EX-SIGNINGKEYS-011-01 通常経路

- Given テナント "tenant-a" の現在の署名鍵は `kid` "kid-1" である
- When `admin` も `system_admin` も持たない "alice" が署名鍵の回転を要求する
- Then AccessDeniedError で拒否される
- Then 現在の署名鍵は "kid-1" のまま変わらず、SigningKeyRotated は発行されない

### Example: EX-SIGNINGKEYS-011-02 `signing-keys:read` だけを持つ API アクセストークンで回転または無効化を要求する

- Given テナント "tenant-a" の現在の署名鍵は `kid` "kid-1" である
- When `admin` も `system_admin` も持たない "alice" が署名鍵の回転を要求する
- But `signing-keys:read` だけを持つ API アクセストークンで回転または無効化を要求する
- Then 必要なスコープが `signing-keys:write` であることを示して拒否される
