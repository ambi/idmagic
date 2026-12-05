---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-12-05
priority: p3
group: retention-and-audit
depends_on: []
change_kind: feature
affected_spec:
  - { path: docs/modules/audit/features/event-search.md, requirement: REQ-AUDIT-001 }
  - { path: docs/modules/audit/features/event-search.md, requirement: REQ-AUDIT-007 }
---

# 管理者が監査イベントを時間の区切りと属性で集計し、傾向と偏りを読めるようにする

## 動機

[監査イベントの検索](../../docs/modules/audit/features/event-search.md)は、期間、種類、検索属性で絞り込んだイベントを発生時刻の降順で返すだけで、件数の推移と内訳を返さない。
管理者が「昨日からサインインの失敗が増えたか」「失敗はどの利用者、アプリケーション、接続元に偏っているか」「MFA の要求はどの手段で満たされているか」を知るには、一覧をページ送りで読むか、エクスポートして外部で集計するしかない。
[管理ダッシュボード](../../docs/modules/frontend/pages/admin-dashboard.md)は、ユーザー、アプリケーション、同意の集計とセキュリティスコアを示すが、時間の推移は示さない。

既存の `authentication_event_buckets` は、同じ鍵から続く認証失敗を 5 分の時間枠で数える内部の集計であり、攻撃の急増で監査イベントを増やさないためのものである（[データベース設計](../../docs/design/data/database.md)）。
管理者に推移を見せるためのものではない。

新しい機能領域であり、未リリースで実データもないので、優先度は p3 とする。

## 対象範囲

- 監査イベントの検索と同じ範囲（テナント管理の経路とシステムの経路）、同じ絞り込みの文法で、件数を時間の区切り（時、日）ごとに返す操作を追加する。
- 件数を検索属性の値ごとに分け、上位の値を返す操作を追加する。分けられる属性は、検索属性の登録簿が集計を許すと宣言した属性に限る。
- 管理コンソールの監査ログの画面に、件数の推移のグラフと内訳を置き、グラフの区間を選ぶと一覧の期間が絞られるようにする。
- 集計の実現方式（下の設計の候補）を、[wi-161](wi-161-large-tenant-performance-foundation.md) の大規模テナントのデータで測って決める。

## 対象外

- 監査の記録の外部への継続配送（SIEM、ログストリーミング）。[wi-61776](wi-61776-configurable-audit-retention-periods.md) の対象外と同じく、別の項目で扱う。
- 異常の自動検知と通知。集計が使えるようになってから、[セキュリティの推奨](wi-155-security-posture-recommendations.md)と合わせて判断する。
- 保持期間の変更。wi-61776 が扱う。集計の範囲は保持期間内の記録に限る。
- 利用者ごとの認証手段の登録状況のような、監査イベントではなく現在状態から求める集計。

## 設計

### 既存製品との比較

