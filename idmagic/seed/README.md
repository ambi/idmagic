# 環境別の seed プロファイル

seed はサーバーの起動時にはデフォルトで実行されない。次の形式で明示的にプレビューし、適用する。
`mise run seed <environment> <profile> <mode> [manifest]`

ローカルでの利便性のため、同じプロセス内で `development` プロファイルを明示的に適用するのは `mise run dev` と `mise run dev-memory` だけである。

プロファイルの望ましい状態は `idmagic/seed/manifests/*.yaml` にある。4 番目の CLI 引数または環境変数 `SEED_MANIFEST` で別のルートマニフェストを選べる。マニフェストは厳密に解釈し、ローカルの相対パスによるインクルードだけを許可する。未知のキー、重複する論理キー、循環参照、ルート外のパス、YAML のアンカー・エイリアス・マージは、書き込みが起こる前に拒否する。

| Profile | Allowed environments | Contents |
| --- | --- | --- |
| `bootstrap` | development / test / staging / production | ファーストパーティークライアントの設定。明示したマニフェストで[既定テナントの初回管理者](../../docs/modules/seeding/features/seed-run.md#req-seeding-016-初回管理者を明示的な-bootstrap-で登録する)を登録できる。本番では `SEED_FIRST_PARTY_REDIRECT_URIS` が必須である。 |
| `development` | development / test / staging | ローカルのデモ用ユーザー、グループ、プロトコル例、アプリケーション。 |
| `test` | test | `development` と同一の決定的なフィクスチャー。 |
| `performance` | development / test / staging | 決定的に生成する合成ユーザー。通常は最大 10,000 件で、超える場合は `--allow-large` フラグが必要である。 |
| `configuration` | development / test / staging / production | 運用者が書き出したテナントの Application と連携先。デフォルトのマニフェストを持たず、マニフェストと書き込み先のテナントの realm の指定が必須である。 |

## テナントの構成を別の環境へ移す

`mise run seed-export -- <realm> [output]` は、テナントの Application と連携先（OIDC クライアント、SAML SP、WS-Federation RP）を `configuration` プロファイルのマニフェストとして書き出す。
書き出しは読み取りだけで、マニフェストを出力先（省略時は標準出力）に、書き出した件数と書き出さなかった構成の一覧を標準エラーに JSON で書く。
無効の Application、Microsoft 365、デフォルト以外の IdP プロファイルを使う SP、`spiffe_jwt` と `federated_jwt` のクライアント、ファーストパーティーのクライアントは書き出さず、理由とともに一覧に載る。

クライアントシークレットは書き出さない。
`client_secret_basic` と `client_secret_post` のクライアントは、`file` プロバイダーの `clients/<client_id>` を参照する。
適用先の環境では、`SEED_SECRET_ROOT` 配下のそのパスに、適用先で使うシークレットを置く。

`mise run seed-configuration -- <environment> <realm> <manifest> [mode]` で適用先のテナントへの変更をプレビューし、モードを `apply` にして作成する。
適用は存在しない Application と連携先だけを作り、既存の値と異なる要素は上書きせず競合として止まる。
書き出し元と同じ DB の別のテナントへの適用は、ID が衝突するため拒否する。

`mise run seed development development dry_run` で変更をプレビューし、実行するときはモードを `apply` に変える。seed の出力には論理キーと件数だけを含め、パスワード、クライアントシークレット、TOTP seed、ハッシュ、個人識別情報の完全な値は含めない。

シークレットの値を YAML に直接置いてはならない。代わりに `provider`（`env` または `file`）、`locator`、`version` を使って参照する。ステージング環境と本番環境で許可するのは `file` プロバイダーだけで、ファイルの所在は `SEED_SECRET_ROOT` 配下の通常ファイルに厳しく制限する。`dry_run` モードでも参照を解決できるか検証する。

性能プロファイルを通常の検証フローに含めない。準備には `mise run seed development performance apply` で少ない件数を使い、計測時だけ `mise run seed-throughput development 10000 250` を実行する。10,000 件を超える場合は CLI フラグ `--allow-large` を指定し、100,000 を超える値は拒否する。
