# PostgreSQL のバックアップと復元のスクリプト

ここにあるスクリプトは、バックアップと災害復旧戦略のうち、`pg_dump` と論理復元の経路を実装する。手順、災害復旧のシナリオ、検証チェックリストは [`docs/runbooks/backup-restore-dr.md`](../../docs/runbooks/backup-restore-dr.md) にあり、この README はスクリプトの実行方法だけを扱う。

## 必要なもの

- `pg_dump` / `pg_restore` / `psql`（[開発用 Compose](../docker/docker-compose.dev.yaml)のサーバーと同じメジャーバージョンの PostgreSQL クライアントツール）。
- `psqldef`（インストール手順は `infra/schema/README.md` を参照）。
- Go ツールチェーン（`restore-postgres.sh` が `go run` 経由で呼び出す `idmagic-batch restore-consistency-check` 用）。

PostgreSQL クライアントは開発用の `mise` 管理には含めない。
バックアップまたは復元を実行する運用環境に、対象サーバーと同じメジャーバージョンのクライアントを用意する。

## 接続変数

すべてのスクリプトは標準の libpq 環境変数で接続する。これは `infra/schema/README.md` が `psqldef` に使うのと同じ規約である。

```bash
export PGHOST=localhost
export PGPORT=5432
export PGUSER=idmagic
export PGPASSWORD=idmagic
export PGDATABASE=idmagic
```

デフォルトの対象はない。バックアップや復元が誤ったデータベースを暗黙に対象としないよう、すべてのスクリプトがこれらの明示的な設定を要求する。

## 使用方法

```bash
# バックアップを取得する（pg_dump カスタム形式と SHA-256 チェックサム）。
mise run backup-postgres -- <output-dir>

# 空の対象データベースへバックアップを復元する。対象の取り違えを減らすため、PGDATABASE と同じデータベース名を入力する。
mise run restore-postgres -- <backup-file> <db-name>

# 使い捨ての Docker Compose プロジェクトで、バックアップ、損失の模擬、復元、整合性検査の復元試験を実行する。
mise run restore-drill
```

`restore-postgres.sh` は、テナントの行がすでにあるデータベースに対する実行を拒否する。新しく作った空のデータベースへ復元すること。最初に `psqldef` で `infra/schema/postgres.sql` を適用し、データを復元し、一時的な `UNLOGGED` / `LOGGED` テーブルを空にして、最後に `idmagic-batch restore-consistency-check` を実行する。

保持期限と期限切れの削除は、[運用者による保持期限の設定](../../docs/runbooks/backup-restore-dr.md#保持期限の設定)に従う。
復元コマンドの正常終了後も、通常利用を再開する前に[復元時の消去の確認](../../docs/runbooks/backup-restore-dr.md#復元時の消去の確認)を行う。