| 製品 | 扱い | 出典と読んだ範囲 |
| --- | --- | --- |
| Okta | System Log の画面で、件数の時間の棒グラフと、対象、行為者、種類ごとの件数の内訳を一覧の上に示す。グラフの区間をドラッグすると期間が絞られる。既定の期間は直近 7 日 | [System Log](https://help.okta.com/en-us/Content/Topics/Reports/Reports_SysLog.htm)。要約 |
| Microsoft Entra ID | サインインのログとは別に、Usage & insights のレポート（認証手段の登録と利用の推移など）と、Log Analytics の上に作る workbook で集計を示す。workbook は利用者が編集できる | [Usage and insights](https://learn.microsoft.com/en-us/entra/identity/monitoring-health/concept-usage-insights-report)、[workbooks](https://learn.microsoft.com/en-us/entra/identity/monitoring-health/overview-workbooks)。要約 |
| Auth0 | Activity の画面で、日ごとの活動利用者、登録、ログインの失敗の推移を、前の期間と比べて示す。データは 12〜24 時間遅れ、保持期間を過ぎると表示されない | [Activity](https://auth0.com/docs/get-started/auth0-overview/dashboard/activity)。要約 |
| Keycloak | イベントの保存と検索はあるが、集計の画面は見つからなかった | [Configuring auditing to track events](https://docs.redhat.com/en/documentation/red_hat_build_of_keycloak/26.2/html/server_administration_guide/configuring_auditing_to_track_events)。要約 |

調査日はいずれも 2026-12-05 である。
要約しか読んでいないので、着手時に本文で確かめる。

Okta は検索と同じ画面、同じ絞り込みに集計を重ね、Entra と Auth0 は固定のレポートを別に持つ。
IdMagic は Okta の形を採る。
絞り込みの文法と認可の範囲を検索と共有でき、集計のために別の範囲の規則を作らずに済むためである。
Entra の workbook のような利用者が編集する集計は、任意の問い合わせを受け付けないという[検索の文法の判断](../../docs/modules/audit/decisions.md#検索の文法を登録簿の閉じた集合に限る)に反するので採らない。
Auth0 のような遅れのある日次の集計は、障害や攻撃の調査で直近の変化を見られないので、それだけには頼らない。

### 集計の実現方式

| 案 | 内容 | 評価 |
| --- | --- | --- |
| A. 要求のたびに `audit_events` を集計する | `date_bin` と `GROUP BY` で数える | 新しい保存先が要らない。期間が長く件数の多いテナントでは、検索の索引だけでは遅くなりうる |
| B. 時間の区切りごとの集計表を追記と同時に書く | 監査の記録と同じ確定で、テナント、種類、結果、時間の区切りの件数を足す | 読み取りは速いが、追記のたびに同じ行を更新するので、急増時に行の競合が起きる。集計できる軸を先に決める必要がある |
| C. 集計表を定期的に作る | Batch が確定した区切りを集計表へまとめ、直近の区切りだけを A で数える | 競合がなく、読み取りの費用は期間に比例しにくい。集計表と元の記録の保持期間を揃える必要がある |
| D. TimescaleDB の hypertable と continuous aggregate を使う | 時間で分割し、集計を拡張機能に任せる | C と同じ形を拡張機能が提供する。Amazon RDS と Cloud SQL は TimescaleDB を提供せず、マネージドサービスの選択を狭める。psqldef の宣言的スキーマで hypertable の作成を扱えるかも確かめていない |

A から始め、wi-161 の測定で足りなければ C へ進むのを第一の候補とする。
D は、C を PostgreSQL の標準機能（時刻によるパーティショニングと集計表）で作れる限り採らない。
時刻によるパーティショニングの採否は [wi-164](wi-164-data-tier-scalability-partitioning-read-replica-pooling.md) が決めるので、C を採る場合はその結論に合わせる。

TimescaleDB の提供状況の出典：[Extension versions for Amazon RDS for PostgreSQL](https://docs.aws.amazon.com/AmazonRDS/latest/PostgreSQLReleaseNotes/postgresql-extensions.html)、[Cloud SQL の拡張機能](https://docs.cloud.google.com/sql/docs/postgres/extensions)、[Azure Database for PostgreSQL の拡張機能](https://learn.microsoft.com/en-us/azure/postgresql/extensions/concepts-extensions-by-engine)。拡張機能の一覧に TimescaleDB があるかだけを確かめた。調査日 2026-12-05。

## 計画

1. 検索属性の登録簿に、集計を許す属性の宣言を加える仕様を書く。集計を許すのは、値の種類が有限か、上位の値だけで意味がある属性（種類、結果、アプリケーション、行為者）に限る。
2. 集計の操作を TypeSpec に足し、検索と同じ経路の規則で範囲を決める。
3. A で実装し、wi-161 のデータで期間と件数ごとの応答時間を測る。
4. 監査ログの画面にグラフと内訳を足す。

未解決の問い：集計を許す属性に、利用者の識別子と接続元の IP アドレスを含めるか。上位の利用者や IP の一覧は調査に役立つが、個人識別情報の扱い（[Audit のセキュリティ](../../docs/modules/audit/security.md)）に照らして、検索と同じ権限で見せてよいかを仕様を書く前に決める。

## タスク

- [ ] T001 [Spec] 集計の要件、登録簿の宣言、TypeSpec の操作を書く。
- [ ] T002 [Acceptance] 範囲と絞り込みが検索と一致することを、受け入れの境界で RED にする。
- [ ] T003 [App] 集計のユースケースと Repository を実装する。
- [ ] T004 [UI] 監査ログの画面にグラフと内訳を足す。
- [ ] T005 [Verify] 変更を検証し、測定の結果をキャパシティ設計に書く。

## 検証

- `mise run test-go`：集計の範囲、絞り込み、区切りの境界（区切りをまたぐイベント、タイムゾーン）。
- `mise run check-generated-contract`、`mise run check-contract-drift`：TypeSpec の追加と実装の一致。
- `mise run test-ui-e2e-file`：グラフの区間の選択が一覧の期間を絞ること。サンドボックスの外で実行する。

## リスク

- テナント管理の経路で他のテナントの件数が混ざると、件数だけでも他のテナントの活動を漏らす。範囲は検索と同じ経路の規則で決め、テナントの境界の受け入れテストを先に書く。
- 上位の値の一覧が、検索の権限では見えない個人識別情報を集約して見せる。未解決の問いで決める。
