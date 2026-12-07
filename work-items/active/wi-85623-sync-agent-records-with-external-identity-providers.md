---
status: pending
authors: [tn]
risk: medium
created_at: 2026-12-08
priority: p3
group: agent-governance
depends_on: []
change_kind: feature
affected_spec:
  - { path: docs/modules/identity-management/features/agent.md, requirement: REQ-IDMANAGEMENT-073 }
  - { path: docs/modules/identity-management/features/agent.md, requirement: REQ-IDMANAGEMENT-081 }
---

# 外部の IdP と Agent の記録を同期する方式を決める

## 動機

IdMagic の SCIM は User と Group だけを扱い、Agent の記録（所有者、状態、表示名）を外部の IdP と同期する経路がない（2026-12-08 に確認）。
取り込み（`docs/modules/sourcing/features/scim.md`）にも、下流への送信（`docs/modules/provisioning/`）にも Agent のリソースはない。
Agent の登録は管理 API と管理画面だけで行う（REQ-IDMANAGEMENT-073）。

主要な IdP は Agent の台帳を持ち始めている。
IdMagic を Agent の認可の執行点として使うテナントでは、IdP の台帳で登録、停止した Agent を IdMagic でも手で登録、停止することになる。

優先度は `agent-governance` の基準の p3 とした。
記録の同期に使える仕様はまだ個人の草案だけで、いま実装すると、草案の属性の変化に合わせて取り込みの意味ごと作り直すおそれがある。
停止の伝達は SSF と CAEP で既に送受信できるので、同期がないことによる実害は手作業の登録に限られる。
比べた項目：[[wi-58764-transfer-agent-ownership-before-the-owner-stops]]（所有者の規則を変える。所有者の対応づけに効く）。
見直す条件：下の「着手の条件」のどれかが満たされたとき。

## 対象範囲

- Agent の記録を外部の IdP と同期する方式の選定と、選んだ方式での取り込みの実装。
- 外部の所有者と状態を、IdMagic の所有者と状態（Active、Disabled、停止済み）へ写す規則。

## 対象外

- 停止の伝達。SharedSignals が SSF と CAEP で送受信している。
- Agent をクライアントとして登録する方式（Client ID Metadata Document など）。OAuth2 の標準対応が扱う。
- Agent の資格情報の発行と廃止（WIMSE AIMS が整理する領域）。
- 所有者の移管の規則は [[wi-58764-transfer-agent-ownership-before-the-owner-stops]] が扱う。
- 公開と発見のためのメタデータ（A2A の Agent Card、Agent Identity Document）。

## 設計

### 仕様の比較

2026-12-08 に、各草案は IETF Datatracker の本文を、製品の扱いは二次資料の要約を読んだ。

| 仕様 | 状態 | 扱う層 | 記録の同期に使えるか |
| --- | --- | --- | --- |
| [SCIM Agent Resource](https://datatracker.ietf.org/doc/draft-wzdk-scim-agent-resource/)（Microsoft、Okta ほか） | 個人の草案 -00（2026-06-05）。ワーキンググループ未採択。文書上の期限 2026-12-07 は経過 | `/Agents` の記録。`active`、`displayName`、`agentUserName`、`owners`（User、Group、Agent を参照する複数値） | 使える。この目的の唯一の候補 |
| [SCIM Agent Governance](https://datatracker.ietf.org/doc/draft-kushwaha-scim-agent-governance/)（Oracle） | 個人の草案 -00（2026-07-26）。期限 2027-01-27 | 上の拡張。状態（established、active、suspended、quarantined、archived）、遷移の規則、有効期間 | 状態の意味を補う。状態の変化では SSF のイベントを出すことを SHOULD とする |
| [WIMSE AIMS](https://datatracker.ietf.org/doc/draft-ietf-wimse-aims/) | WIMSE のワーキンググループ文書 -01（2026-11-02、Informational） | 認証と認可の概念モデル、資格情報の発行と廃止 | 使えない。廃止は資格情報の更新を止めることで、記録の同期ではない |
| [OAuth Client ID Metadata Document](https://datatracker.ietf.org/doc/draft-ietf-oauth-client-id-metadata-document/) | OAuth のワーキンググループ文書 -03（2026-11-02、Standards Track） | クライアント登録 | 使えない。所有者と状態を持たない |
| [Agent Identity Document](https://datatracker.ietf.org/doc/draft-alla-agent-identity-document/) | 個人の草案 -02（2026-10-31） | `.well-known` で公開する Agent の身元の文書 | 使えない。IdP との同期を扱わない |
| A2A の Agent Card | A2A プロトコルの一部 | 発見用のメタデータ | 使えない |
| OpenID SSF、CAEP、RISC | 最終仕様 | 状態の変化と失効の通知 | 記録は運ばない。停止の伝達は IdMagic で対応済み |
| Microsoft Agent 365 と Okta の独自 API | 製品独自（二次資料の要約） | 製品内の台帳 | 標準ではない。Microsoft は台帳を Entra から Agent 365 へ移したとされ、同期も流動的 |

- 記録の同期に SCIM の草案より良い仕様はない。採るなら Agent Resource を基にし、状態の対応を Governance の拡張で補う。
- 製品独自の API には合わせない。主要な IdP の台帳自体がまだ動いている。
- 先に要るのは取り込み（外部の IdP の Agent を IdMagic へ）である。主要な IdP が Agent の正となる立場を取りつつあるため。

### 着手の条件

次のどれかが満たされたら、方式を確定して実装へ進む。

- SCIM Agent Resource の草案が SCIM ワーキンググループに採択される。
- Entra（Agent 365）か Okta が、SCIM で Agent を送る機能を出荷する。
- 利用者から外部の IdP との Agent の同期の要望が来る。

### 着手時に決める問い

- 所有者：草案の `owners` は複数で、Group と Agent も所有者にできる。IdMagic の所有者は User 一人である（REQ-IDMANAGEMENT-073）。複数の所有者を受けたときにどれを所有者にするか、User 以外の所有者を拒否するか。
- 状態：IdMagic の停止済みを、Governance の quarantined と archived のどちらへ写すか。`active` だけの送信元では、Disabled と停止済みをどう区別するか。
- 正の所在：取り込んだ Agent の正を外部の IdP に置くか。置く場合、所有者の User が止まったときに Agent を無効にする規則（REQ-IDMANAGEMENT-081）と、外部からの再有効化が競合しないか。
- 資格情報の束縛：草案は資格情報を扱わない。取り込んだ Agent に、どの経路で認証用クライアントを束縛するか。

## 計画

1. 着手の条件を満たしたら、比較を最新の版で調べ直す。
2. 問いを決め、`spec-change` で取り込みの要件を書く。
3. Sourcing の SCIM の取り込みに `/Agents` を足し、IdManagement の Agent の操作で状態を更新する。

## タスク

- [ ] T001 [Research] 着手時に草案と主要な IdP の出荷状況を調べ直す。
- [ ] T002 [Spec] 所有者、状態、正の所在の対応規則を要件にする。
- [ ] T003 [App] SCIM の取り込みに Agent を足す。

## 検証

- 取り込んだ Agent の作成、更新、無効化が IdManagement の規則（所有者の検証、所有者の停止による無効化）を通ることを受け入れテストで確かめる。
- 実在の IdP の送信の記録で、属性の解釈を確かめる。

## リスク

草案の属性と状態の意味は未確定である。
早く実装すると、外部の `active` の意味の違いで Agent を誤って有効か無効にするおそれがある。
