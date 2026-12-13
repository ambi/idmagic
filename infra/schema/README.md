# PostgreSQL スキーマの作業手順

`postgres.sql` は PostgreSQL アダプターの現在状態を宣言するスキーマである。sqldef ツール群の PostgreSQL 用コマンドである `psqldef` で適用する。

## psqldef のインストール

macOS の場合:

```bash
brew install sqldef/sqldef/psqldef
```

Linux では、sqldef のリリースページからビルド済みの `psqldef` バイナリをダウンロードするか、配備ジョブで sqldef の Docker イメージを使う。
CI/CD ジョブでは無指定の最新バージョンを使わず、バージョンを固定する。
`psqldef` のバージョンは [`mise.toml`](../../mise.toml) と[開発用 Compose](../docker/docker-compose.dev.yaml)で固定する。
CI の結果は `mise install` で導入したツールで再現し、Compose の結果を再現するときは `schema` サービスのイメージと同じバージョンを使う。

インストールしたコマンドを確認する:

```bash
psqldef --version
```

## 接続変数

ローカル開発用 Compose に相当する接続設定は次のとおり:

```bash
export PGHOST=localhost
export PGPORT=5432
export PGUSER=idmagic
export PGPASSWORD=idmagic
export PGDATABASE=idmagic
```

`psqldef` は `psql` 形式の接続オプションを使う。本番の配備ジョブでは、この手順を実行する前に `DATABASE_URL` シークレットを `PGHOST`、`PGPORT`、`PGUSER`、`PGPASSWORD`、`PGDATABASE` へ対応付ける。

## 変更手順

1. `infra/schema/postgres.sql` を望ましい現在のスキーマへ編集する。
2. 変更にデータ移動が必要な場合は、バックフィルまたは値変換のための SQL を `data-migrations/` に追加する。宣言的スキーマファイルにデータ移動を隠さない。
3. 適用せずに予定される DDL を生成する:

```bash
psqldef -U "$PGUSER" -h "$PGHOST" -p "$PGPORT" "$PGDATABASE" \
  --dry-run < infra/schema/postgres.sql \
  | tee /tmp/idmagic-schema-plan.sql
```

4. `/tmp/idmagic-schema-plan.sql` をレビューする。
   - 出力が空なら、データベースはすでに現在のスキーマと一致している。
   - `DROP` 操作には人による明示的なレビューが必要であり、自動化ではデフォルトで有効にしない。
   - 長時間ロックする操作、型の変更、データのあるテーブルへの `NOT NULL` 追加には、別の展開計画が必要である。
5. レビュー済みのスキーマ変更を適用する:

```bash
psqldef -U "$PGUSER" -h "$PGHOST" -p "$PGPORT" "$PGDATABASE" \
  --apply < infra/schema/postgres.sql
```

6. もう一度プレビューを実行する。出力が空になることを期待する:

```bash
psqldef -U "$PGUSER" -h "$PGHOST" -p "$PGPORT" "$PGDATABASE" \
  --dry-run < infra/schema/postgres.sql
```

7. 生成した計画と、最後のプレビューが空だったことをPull Request の説明またはリリース証跡に残す。
8. 文書サイトのスキーマリファレンスの元になる `schema.json` を作り直し、`postgres.sql` と同じ変更に含める:

```bash
mise run generate-schema-reference
```

`schema.json` は、`postgres.sql` を `psqldef` で適用した空の組込み PostgreSQL から、`mise.toml` が固定した版の tbls で抽出する。
手で編集しない。
構築環境に依存する値と、カラムの `NULL` 許容と重複する `NOT NULL` 制約を除き、配列を名前順に並べてあるので、macOS と Linux で同じ内容になる。

## 自動所属からのロール付与を制限するデータ移行

既存環境へ業務ロールの委任を導入するときは、スキーマを適用した後、新しい API と worker を起動する前に [上流管理 Group のバックフィル](data-migrations/2026-10-26-mark-upstream-managed-groups.sql) を適用する。
SCIM 対応表にある Group だけを上流管理として記録し、既存の所属と設定ロールを保持する。
承認は自動作成しないため、自動所属の業務ロールは管理者が明示承認するまで無効になる。
旧バージョンへ戻すと読み取り時の制限が失われるので、先に対象 Group のロールを除き、必要に応じて上流同期も止める。
このデータ移行は再実行できる。

## ログアウトの戻り先を分けるデータ移行

