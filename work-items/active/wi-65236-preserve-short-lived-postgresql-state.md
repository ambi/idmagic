---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-12-05
priority: p1
group: spec-conformance
change_kind: bugfix
affected_spec:
  - { path: docs/modules/authentication/features/webauthn.md, requirement: REQ-AUTHENTICATION-040 }
  - { path: docs/modules/authentication/features/sign-in.md, requirement: REQ-AUTHENTICATION-007 }
  - { path: docs/modules/authentication/features/password.md, requirement: REQ-AUTHENTICATION-008 }
  - { path: docs/modules/oauth2/features/authorization.md, requirement: REQ-OAUTH2-005 }
  - { path: docs/modules/oauth2/features/authorization.md, requirement: REQ-OAUTH2-009 }
  - { path: docs/modules/oauth2/features/authorization.md, requirement: REQ-OAUTH2-015 }
  - { path: docs/modules/oauth2/features/device.md, requirement: REQ-OAUTH2-027 }
  - { path: docs/modules/oauth2/features/approval.md, requirement: REQ-OAUTH2-041 }
  - { path: docs/modules/oauth2/features/client.md, requirement: REQ-OAUTH2-089 }
  - { path: docs/modules/oauth2/features/token.md, requirement: REQ-OAUTH2-069 }
  - { path: docs/modules/oauth2/features/resource-access.md, requirement: REQ-OAUTH2-079 }
  - { path: docs/modules/oauth2/features/resource-access.md, requirement: REQ-OAUTH2-093 }
  - { path: docs/modules/saml/features/sso.md, requirement: REQ-SAML-006 }
depends_on: []
---

# PostgreSQL の保守をまたいで期限内の認証状態と拒否判定を保つ

## 動機

