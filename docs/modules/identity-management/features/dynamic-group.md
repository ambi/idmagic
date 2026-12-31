# 動的グループ

## 概要

この文書は、`membership_type=dynamic` の Group の所属を、CEL の規則の評価で決める機能の仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 規則の保存、有効化と無効化、プレビュー、全件の再評価、User の変更に伴う再評価 |
| 行為者 | 管理者、再評価のジョブ |
| コードの機能スライス | `idmagic/idmanagement/group` |
| 扱わないもの | Group そのものと手動の所属は[グループ](group.md)が、評価に使う User の属性の定義は[ユーザー](user.md#属性の定義)が、ジョブの実行と再試行は `Jobs` が扱う |

## モデル

`DynamicGroupRule` は `Group` の境界の内側にあり、一つの動的グループに一つだけある。

| 項目 | 内容 |
| --- | --- |
| `expression` | User の属性を参照し、真偽値を返す CEL の式 |
| `version` | 式の保存、有効化、無効化のたびに一つ進むバージョン |
| `enabled` | 規則が有効か |

動的な所属は、由来を規則とし、所属を作ったときの規則のバージョンを記録する。
有効なのは、記録したバージョンが現在の規則のバージョンと一致する所属だけである。

## 状態遷移

### DynamicMembershipEvaluationLifecycle

全件の再評価は、`queued` から `running` を経て、`succeeded` または `failed` で終わる。
失敗した再評価は、`Jobs` の試行の上限まで `queued` に戻してやり直す。

<!-- spec:state-machine idmagic/idmanagement/testdata/DynamicMembershipEvaluationLifecycle.statemachine.json -->

| State | Kind | Meaning |
| --- | --- | --- |
| queued | initial | 全件再評価を受理した。実行を待つ |
| running | — | 全件再評価を実行している |
| succeeded | terminal | 全件再評価が完了した |
| failed | terminal | 全件再評価が失敗した |

| From | Event | Guard | To | Effects |
| --- | --- | --- | --- | --- |
| queued | JobStarted | — | running |  |
| running | DynamicMembershipEvaluated | 規則が有効で、予約時のバージョンと一致し、評価を終えた | succeeded | DynamicMembershipEvaluated |
| running | JobSucceeded | 規則がない、無効である、バージョンが異なる | succeeded |  |
| running | JobRetried | job.attempts < job.max_attempts | queued |  |
| running | JobFailed | job.attempts >= job.max_attempts | failed |  |

| State | 実行の開始 | 全件の再評価の終了 |
| --- | --- | --- |
| queued | → running | 何もしない |
| running | 何もしない | → succeeded（評価を終えた）<br>→ succeeded（規則がない、無効である、バージョンが異なる）<br>→ queued（失敗し、試行が上限に達していない）<br>→ failed（失敗し、試行が上限に達した） |
| succeeded | 何もしない | 何もしない |
| failed | 何もしない | 何もしない |

<!-- /spec:state-machine -->

## 操作

### 規則の保存と有効化

#### REQ-IDMANAGEMENT-066 規則の保存と有効化はバージョンを一つ進め、有効な規則の保存と有効化は全件の再評価を予約する

- 管理者が初めて規則を保存したとき、IdManagement は、バージョンを 1 とする無効な規則を作り、`DynamicGroupRuleUpdated` を発行する。
- 管理者が規則を付けて動的グループを作成したとき、IdManagement は、Group と無効な規則を一緒に確定し、途中で失敗するとどちらも残さない。
- 管理者が式を保存したとき、IdManagement は、バージョンを一つ進め、保存前の有効か無効かを引き継ぎ、`DynamicGroupRuleUpdated` を発行する。
- 管理者が無効な規則を有効化したとき、IdManagement は、バージョンを一つ進め、`DynamicGroupRuleEnabled` を発行する。
- 規則が有効な間、管理者が式を保存したとき、IdManagement は、全件の再評価を予約する。
- 管理者が無効な規則を有効化したとき、IdManagement は、全件の再評価を予約する。
- 管理者がすでに有効な規則を有効化した場合、IdManagement は、成功を返し、バージョンを進めず、イベントを発行しない。
- `membership_type=manual` の Group への規則の保存を要求された場合、IdManagement は、409 と `dynamic_membership_managed_by_rule` で拒否する。
- 規則を持たない Group の有効化を要求された場合、IdManagement は、422 と `invalid_dynamic_group_rule` で拒否する。
- 保存または有効化を拒否した場合、IdManagement は、規則と所属を変えない。
- 全件の再評価を予約できない場合、IdManagement は、有効な規則の保存と有効化を拒否し、`DynamicGroupRuleUpdated` と `DynamicGroupRuleEnabled` を発行しない。
- テナントの `active_jobs` の上限で全件の再評価を予約できない場合、IdManagement は、422 と `quota_exceeded` で拒否する。
- **判断**：規則だけを変えて再評価を予約できないと、所属が新しい規則に追い付かず、後から直す処理もない。このため、規則の変更と予約は両方を確定するか、どちらも確定しない。

#### REQ-IDMANAGEMENT-065 規則の保存とプレビューは、式の制約に違反する規則を拒否する

- 空、または 4,097 バイト以上の式を指定された場合、IdManagement は、422 と `invalid_dynamic_group_rule` で拒否する。
- 開き括弧が 21 個以上、または空白で区切った語が 201 個以上の式を指定された場合、IdManagement は、422 と `invalid_dynamic_group_rule` で拒否する。
- `startsWith`、`endsWith`、`contains`、`matches`、`lowerAscii`、`size`、`exists`、`all`、`timestamp` 以外の関数を呼ぶ式を指定された場合、IdManagement は、422 と `invalid_dynamic_group_rule` で拒否する。
- `matches` の正規表現が文字列の定数でないか、257 文字以上の式を指定された場合、IdManagement は、422 と `invalid_dynamic_group_rule` で拒否する。
- `user.<属性>` で User の属性を一つも参照しないか、101 個以上参照する式を指定された場合、IdManagement は、422 と `invalid_dynamic_group_rule` で拒否する。
- `id`、`preferred_username`、`name`、`given_name`、`family_name`、`email`、`email_verified`、組み込みの属性、テナント定義の属性のどれでもない属性（`roles` を含む）を参照する式を指定された場合、IdManagement は、422 と `invalid_dynamic_group_rule` で拒否する。
- 結果が真偽値でない式を指定された場合、IdManagement は、422 と `invalid_dynamic_group_rule` で拒否する。
- 評価の計算量が 10,000 を超える式を指定された場合、IdManagement は、422 と `invalid_dynamic_group_rule` で拒否する。
- 制約に違反する規則の保存とプレビューを要求された場合、IdManagement は、422 と `invalid_dynamic_group_rule` で拒否し、規則を変えない。

#### REQ-IDMANAGEMENT-022 未定義の属性または許可していない関数を参照する規則の保存は拒否する

- 定義していない属性、または許可していない関数を参照する式の保存を要求された場合、IdManagement は、拒否し、規則を変えない。
- **例**：EX-IDMANAGEMENT-022-01

### 規則の無効化

#### REQ-IDMANAGEMENT-068 規則の無効化はバージョンを一つ進め、動的グループの所属をすべて直ちに外す

- 管理者が有効な規則を無効化したとき、IdManagement は、バージョンを一つ進め、`DynamicGroupRuleDisabled` を発行する。
- 管理者が有効な規則を無効化したとき、IdManagement は、全件の再評価を予約せず、その場で動的グループのメンバーシップをすべて外す。
- 所属を外せない場合、IdManagement は、規則も有効なまま残し、無効化のやり直しで両方を終えられるようにする。
- 管理者がすでに無効な規則を無効化した場合、IdManagement は、残っている所属を外し、成功を返し、バージョンを進めず、イベントを発行しない。
- 規則を読んだ後に規則が変わった再評価が所属を加えようとした場合、IdManagement は、その所属を加えない。
- 規則を持たない Group の無効化を要求された場合、IdManagement は、422 と `invalid_dynamic_group_rule` で拒否する。

### 全件の再評価

#### REQ-IDMANAGEMENT-020 有効な規則の全件の再評価は、規則に一致する User だけを規則由来のメンバーにする

- 有効な規則の全件の再評価を終えたとき、IdManagement は、規則に一致する有効な User だけを、規則を由来として所属させる。
- 全件の再評価を終えたとき、IdManagement は、実効ロール（[REQ-IDMANAGEMENT-092](group.md#実効ロールの解決) の委任の範囲）と Application の割り当ての判定に、その所属を使う。
- **例**：EX-IDMANAGEMENT-020-01

#### REQ-IDMANAGEMENT-067 動的グループの規則に一致するのは `Active` の User だけである

- User が `Active` でない間、規則を評価するとき、IdManagement は、式の値によらずその User を規則に一致させない。
- User の評価に失敗した場合、IdManagement は、その User を規則に一致しないものとして扱い、再評価の結果の誤りの件数に数える。

#### REQ-IDMANAGEMENT-023 評価できない規則は権限を付与しない

- 規則のバージョンが進んだとき、IdManagement は、古いバージョンの所属を、再評価を待たずに実効ロールから外す。
- 再評価で User の評価に失敗した場合、IdManagement は、その User に新しいバージョンの所属を与えない。
- **例**：EX-IDMANAGEMENT-023-01

#### REQ-IDMANAGEMENT-069 古いバージョンの再評価のジョブは、所属を変えずに成功する

- 全件の再評価を予約したとき、IdManagement は、予約した時点の規則のバージョンをジョブに記録する。
- 再評価のジョブの実行時に規則がないか、無効であるか、バージョンが異なる場合、IdManagement は、メンバーシップを変えず、IdManagement のイベントを発行せずに成功として終わる。

#### REQ-IDMANAGEMENT-070 動的な所属の変化は、メンバーごとのイベントを発行しない

- 有効で予約時と同じバージョンの規則について全件の再評価を終えたとき、IdManagement は、追加、除外、変化なし、誤りの件数を載せた `DynamicMembershipEvaluated` を一つ発行する。
- 再評価の開始または失敗が起きたとき、IdManagement は、開始または失敗を表す専用イベントを発行せず、ジョブの実行状態の記録を `Jobs` に委ねる。
- 規則の再評価と、User の変更に伴う再評価で所属が増減したとき、IdManagement は、`GroupMemberAdded` と `GroupMemberRemoved` を発行しない。
- **判断**：手動操作と規則の評価をイベント上で区別し、全件再評価の監査件数を一件に抑える。理由は[動的所属の全件再評価を集計イベントに記録する](../decisions.md#動的所属の全件再評価を集計イベントに記録する)を参照。
- **例**：EX-IDMANAGEMENT-070-01

### User の変更に伴う再評価

#### REQ-IDMANAGEMENT-122 User の変更と、その変更で決まる動的グループの所属は、両方を確定するか、どちらも確定しない

- User を作成するか、規則が参照できる属性または `Active` かどうかを変えたとき、IdManagement は、経路によらず、その User を有効な規則で評価し、User の変更と所属を一緒に確定する。
- 所属を反映できない場合、IdManagement は、User の変更も拒否し、やり直しで両方を終えられるようにする。
- User の変更と、規則の変更または全件の再評価が重なったとき、IdManagement は、すべてを終えた時点で、最新の規則に最新の属性で一致する User だけを所属させる。
- **判断**：User だけを先に確定すると、所属の反映に失敗したとき、やり直しは変更なしと判断するか拒否するので、部署を移った User に前の部署の権限が残る。
- **例**：EX-IDMANAGEMENT-122-01

### プレビュー

#### REQ-IDMANAGEMENT-021 規則のプレビューは、選んだ User ごとに一致の有無を返し、属性の値を返さない

- 管理者が 100 件以下の User を選んで保存していない式をプレビューしたとき、IdManagement は、User ごとの一致の有無と、追加、除外、変化なしの判定を返し、所属を変えない。
- 管理者が式をプレビューしたとき、IdManagement は、属性の値そのものを返さない。
- **例**：EX-IDMANAGEMENT-021-01

#### REQ-IDMANAGEMENT-071 規則のプレビューは 100 件以下の、同じテナントの User だけを受け付ける

- 101 件以上の User を指定したプレビューを要求された場合、IdManagement は、422 と `invalid_dynamic_group_rule` で拒否する。
- 存在しない User または別のテナントの User を一つでも含むプレビューを要求された場合、IdManagement は、結果を返さず、404 と `user_not_found` で拒否する。

## セキュリティ上の考慮

| 観点 | 内容 |
| --- | --- |
| 権限の付与 | 評価に失敗した User と、`Active` でない User は所属させない。判定できないときは権限を付与しない側へ倒す |
| 参照できる属性 | 式は `roles` を参照できない |
| 情報の開示 | プレビューは属性の値を返さない |
| 計算量 | 式の長さ、括弧の数、参照の数、評価の計算量に上限を置き、規則による評価の負荷を限る |

## 実現方式

### アーキテクチャ

| 構成要素 | 責務 |
| --- | --- |
| 規則のコンパイル | 式を、実効的な User の属性の定義に対して検査し、許した関数と参照だけからなる評価器にする |
| 規則の保存と有効化のユースケース | バージョンを進め、有効な規則なら再評価のジョブを同じトランザクションで予約する。無効化では、規則の変更と同じトランザクションで所属をすべて外す |
| 再評価のジョブ | 予約したバージョンと現在の規則を比べ、一致するときだけ全件を評価する |
| User の変更に伴う再評価 | User を保存するすべての経路が通る保存先の処理が、規則の入力が変わったときだけ、同じトランザクションでその User を評価し直す |

#### 実行時の流れ：全件の再評価

1. 規則の保存または有効化が、規則の変更と同じトランザクションで、規則のバージョンを載せたジョブを予約する。
2. ジョブは規則を読み直し、規則がない、無効である、バージョンが違うときは何もせずに成功する。
3. ジョブは、先に始まった User の変更のトランザクションがすべて終わるのを待つ。
4. テナントの User を評価し、一致する User には現在のバージョンを記録した所属を作り、一致しない User の所属を外す。所属を変える User は、行を固定して読み直してから評価する。
5. 追加、除外、変化なし、誤りの件数を載せた `DynamicMembershipEvaluated` を一つ発行する。

#### 無効化と再評価の競合

規則の変更は Group の行を排他する。
規則による所属の追加は、同じ行を共有で固定してから規則を読み、規則が有効でバージョンが一致するときだけ加える。
無効化の前に規則を読んだ再評価が、無効化の後に所属を加えることはない。

#### User の変更と全件の再評価の競合

User の変更は、規則を読む前に、テナントの助言ロックを共有で取り、確定まで保つ。
全件の再評価は、User を読む前に同じロックを排他で取り、すぐに放す。
古い規則を読んだ User の変更は、この時点ですべて確定しているので、全件の再評価がその属性を読む。
この後に始まった User の変更は新しい規則を読むので、自分で正しい所属を書く。

全件の再評価が User を読んでから所属を書くまでの間にも、User は変わり得る。
所属を変える前に、User の行を固定して読み直し、規則のバージョンも確かめる。
途中で規則が変わっていれば、残りを評価せずに成功として終わる。残りは、規則の変更が予約した再評価が行う。

規則の変更はこの助言ロックを取らない。
規則の変更は使用量の行も固定するので、取らせると、使用量と User を一緒に確定する操作とデッドロックする。

### データ

| データ | 内容 |
| --- | --- |
| 動的な所属 | 由来（規則）と、所属を作ったときの規則のバージョンを記録する。バージョンの記録のない動的な所属は作らない |
| 有効な所属 | 記録したバージョンが現在の規則のバージョンと一致する所属だけを有効とする。バージョンが進んだ時点で、古いバージョンの所属は再評価を待たずに数えなくなる |

### 信頼性

| 症状 | 原因 | 直し方 |
| --- | --- | --- |
| 規則を有効にしたのに所属が増えない | 再評価のジョブが動いていないか、試行の上限まで失敗した | `worker` が動いていることを確かめる。最新のバージョンのジョブが失敗していれば、原因を除いてから規則を保存し直す |
| `DynamicMembershipEvaluated` の誤りの件数が 0 でない | 一部の User の評価に失敗した。その User は所属しない | 式と、失敗した User の属性の値を確かめる |
