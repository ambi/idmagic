---
depends_on: []
status: pending
authors: ["tn"]
risk: high
reversibility: irreversible
created_at: 2026-12-01
priority: p3
group: admin-governance
change_kind: feature
affected_spec:
  - { path: docs/modules/identity-management/features/admin-access.md, requirement: REQ-IDMANAGEMENT-014 }
  - { path: docs/modules/identity-management/features/admin-access.md, requirement: REQ-IDMANAGEMENT-025 }
  - { path: docs/modules/identity-management/features/roles.md, requirement: REQ-IDMANAGEMENT-032 }
  - { path: docs/modules/oauth2/features/admin-access.md, requirement: REQ-OAUTH2-004 }
---

# 管理 API の権限を選んだカスタム管理者ロールを定義し、User と Group に割り当てられるようにする

## 動機

管理者のセッションによる管理 API の呼び出しは、実効ロールに `admin` を持つ User だけを受け付ける（[REQ-IDMANAGEMENT-014](../../docs/modules/identity-management/features/admin-access.md)）。
管理の権限を持つロールは `admin`（テナント全体）と `system_admin`（制御面）の二つだけで、管理ロールの画面（[REQ-OAUTH2-004](../../docs/modules/oauth2/features/admin-access.md)）もこの二つを表示するだけである。
User の参照と更新だけを許すヘルプデスクや、監査ログを読むだけの監査担当のように、権限を絞った管理者を作れない。
そのため、限られた作業の担当者にもテナント全体の `admin` を渡すことになる。

一方、API アクセストークンには、操作ごとのスコープ（`users:read`、`groups:write` など）による判定がすでにある（[REQ-IDMANAGEMENT-025](../../docs/modules/identity-management/features/admin-access.md)）。
操作ごとに要るスコープは TypeSpec の `x-api-token-scopes` が宣言し、`backend/shared/http/support_http/admin_scope.go` が fail-closed で判定する。
セッションの経路は、約 190 か所の `RequireAdmin` 系の呼び出しで `admin` の有無だけを見ている。

範囲付きの委任（[wi-94](wi-94-delegated-administration.md)）は、この権限の集合に対象の範囲を掛け合わせる。
権限の集合を先に独立した機能として持てば、wi-94 は割り当てに範囲を足す変更に絞れる。

## 対象範囲

- テナントの管理者が、名前、説明、権限の集合からなるカスタム管理者ロールを作成、参照、更新、削除できる。権限は、`ApiTokenScope` のうち管理 API に属するスコープから選ぶ。
- カスタム管理者ロールを User と Group に割り当て、取り消せる。割り当ての効果はテナント全体に及ぶ。
- 管理者のセッションによる管理 API の要求で、`admin` を持たない User について、割り当てられたカスタム管理者ロールの権限の和集合を求め、要求先の操作の `x-api-token-scopes` と照合して認可する。
- 権限の昇格を防ぐ規則（後述の「保護する対象」）を、User、Group、割り当ての書き込みに適用する。
- ロールと割り当ての作成、更新、削除をドメインイベントとして記録する。
- 管理コンソールの管理ロールの画面で、組み込みのロールとカスタム管理者ロールを並べ、カスタム管理者ロールの作成、編集、削除と割り当ての管理を行えるようにする。

## 対象外

- 対象の範囲（Group、Application、User の属性）による絞り込み。[wi-94](wi-94-delegated-administration.md) が扱う。この項目の割り当ては常にテナント全体に効く。
- 管理者ロールの一時的な有効化。[wi-152](wi-152-just-in-time-privileged-role-activation.md) が扱う。
- 組み込みロール `admin` と `system_admin` の権限の変更。どちらも従来どおり固定である。
- スコープより細かい権限（Okta の「パスワードのリセット」のような操作単位の権限）。スコープの語彙を細かくする必要が出たら、`ApiTokenScope` の変更として別に起票する。
- `interactive_session` を宣言した操作（API アクセストークンの発行など）と、`RequireAdmin` 以外の判定（`RequireAdministrator`、`ResolveAdminActor` の後にハンドラーが独自にロールを見る判定、制御面の判定）をカスタム管理者ロールに開くこと。これらは従来どおり `admin` または `system_admin` を求める。
- カスタム管理者ロールを持つ管理者による、ロールと割り当ての管理。この項目では `admin` だけが行える。

## 設計

### 既存製品との比較

調査日は 2026-12-01 である。

