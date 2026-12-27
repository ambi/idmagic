# ワークロード ID 発行元

この文書は、ワークロード ID 発行元の操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[WorkloadIdentity](../README.md) / [ページ一覧](README.md) / ワークロード ID 発行元

分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ワークロード ID 発行元](../../../reference/ui-pages/admin/workload/README.md)

`admin-workload-identity`　`/admin/workload-identity`

Agent が動く環境（SPIRE、Kubernetes など）が発行する ID を信頼する設定を、複数の Agent で共有する発行元として管理する

| 項目 | 内容 |
| --- | --- |
| 主担当 | [WorkloadIdentity](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | Agent 一覧のタブ |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | エージェントとワークロード ID 発行元のタブ、SPIFFE、OIDC、WAG、Claude Managed Agents の発行元の名前、種類、発行者またはトラストドメインと状態、テナント全体の WAG の受け入れ状態と確認付きの変更、再取得、登録と詳細 |

利用手順は[WorkloadIdentity のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| refresh | ready | 再取得 | 常時 | IdMagic.WorkloadIdentity.Operations.ListWorkloadTrustBundles、IdMagic.WorkloadIdentity.Operations.ListWagProviders、IdMagic.WorkloadIdentity.Operations.GetWagSettings | ワークロード ID 発行元の一覧を更新する | [ワークロード ID 発行元](admin-workload-identity.md) / ready | 対象の識別子と操作の入力値 |
| wagSettings | ready | WAG の受け入れ状態の変更を確認 | 常時 | IdMagic.WorkloadIdentity.Operations.PutWagSettings | テナント全体の受け入れ状態を更新する | [ワークロード ID 発行元](admin-workload-identity.md) / ready | 対象の識別子と操作の入力値 |
| wagDetail | ready | WAG の発行元の詳細 | 常時 | UI 内の操作 | 移動先を表示する | [WAG 発行元の詳細](admin-wag-provider-detail.md) / ready | なし |
| create | ready | 登録 | 常時 | UI 内の操作 | 移動先を表示する | [ワークロード ID 発行元の登録](admin-workload-trust-bundle-create.md) / ready | なし |
| detail | ready | 詳細 | 常時 | UI 内の操作 | 移動先を表示する | [ワークロード ID 発行元の詳細](admin-workload-trust-bundle-detail.md) / ready | なし |

## 表示状態

| 状態 | 表示 |
| --- | --- |
| ready | 取得した内容を表示する。 |
| loading | ページ移動中は直前の表示を保つ。初回の取得はルーターが扱う。 |
| error | 表示できなければ共通エラーを表示し、操作失敗は操作の近くに残す。 |
| forbidden | 権限不足を表示し、未反映の状態を保つ。 |
| expired | 認証が必要なページでは再認可し、復帰できなければログインへ移る。 |
| success | 成功した操作を一度通知し、表示内容を再取得する。 |
| invalid | 入力不備の表示は共通フォーム規則に従う。項目ごとの規則は別に定義する。 |
| submitting | 実行中の操作を示し、二重送信を防ぐ。 |
| empty | 対象がないことと、作成または検索条件を変える入口を示す。 |

## 関連する設計

- [TypeSpec の定義](../../../../spec/idmagic/modules/workloadidentity/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[WorkloadIdentityのページ一覧へ戻る](README.md)
