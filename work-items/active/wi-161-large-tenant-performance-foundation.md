---
depends_on: []
status: pending
authors: ["tn"]
risk: high
created_at: 2026-07-10
priority: p3
group: scale-availability
change_kind: feature
affected_spec:
  - { path: docs/modules/identity-management/features/user.md, requirement: REQ-IDMANAGEMENT-005 }
  - { path: docs/modules/audit/features/event-search.md, requirement: REQ-AUDIT-004 }
---

# 大規模テナントで、管理画面の検索、件数、集計がテナントの全件を読まないようにする

## 動機

一覧のカーソルによるページング（[wi-159](../done/wi-159-admin-resource-cursor-pagination.md)）とテナントのクォータ（[wi-160](../done/wi-160-tenant-resource-quotas.md)）は完了した。
しかし、画面が必要とする検索、絞り込み、件数、ダッシュボードの集計、ロールの付与人数、割り当ての数、監査イベントの検索が、要求のたびに OLTP のテーブルを走査すると、大きなテナントでは最初の表示が遅くなる。
[キャパシティ設計](../../docs/design/performance/capacity.md#テナントと活動量の分布)は、10,000 人を超える単一のテナントに、分布とは別の性能検証が要ると書くが、その検証はまだない。

現在は未リリースで、大規模テナントの実データがないので、優先度は p3 とする。

## 対象範囲

- 大規模テナントのデータ（User、Group、Agent、Application、監査イベント）をローカルで生成する手段を用意する。
- 管理コンソールとアカウントポータルの主な画面の読み取り経路を、そのデータで測り、テナントの件数に比例して遅くなる経路を特定する。
- 特定した経路を、インデックス、件数の近似や非同期の集計、読み出しモデルで直す。件数を近似にする画面は、近似であることを画面と契約に示す。
- 主な画面の読み取りの予算（応答時間とクエリの数）を、キャパシティ設計の担当する節に書く。
- 本番の PostgreSQL に求めるロケールを決めてデプロイの文書に書き、開発とテストの組み込み PostgreSQL を同じロケールにする。
- 利用者の一覧の部分一致の検索が、日本語と 2 文字の語で索引を使えるようにするかを決める（[日本語の部分一致の検索](#日本語の部分一致の検索)）。

## 対象外

- 一覧のカーソルによるページング。完了している。残る一覧は wi-596 が扱う。
- 外部の検索エンジンの導入。PostgreSQL で足りないと分かってから扱う。
- データ層のパーティショニングとレプリカ。wi-164 が扱う。

## 設計

### 日本語の部分一致の検索

利用者の一覧の検索は、生成列 `users.search_text`（ユーザー名、氏名、メールアドレス、ID、ロールを小文字にして連結した値）への `ILIKE '%語%'` であり、pg_trgm の GIN 索引 `users_search_text_trgm_idx` で速くする。
2026-12-05 に、PostgreSQL 18.6 の組み込み PostgreSQL で次を確かめた。

| データベースの `LC_CTYPE` | 結果 |
| --- | --- |
| `C`（今の組み込み PostgreSQL の既定） | `show_trgm('山田太郎')` が空になる。日本語の語では索引を使わず、20 万行を全件走査した |
| `C.UTF-8`（builtin）、`en_US.UTF-8`（libc） | 3 文字以上の語（`%稀少姓%`）は索引を使う。2 文字の語（`%珍名%`）は全件走査になる |

どちらでも結果は正しく、遅くなるだけである。
日本語の姓と名は 2 文字が多いので、ロケールを揃えても、よく使う検索が索引を使わない。
本番に求めるロケールはデプロイの文書のどこにも書かれておらず、開発と本番で索引の効き方が変わりうる。

| 案 | 内容 | 評価 |
| --- | --- | --- |
| A. pg_trgm のまま | ロケールだけを揃え、2 文字の語はテナントの中の全件走査を受け入れる | 変更が最も小さい。大規模テナントで 2 文字の語が遅い |
| B. pg_bigm へ移る | 2 文字ずつの GIN 索引で、2 文字の語も索引を使う | Amazon RDS と Cloud SQL は提供するが、Azure Database for PostgreSQL は提供しない。マネージドサービスの選択を狭める |
| C. アプリケーションの表で 2 文字ずつの索引を持つ | User の保存と同じトランザクションで、値を 2 文字ずつに分けた行を書く | 拡張機能に頼らず、どのマネージドサービスでも動く。書き込みの量と保守の費用が増える |

ロケールは案によらず決める。
案は、大規模テナントのデータで 2 文字の語の応答時間を測ってから選ぶ。
A で予算に収まれば A を採る。

拡張機能の提供状況の出典：[Extension versions for Amazon RDS for PostgreSQL](https://docs.aws.amazon.com/AmazonRDS/latest/PostgreSQLReleaseNotes/postgresql-extensions.html)、[Cloud SQL の拡張機能](https://docs.cloud.google.com/sql/docs/postgres/extensions)、[Azure Database for PostgreSQL の拡張機能](https://learn.microsoft.com/en-us/azure/postgresql/extensions/concepts-extensions-by-engine)。一覧に pg_trgm と pg_bigm があるかだけを確かめた。調査日 2026-12-05。

## 検証

- 測定の手順と結果。[キャパシティ設計の仮定値と実測値](../../docs/design/performance/capacity.md#仮定値と実測値)が求める記録を添える。
- 直した経路の実行計画とクエリの数を固定するテスト。

## リスク

件数を近似や非同期の集計にすると、管理者が見る数が一時的に実際と違う。
クォータの判定のように正確な数が要る経路には使わない。
