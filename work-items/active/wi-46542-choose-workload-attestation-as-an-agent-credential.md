---
status: pending
authors: ["tn"]
risk: medium
reversibility: reversible
created_at: 2026-12-08
priority: p2
group: workload-identity
depends_on: []
change_kind: feature
affected_spec:
  - { path: docs/modules/identity-management/features/agent.md, requirement: REQ-IDMANAGEMENT-104 }
  - { path: docs/modules/identity-management/features/agent.md, requirement: REQ-IDMANAGEMENT-105 }
  - { path: docs/modules/workloadidentity/features/trust-configuration.md, requirement: REQ-WORKLOADIDENTITY-008 }
  - { path: spec/modules/identity-management/pages.tsp, symbol: IdMagicUi.AdminAgentPages }
  - { path: spec/modules/workloadidentity/pages.tsp, symbol: IdMagicUi.WorkloadIdentityPages }
---

# Agent の登録と資格情報で、公開鍵、JWKS の URL、ワークロードの証明を同じ選択肢として示す

## 動機

Agent が IdMagic で認証する手段は三つの系統がある。

- 公開鍵または JWKS の URL：Agent の登録の画面と資格情報の画面で選び、認証用クライアントを作って束縛する（REQ-IDMANAGEMENT-104、REQ-IDMANAGEMENT-105）。
- ワークロードの証明（Kubernetes の ServiceAccount トークン、SPIFFE の JWT-SVID、外部の OIDC の発行者）：ワークロードアイデンティティの画面で信頼設定を登録し（REQ-WORKLOADIDENTITY-008）、そのうえで Agent への関連付けを作る。

2026-12-08 に確かめた時点で、Agent の登録の画面が示す認証の選択肢は「公開鍵を使う」「JWKS の URL を指定する」「後で設定する」の三つであり、ワークロードの証明は含まれない（`frontend/src/features/admin-agents/agentCreateFlow.i18n.ts`）。
[wi-59368](../done/wi-59368-polish-admin-and-sign-in-ui-findings.md) で関連付けの管理を Agent の資格情報へ移したが、信頼設定は別の画面で先に作る必要がある。

同じ日に利用者が、Agent の一覧からの登録の流れが分かりにくいこと、公開鍵、外部 OIDC、SPIFFE で手順が大きく違う理由が分からないこと、ワークロードアイデンティティの画面が実際には信頼設定の一覧になっていることを指摘した。

優先度は workload-identity の基準の p2 とした。
実装済みのワークロードの証明に、Agent の登録の流れから届かない（既存の投資の接続、確かめた事実）。
同じグループの [wi-73570](wi-73570-accept-x509-svid-over-mtls.md) は証明の手段を増やす項目であり、この項目で選択の場所を決めれば、増えた手段を同じ場所に並べられる（後続の開発）。

## 対象範囲

- Agent の登録の画面と資格情報の画面で、認証の手段として「公開鍵」「JWKS の URL」「ワークロードの証明」を同列に示す。
- ワークロードの証明を選んだとき、既存の信頼設定を選ぶか、その場で新しい信頼設定を作り、Agent への関連付けまでを同じ流れで行う。
- ワークロードアイデンティティの画面を、信頼する発行者の管理として名前と位置を見直す。
- 要件と画面の宣言を更新する。

## 対象外

- 新しい証明の手段（X.509-SVID など）。[wi-73570](wi-73570-accept-x509-svid-over-mtls.md) が扱う。
- 証明の交換と検証の規則の変更。

## 設計

### 既存製品との比較

起票時点では一次資料を読んでいない。
T001 で次の製品を調べ、この節に書く。

- Microsoft Entra ID のアプリの資格情報：証明書、クライアントシークレット、フェデレーション資格情報（GitHub Actions、Kubernetes、その他の発行者）を同じ「資格情報」の種類として並べると理解している。
- Google Cloud の Workload Identity Federation：プールとプロバイダー（信頼設定に当たる）を別に作り、サービスアカウントへ権限を与える。
- AWS IAM Roles Anywhere と IAM の OIDC プロバイダー。

比べる観点は、信頼設定を資格情報の画面の中で作るか、別の画面で先に作るか、一つの信頼設定を複数の主体で共有する場合の表示である。

### 判断

調査の前の案として、Entra ID の形に倣い、Agent の資格情報の種類の一つとしてワークロードの証明を示す。
信頼設定は複数の Agent で共有できるので、独立した一覧も残し、資格情報の画面からは選択と新規作成の両方を許す。
調査の結果がこの案と食い違えば、計画の前に利用者に諮る。

## 計画

1. T001 の調査を設計に書き、流れを決める。
2. 要件と画面の宣言を更新する。
3. 資格情報の画面、登録の画面、ワークロードアイデンティティの画面の順に直す。

## タスク

- [ ] T001 [Research] 同種の製品の、フェデレーションの資格情報と信頼設定の画面を調べ、流れを設計に書く。
- [ ] T002 [Spec] REQ-IDMANAGEMENT-104、REQ-IDMANAGEMENT-105 と画面の宣言を更新する。
- [ ] T003 [UI] Agent の資格情報の画面で、ワークロードの証明を選び、信頼設定の選択または作成と関連付けまでを行えるようにする。
- [ ] T004 [UI] Agent の登録の画面に、ワークロードの証明の選択肢を足す。
- [ ] T005 [UI] ワークロードアイデンティティの画面の名前と位置を見直す。
- [ ] T006 [Verify] 変更を検証する。

## 検証

- `mise run test-ui-unit-file`：登録と資格情報の画面で、手段ごとの入力と途中の失敗からの再試行を検査する。
- `mise run test-ui-e2e-file -- tests/e2e/workload-identity-setup.spec.ts`：信頼設定の作成から関連付けまでを、Agent の画面から実ブラウザーで確かめる。
- `mise run verify`

## リスク

- 登録の画面で信頼設定まで作ると、途中で失敗したときの段階が増える。REQ-IDMANAGEMENT-105 と同じく、完了した段階を保持して失敗した段階から再試行する。