| 製品 | 出典と読んだ範囲 | 権限の単位 | 割り当て | 組み込みロール | 昇格の防止 |
| --- | --- | --- | --- | --- | --- |
| Okta | help.okta.com の Custom admin roles の概要、Role permissions、Work with roles、Create a role の本文 | 領域（User、Group、Application など）ごとの名前付きの権限（「Manage users」「View users and their details」など） | 管理者（User または Group）、ロール、Resource set の三つ組の Binding。ロールは組織あたり最大 100 | 標準ロールとカスタムロールが並ぶ | ロールの作成は Super admin に限る。委任管理者の扱いは読んだ範囲に記述がない |
| Microsoft Entra ID | learn.microsoft.com の Custom roles の概要と作成手順の本文 | `microsoft.directory/users/basic/update` のような資源と操作の文字列。カスタムロールに使える権限は一部の資源に限る | 主体（User、Group、サービスプリンシパル）、ロール定義、スコープ（テナント、管理単位、個別の資源）の三つ組 | 組み込みロールは変更できない | 作成は Privileged Role Administrator に限る |
| Keycloak 26 | Server Administration Guide の fine-grained admin permissions v2、Dedicated realm admin consoles、Master realm access control。v2 の一部は要約で読んだ | `realm-management` の組み込みロール（`view-users`、`manage-users` など、資源 × 参照と管理）と、資源型ごとのスコープとポリシー | ロールの割り当てを User と Group に行う | `realm-admin` などの組み込みロール | `manage-users` を持つ管理者は、自分が持つ管理ロールしか割り当てられない。委任管理者はほかの管理者へ管理ロールを割り当てられない |

三製品とも、権限の集合（ロール）を割り当てとは別に定義し、割り当ての先に User と Group の両方を取る。
権限の粒度は、Keycloak の組み込みロールが「資源 × 参照と管理」で、IdMagic の `ApiTokenScope` と同じ粒度である。
Okta と Entra は操作により近い粒度を持つが、IdMagic でそれを採ると、操作ごとの宣言を TypeSpec に二重に持つことになる。

採る点と理由は次のとおりである。

- 権限の語彙に既存の `ApiTokenScope` を使う。操作との対応の一次情報を TypeSpec の `x-api-token-scopes` 一つに保ち、セッションとトークンの判定を一つの関数で行える。API アクセストークンの発行で管理者がすでに選んでいる語彙なので、学ぶものが増えない。
- 組み込みロールは変更できない（Entra と同じ）。`admin` を書き換えられると、全権の管理者を失う事故を作れるからである。
- ロールの作成と割り当ては `admin` に限る（Okta、Entra と同じ）。委任管理者による割り当ては、Keycloak のように「自分が持つ権限の範囲まで」の規則を要するので、範囲を持つ wi-94 の後で判断する。
- 昇格の防止は Keycloak の「委任管理者はほかの管理者へ管理ロールを割り当てられない」を採り、User と Group の書き込みにも広げる（「保護する対象」）。IdMagic ではロールが User と Group の項目であり、`users:write` と `groups:write` が `admin` の付与やメンバーの追加を含むので、割り当ての経路だけを塞いでも昇格を防げないからである。
- ロールの上限は Okta と同じテナントあたり 100 とする。

読んだ範囲に記述がなかった点は、使用中のロールの削除の扱いと、監査イベントの項目名である。
IdMagic では、割り当てのあるロールの削除を拒否する。
削除で割り当てを連鎖して消すと、一つの操作で多数の管理者の権限が黙って消え、監査で追いにくいからである。

### モデル

AccessControl モジュールが所有する。
モジュールの責務表は、すでに「管理ロール、権限、対応する HTTP 操作の表示」を AccessControl に置いている。

```go
// AdminRole はテナントのカスタム管理者ロールである。
type AdminRole struct {
    ID          AdminRoleID
    TenantID    kernel.TenantID
    Name        string   // テナント内で一意。admin と system_admin は使えない
    Description string
    Permissions []string // 管理 API の ApiTokenScope。正規化して昇順
    CreatedAt, UpdatedAt time.Time
}

// AdminRoleAssignment はロールを User または Group へ割り当てた事実である。
// wi-94 は、ここに対象の範囲を足す。
type AdminRoleAssignment struct {
    ID         AdminRoleAssignmentID
    TenantID   kernel.TenantID
    RoleID     AdminRoleID
    Principal  AssignedPrincipal // {Kind: user|group, ID}
    CreatedAt  time.Time
}

// 純粋な計算。有効な割り当ての権限の和集合を返す。
func GrantedPermissions(roles []AdminRole, assignments []AdminRoleAssignment, userID string, groupIDs []string) []string
```

User の `roles` にロール名を書き込んで割り当てる案は採らない。
ロールの文字列はテナントの業務ロールでもあるため、文字列が一致しただけで管理の権限が生じ、名前の変更で割り当てが外れる。
wi-94 が割り当てに範囲を持たせるので、割り当ては独立した記録にする。

### 認可の判定

セッションの経路の `RequireAdmin` を次の順に判定する。

1. 認証、所属テナント、有効な状態は従来どおり確かめる。
2. 実効ロールに `admin` があれば許可する。
3. なければ、要求のルートに対応する契約の操作を引き、その `x-api-token-scopes` のどれかを、割り当てから求めた権限が含めば許可する。操作がない、宣言がない、`interactive_session` だけを宣言する場合は拒否する。

3 は `requireAdminApiTokenScope` と同じ判定であり、関数を共有する。
カスタム管理者ロールの権限の和集合は、認証器が依存する `PrincipalDirectory` を広げて求める（境界の記録を参照）。