`oauth2_clients.post_logout_redirect_uris` を追加するときは、スキーマを適用した後、新しい API を起動する前に[ログアウトの戻り先の複製](data-migrations/2026-12-02-copy-post-logout-redirect-uris.sql)を適用する。
旧版はログアウトの戻り先を `redirect_uris` と照合していたので、列が NULL の既存クライアントにだけ、その値を一度複製する。
新しい版は常に配列を書くため、再実行しても新しく登録したクライアントの戻り先は広がらない。
適用前に新しい API を起動すると、未移行のクライアントはログアウト後に戻れず、`/end_session` が `invalid_request` を返す。
旧版へ戻すと `redirect_uris` との照合に戻るだけなので、移行を戻す手順は要らない。

## 使用中のロールを定義として取り込むデータ移行

`role_definitions` を追加するときは、スキーマを適用した後、新しい API と worker を起動する前に[使用中のロールの取り込み](data-migrations/2026-12-09-register-used-role-definitions.sql)を適用する。
新しい版は定義のないロールの割り当てを拒否するので、既存の User と Group が持つロールを、テナントごとに説明のない定義として先に登録する。
組み込みの `admin` と `system_admin` と、削除済みの User のロールは取り込まない。
取り込む値には名前の規則と件数の上限を当てないので、規則に合わない既存の名前もそのまま定義になる。
適用前に新しい API を起動すると、既存のロールを保ったままの保存は通るが、そのロールを別の User や Group へ新しく割り当てられない。
このデータ移行は再実行でき、既存の定義も管理者が書いた説明も変えない。
旧版は `role_definitions` を読まないので、旧版へ戻すときに移行を戻す手順は要らない。

## Entra の連携を Microsoft 365 のアプリへ移すデータ移行

`wsfed_relying_parties` の主キーに `entra_application_key` を加えるときは、旧版の API を止め、スキーマを適用する前に[Entra の連携のアプリへの移行](data-migrations/2026-12-05-entra-federation-owned-by-microsoft-365-application.sql)を適用する。
新しいスキーマは、Entra の連携に Microsoft 365 のアプリと Entra のテナント ID を求めるためである。
アプリのない Entra の連携には、割り当てのない Microsoft 365 のアプリを作るので、管理者が割り当てるまでそのアプリからのサインインは拒否される。
どのドメインの組も Entra のテナント ID を持たない連携があれば、移行は何も変えずに止まり、該当するテナントを表示する。
その連携の `entra_profile.domains[*].entra_tenant_id` に管理者が確かめた値を書いてから再実行する。
移行の後、Entra に登録するエンドポイントはアプリごとの URI に変わるので、管理コンソールが示すコマンドでドメインごとに Graph の構成を更新する。
このデータ移行は再実行でき、作ったアプリと写した値は旧版も読めるので、旧版へ戻すときに移行を戻す手順は要らない。
ただし、同じテナントに二つ目の Microsoft 365 のアプリを作った後は、旧版の主キー `(tenant_id, wtrealm)` に戻せない。

## Docker を使ったローカル開発

開発用 Compose ファイルには、1 回だけ実行する `schema` サービスがある:

```bash
mise run dev-compose
```

`schema` は PostgreSQL を待ち、`psqldef --apply --file /schema/postgres.sql` を実行して終了する。その後に `api` が起動する。適用処理は冪等であり、データベースが `postgres.sql` と一致した後に Compose を再実行しても、追加の DDL は生成されない。

スキーマだけを変更し、スタックがすでに動いている場合は、スタック全体を作り直さずに適用する:

```bash
mise run schema-compose
```

適用前に開発用データベースを確認するには、`psqldef` をインストールしたホストからプレビューを実行する:

```bash
psqldef -U idmagic -h localhost -p 5432 idmagic \
  --dry-run < infra/schema/postgres.sql
```

## CI での収束検査