[データベース設計](../../docs/design/data/database.md#テーブル種別の選択)は、利用者が操作をやり直せることを `UNLOGGED` の採用条件にしている。
Google Cloud プロファイルが想定する Cloud SQL for PostgreSQL では、通常の計画メンテナンスでも `UNLOGGED` テーブルが空になる。
DB に再接続できても、発行済みのチャレンジ、認可コード、承認状態が失われていれば、期限内の操作を継続できない。
再送防止の記録や流量制限のカウンタの消失は、拒否すべき要求を受け付ける方向にも働く。
[Google Cloud のメンテナンス仕様](https://docs.cloud.google.com/sql/docs/postgres/maintenance#maintenance_impact) · [Google Cloud プロファイル](../../docs/design/infrastructure/platform.md#google-cloud)

## 対象範囲

- [宣言的スキーマ](../../infra/schema/postgres.sql)の現行 `UNLOGGED` 10 テーブルを `LOGGED` にする。
  - 認証や認可を継続する状態は `webauthn_sessions`、`oauth2_authorization_requests`、`oauth2_authorization_codes`、`oauth2_par_requests`、`oauth2_device_codes`、`oauth2_approval_requests`、`oauth2_token_exchange_grants` にある。
  - 要求の受理または拒否を判断する記録は `oauth2_replay_jtis`、`saml_authnrequest_replays`、`endpoint_rate_limit_counters` にある。
- テーブル種別の選択基準と一覧を更新する。既存環境では、有効な行を保持したままログ記録を有効にする。

## 対象外

- Valkey などの別ストアの導入と、アプリケーションの保存先の変更。
- 混合負荷の計測と本番キャパシティの確定。計測のシナリオと手順は [wi-282](wi-282-staging-load-testing-and-capacity-validation.md) が扱う。
- 非同期のリージョン間切り替えで失われる確定済みの変更の範囲。復旧目標は[リカバリ設計](../../docs/design/reliability/recovery.md)が扱う。

## 設計

`UNLOGGED` を、空になっても進行中の操作や許可・拒否の判定に影響せず、必要なら元のデータから再生成できるキャッシュに限る。
対象の 10 テーブルは、いずれもアプリケーションが更新する時限付きの状態を保持するため、PostgreSQL の通常の `LOGGED` テーブルを使う。
期限、掃除、ロック、消費の規則は既存の処理に従う。
既存 DB では `ALTER TABLE … SET LOGGED` で行を保持する。
PostgreSQL 18 はこの変更に排他ロックを取り、テーブルを書き換えるため、適用前に所要時間と追加のディスク使用量を確認する。
[PostgreSQL 18 の ALTER TABLE](https://www.postgresql.org/docs/18/sql-altertable.html) · [PostgreSQL 18 の永続性変更の実装](https://github.com/postgres/postgres/blob/REL_18_STABLE/src/backend/commands/tablecmds.c)

### PostgreSQL の書き込み負荷

[ピーク時のリクエスト率](../../docs/design/performance/capacity.md#ピーク時のリクエスト率)を現在の流量制限経路に当てはめると、`/token` 5,000、`/authorize` 1,000、`/par` 1,000、ログイン 600、デバイス認可 200、リソースアクセス評価 2,000 rps で、カウンタの更新は毎秒約 9,800 件になる。
各要求がカウンタ更新まで到達する場合の計算であり、その他の流量制限対象、認可状態や再送防止の書き込み、期限切れデータの削除は別に加わる。
現在の処理は流量制限の判定一回につき一つのトランザクションを使い、上限を超えた要求でもカウンタを更新する。
同じテナント、ポリシー、キーに対する更新は行ロックで直列化される。
[カウンタの PostgreSQL 実装](../../backend/shared/ratelimit/db_postgres/rate_limiter.go)

カウンタの一回のトランザクションが追加する WAL を仮に 0.5 または 2 KiB と置くと、それぞれ毎秒約 4.8 または 19 MiB になる。
この二点は WAL の単価を変えた計算例であり、実際の量は混合負荷で測る。
実際の WAL 量は行や索引の更新、チェックポイント後のページ全体の記録で変わる。
PostgreSQL は複数のコミットをまとめて WAL を同期できるが、同じカウンタの行ロックは残る。
たとえば行ロックを取得してからコミットまで 1 ms かかると仮定すると、一つのキーに対する更新は毎秒約 1,000 件が上限になる。
キーごとの到達率とロック保持時間で決まるため、ストレージ帯域に余裕があっても集中時には待ちが増える。
したがって、WAL の帯域に加え、コミット待ち、同じキーへの集中、DB の CPU と I/O、autovacuum と掃除による負荷が [SLO とキャパシティ目標](../../docs/requirements/quality.md#サービス目標)を左右する。
書き込みの往復削減と DB のサイジングに改善の余地があるため、PostgreSQL を第一候補とする。
現行の費用試算にある 2～4 vCPU、SSD 100 GB で十分かは、読み取りとほかの書き込みを含む混合負荷で判断する。
[PostgreSQL 18 の WAL 設定](https://www.postgresql.org/docs/18/wal-configuration.html) · [Google Cloud の構成と費用試算](../../docs/design/infrastructure/platform.md)

### 流量制限のカウンタを `UNLOGGED` に残す条件

カウンタが空になると、復旧後の最初の要求から、失われたキーごとに新しい時間枠と上限を適用する。
すでに上限に達して `429` を返していたキーも、元の時間枠が終わる前に上限一枠分の要求を再び通し得る。
パスワードリセットには時間枠内で上限に達した要求を拒否する要件があるため、現行の共有カウンタ `endpoint_rate_limit_counters` は `LOGGED` にする。
別途 `LOGGED` で保持している `login_throttle_counters` は、パスワードの失敗回数によるログイン制限を扱う。
[パスワードリセットの要件](../../docs/modules/authentication/features/password.md#req-authentication-008-パスワードリセットの要求は識別子と-ip-の組で流量制限される) · [ログイン制限の要件](../../docs/modules/authentication/features/sign-in.md)

`UNLOGGED` の行の変更は WAL に記録されず、物理レプリケーションにも論理レプリケーションにも載らない。
計画作業の前に別のストアへコピーする方法では、コピー以降の更新と予定外の切り替えが残る。
消失を許容できる負荷抑制用のカウンタを将来設ける場合は、利用者への制限を保証するカウンタと分け、復旧後に新しい枠を与える挙動を仕様として決める。
[PostgreSQL 18 の CREATE TABLE](https://www.postgresql.org/docs/18/sql-createtable.html) · [PostgreSQL 18 の CREATE PUBLICATION](https://www.postgresql.org/docs/18/sql-createpublication.html)

### 性能目標を下回った場合の選択肢

| 案 | 採否と判断の根拠 |
| --- | --- |
| PostgreSQL の書き込み経路と構成を調整する | 先に検討する。同じ固定窓の加算と期限の規則を保つ一文のアトミックな UPSERT で往復とロック保持時間を減らす。キーが分散していて CPU や I/O が飽和する場合は DB のサイジングを見直す。期限切れの掃除や autovacuum は測定結果に応じて調整する。 |
| Valkey などに負荷を分離する | PostgreSQL 内の対策を施しても目標を満たせず、切り出せる経路が測定で特定できた場合の候補とする。Valkey の標準のレプリケーションは非同期で、`WAIT` や `WAITAOF` を使っても構成次第で切り替え時に確認済みの書き込みを失い得る。永続化と切り替え時の保証、期限前の追い出しの防止、ストアに到達できないときの拒否、PostgreSQL とまたがる更新の整合性を、移す状態ごとに確認する。 [Valkey のレプリケーション](https://valkey.io/topics/replication/) |

### 既存製品との比較

- Keycloak は、単一クラスターでは進行中の認証を分散メモリに保持し、独立した複数クラスターを使う v2 構成では同期複製する DB に保持する。IdMagic も、切り替えをまたいで参照が必要な状態は共有 DB に保存する。[Keycloak の高可用性構成](https://www.keycloak.org/high-availability/introduction)
- Ory Hydra はログインと同意の進行中の状態を SQL テーブルに保存し、期限切れの掃除が全表走査になった箇所を部分索引で改善した。IdMagic でも掃除の費用を測り、負荷が集中する箇所を特定してから PostgreSQL 内の対策を選ぶ。[Ory Hydra のリリースノート](https://changelog.ory.com/announcements/ory-network-ory-hydra-ory-kratos-ory-keto-ory-oathkeeper-ory-polis-v26-4-4-released)

外部資料の参照範囲は、リンク先の公式文書とリリースノートの該当節の本文、および PostgreSQL 18 の該当する実装である。
調査日は 2026-12-05。

## 計画

1. データベース設計のテーブル種別の基準と一覧を更新する。
2. 現行スキーマを適用して有効な行を入れた DB で、変更後の宣言に対する `psqldef` のプレビューを確認する。
   差分が既存の行を保つ `SET LOGGED` として出力されるなら既存のスキーマ適用を使う。
   その差分を生成できない場合は、スキーマ適用前に冪等な一回限りの変換 SQL を実行する。
3. 宣言から `UNLOGGED` を外し、スキーマリファレンスを再生成する。
   テーブルの書き換えで必要な空き容量とロック時間を見て、既存環境への適用順序と作業時間帯を決める。
4. 既存環境からの変換と復旧時の保持を確認する。
   混合負荷での性能判断に使う観測項目を [wi-282](wi-282-staging-load-testing-and-capacity-validation.md) に引き継ぐ。

## タスク

- [ ] T001 [Spec] テーブル種別の基準と対象テーブルの記述を更新する。
- [ ] T002 [Acceptance] 変換前のスキーマに対して、確定した期限内の状態が PostgreSQL のクラッシュ復旧で失われることを確かめる。
- [ ] T003 [App] テーブルを `LOGGED` に変更し、既存環境の適用経路と生成物を整える。
- [ ] T004 [Verify] 既存データの保持、復旧後の判定、スキーマの収束を確認する。

## 検証

- `mise run check-schema` を使い、新規環境での宣言の収束と `schema.json` の一致を確認する。既存環境のプレビューと適用も試し、10 テーブルの `pg_class.relpersistence` が `p` になり、有効な行が保持され、再適用の差分が空になることを確認する。
- 既存の PostgreSQL を使う試験基盤で、確定後のクラッシュ復旧を挟む試験を用意する。期限内の WebAuthn または認可コードの継続、処理済みの SAML AuthnRequest の再送拒否、上限に達した流量制限の維持を操作の入口から確認する。
- wi-282 の混合負荷では `pg_stat_wal`、`pg_stat_statements`、`pg_stat_io`、ロック待ち、期限切れ行の残りと API の p99 を収集する。同じキーに集中する負荷とキーが分散する負荷を測り、上限超過の要求を成功処理の件数から除いてキャパシティ目標と照合する。[PostgreSQL 18 の統計](https://www.postgresql.org/docs/18/monitoring-stats.html)
- 完了前に `mise run verify-changed`、`mise run check-work-items`、`mise run check-links` を実行する。

## リスク

変換中の排他ロックは対象テーブルへの読み書きを待たせる。
行が入った環境でテーブルごとのロック時間、書き換え用の空き容量と一時的な WAL 増加を見積もり、作業時間帯と利用者への告知に反映する。
変換後も非同期レプリカへの切り替えで引き継げる範囲は、実際に複製された WAL までである。