### 保護する対象

`admin` を持たない操作者は、次の書き込みを `access_denied` で拒否される。

- User または Group に `admin` か `system_admin` を新しく加える書き込み。
- 管理の権限（`admin`、`system_admin`、カスタム管理者ロールの割り当て）を持つ User の更新、無効化、削除、資格情報の操作。
- 管理の権限を与える Group（`admin` か `system_admin` を持つ、またはカスタム管理者ロールを割り当てた Group）の更新、削除、メンバーの追加と削除。

判定はユースケースの境界に置く（[REQ-IDMANAGEMENT-032](../../docs/modules/identity-management/features/roles.md) と同じ理由で、CSV の適用も通るようにする）。
CSV の適用では、保護する対象に当たる行を `rejected` にする。

### 境界の判断の記録

- 入力：[境界を選ぶ判断手順](../../docs/design/application/design-guidelines.md#境界を選ぶ判断手順)、[モジュールの責務](../../docs/modules/README.md#モジュール)、[依存規則](../../docs/design/application/backend.md#モジュール間の依存規則)。
- 変わる境界：AccessControl に新しいテーブル（`admin_roles`、`admin_role_assignments`）を足す。認証器の `PrincipalDirectory`（実装は `backend/idmanagement/internal/deps_http/principals.go`）が、カスタム管理者ロールの権限を AccessControl の公開ポートから読む。IdManagement の User と Group の書き込みが、保護する対象の判定のために割り当ての有無を AccessControl の公開ポートから読む。
- 候補 A（採用）：ロールと割り当てを AccessControl が所有し、IdManagement が `backend/accesscontrol/ports` の読み取りのポートに依存する。管理ロールの表示の責務がすでに AccessControl にあり、wi-94 の範囲の判定も認可の関心として同じ場所に置ける。
- 候補 B：IdManagement が所有する。User と Group の書き込みの判定は局所で済むが、IdManagement の責務（主体の状態）に認可の定義が混ざり、管理ロールの表示と割り当てが別のモジュールに分かれる。
- 候補 C：`support_http` の認証器が直接テーブルを読む。共有層がテーブル所有者になり、依存規則に反する。
- 変更シナリオの波及：wi-94 の範囲の追加は A では AccessControl の割り当てと判定に閉じる。B では IdManagement の外の Application の範囲を IdManagement が知ることになる。
- 残る仮定：IdManagement から AccessControl への依存が循環しない。着手時に `mise run check-boundaries` で確かめる。

## 計画

保護する対象の三つの規則と、割り当てのあるロールの削除を拒否することは、2026-12-01 に利用者が確認した。

1. `spec-change` で、AccessControl にカスタム管理者ロールの機能仕様（作成、更新、削除、割り当て、上限、名前の規則、削除の拒否、イベント）を書き、REQ-IDMANAGEMENT-014 を「`admin` か、操作の宣言を満たすカスタム管理者ロールの権限」に改め、保護する対象を REQ-IDMANAGEMENT-032 の近くに足し、REQ-OAUTH2-004 にカスタム管理者ロールの表示を足す。TypeSpec に管理 API を足す。
2. ドメイン（名前と権限の正規化、和集合）と保存先（メモリと PostgreSQL）。
3. 認可の判定の共有と `RequireAdmin` の変更。
4. 保護する対象の判定を User、Group、CSV の書き込みへ。
5. 管理 API と管理コンソール。

未解決の問い：権限の選択肢から外すスコープの一覧（`tenants:*`、`scim:*`、`account:*`、`agent-observations:import` を外す案）を `spec-change` で確定する。

## タスク

- [ ] T001 [Spec] 仕様と TypeSpec を更新する。
- [ ] T002 [Acceptance] カスタム管理者ロールを割り当てた User が、権限に含む操作だけを呼べることを受け入れの RED で確認する。
- [ ] T003 [Domain] 正規化と和集合。
- [ ] T004 [Adapters] メモリと PostgreSQL の保存先と共有契約のテスト。
- [ ] T005 [App] `RequireAdmin` の判定と保護する対象。
- [ ] T006 [UI] 管理ロールの画面の作成、編集、削除、割り当て。
- [ ] T007 [Verify] 変更を検証する。

## 検証

- カスタム管理者ロールの権限に含む操作が成功し、含まない操作と `interactive_session` の操作が 403 になる受け入れのテスト。
- `admin` を持たない操作者による保護する対象への書き込みが拒否されるテスト（管理 API と CSV の両方）。
- `mise run check-boundaries`、`mise run test-ui-e2e-file`（管理ロールの画面）、`mise run verify`。

## リスク

認可の判定を緩める変更であり、判定の誤りは権限の外の操作を許す。
権限の判定は TypeSpec の宣言を読む既存の fail-closed の関数に寄せ、宣言のない操作は拒否する。
昇格の経路（`admin` の付与、管理者の資格情報の操作、管理の権限を与える Group への参加）は保護する対象として拒否し、各経路をテストで固定する。