CI はプッシュとプルリクエストのたびに `mise run check-schema` を実行する。破棄可能な空の PostgreSQL データベース (開発スタックではなく、`idmagic-dev-infra --empty` が空いているポートで起動する組込み PostgreSQL) へ、`mise.toml` が固定したバージョンの `psqldef` で `postgres.sql` を適用し、「適用 → プレビュー (何もしないこと) → 再適用 → プレビュー (引き続き何もしないこと)」の順で収束を検証する。これは [psqldef の性質から来る規則](../../docs/design/data/schema-management.md#psqldef-の性質から来る規則)が挙げる不具合に対する、恒久的かつ機械検査可能な防御である。特に、対応する `ADD` を伴わない暗黙の `DROP CONSTRAINT` (下の Rules を参照) は、1 回のプレビューを人が確認するだけでは見落としやすい。Go の DB テストは `postgres.sql` を PostgreSQL へ直接流すため、`psqldef` だけが読めない DDL はこの検査でしか見つからない。続けて、収束を確かめた同じデータベースから `schema.json` を作り直し、コミットしたものと違えば失敗する。ローカルでも Docker なしで次のコマンドで実行する:

```bash
mise run check-schema
```

## 本番環境への配備

アプリケーションは起動時にスキーマ変更を適用しない。本番では、新しいアプリケーションバージョンを起動する前に、明示的な配備手順として適用する。

空のデータベースへの初回配備:

```bash
psqldef -U "$PGUSER" -h "$PGHOST" -p "$PGPORT" "$PGDATABASE" \
  --dry-run < infra/schema/postgres.sql
psqldef -U "$PGUSER" -h "$PGHOST" -p "$PGPORT" "$PGDATABASE" \
  --apply < infra/schema/postgres.sql
psqldef -U "$PGUSER" -h "$PGHOST" -p "$PGPORT" "$PGDATABASE" \
  --check < infra/schema/postgres.sql
```

2 回目以降の配備も同じ順序を使う。`--dry-run` は、既存のデータベースを新しい望ましいスキーマへ移行するために必要な DDL を示す。レビュー後に `--apply` で適用し、新しいアプリケーションバージョンを昇格する前に、`--check` が保留中の DDL なしを返さなければならない。

プレビューに破壊的な変更や長時間ロックする変更が含まれる場合は停止し、別の展開計画を作成する。そのリリースについて明示的な承認を得ずに、自動化された本番ジョブへ `--enable-drop` を追加してはならない。

## 空のデータベースの初期化

新しい PostgreSQL データベースには、同じ `--apply` コマンドで `postgres.sql` を直接適用する。参照データはこのファイルに含めない。デフォルトテナントなどの必須のレコードは、アプリケーションが起動時に収束させる。

## 規則

何を `postgres.sql` に置くか、構造の変更をどう段階に分けるか、`psqldef` の性質から来る規則（制約の命名、`CHECK` の値の順序、`--enable-drop` の扱いなど）とその理由は、[スキーマ管理](../../docs/design/data/schema-management.md)が定める。
ここでは手順に直接かかわる規則だけを置く。

- データ移行、バックフィル、改名は `data-migrations/` に `YYYY-MM-DD-<変更内容>.sql` として置き、スキーマ適用の前後どちらで実行するかと、後退できるかをファイル冒頭に書く。
- `postgres.sql` にコメントを書かない。説明の置き場所と理由は[スキーマ管理](../../docs/design/data/schema-management.md#psqldef-の性質から来る規則)が定め、`mise run check-schema-tables` がコメントを拒否する。
- テーブルを追加、削除するとき、テーブル種別（`LOGGED` / `UNLOGGED`）や `tenant_id` カラムの区分を変えるときは、`docs/design/data/database.md` の ER 図とテーブル一覧を同じ変更で更新する。`mise run check-schema-tables` が食い違いを検出する。
- 次の規約は設計ではなく SQL の書き方に関するため、このファイルで維持する。これを超える内容は `docs/design/data/database.md` を参照する:
  - テーブル自身の識別子は `id` とする。別のテーブルから `User` を参照するカラムは `user_id` とし、所有者の参照は `owner_user_id` とする。
  - すべてのテーブルが `created_at` を持つ。作成後にレコードを更新できるテーブルは `updated_at` も持つが、挿入専用または削除専用のレコードは持たない。Domain のタイムスタンプ (`issued_at`、`granted_at`、`occurred_at`、`expires_at`、`revoked_at`、`first_seen`、`last_seen`) はそれぞれの意味を維持し、`created_at` の代わりにはしない。
  - 秒精度への丸めは外部プロトコル境界 (SCIM、SAML、WS-Fed の書式化) でのみ行い、スキーマでは行わない。
  - Go では UUID カラムを文字列として保持し、`base.go` が UUID の OID にテキストコーデックを登録する。
  - 外部キーではない `tenant_id` カラム (`audit_events`、`authentication_event_buckets`) は `TEXT` のままとし、UUID を文字列で保持する。`audit_events` はテナントなしを表す番兵値 `''` も保持する。
  - `users.lifecycle` は JSONB 正規化の候補として印を付けている。

## WAG の発行ポリシーに ID を与えるデータ移行

新しい API を起動する前に、[発行ポリシーへの ID の付与](data-migrations/2026-12-13-assign-wag-policy-ids.sql)を適用する。
新しい版は ID のない発行ポリシーを持つ登録を不正とみなすので、ID のないポリシーにだけ UUID を一度与える。
ID を持つポリシーと並び、発行元の設定版は変えないので、再実行しても既存の操作割当は変わらない。
適用前に新しい API を起動すると、未移行の発行元は更新できず、その発行元からの WAG の交換は失敗する。
旧版へ戻しても旧版は ID を読み捨てるだけなので、移行を戻す手順は要らない。
