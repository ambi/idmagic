---
status: pending
authors: ["tn"]
risk: low
reversibility: reversible
created_at: 2026-12-08
priority: p2
group: frontend-ui
depends_on: []
change_kind: feature
affected_spec:
  - { path: docs/modules/tenancy/features/branding.md, requirement: REQ-TENANCY-004 }
  - { path: docs/modules/tenancy/features/branding.md, requirement: REQ-TENANCY-033 }
  - { path: docs/modules/frontend/features/hosted-ui.md, requirement: REQ-FRONTEND-005 }
---

# テナントがアップロードしたファビコンを、そのテナントの画面のブラウザーのタブに表示する

## 動機

テナント管理者はブランド設定の画面でファビコンをアップロードでき、Tenancy は `favicon_url` を保存して `GET /api/branding` と管理 API で返す（REQ-TENANCY-033）。
しかし、フロントエンドは `favicon_url` を読まず、どの画面もファビコンを替えない（2026-12-08 に `rg favicon frontend/src` で確認。参照はブランド設定のタブの入力欄だけ）。
ブランド設定の画面はファビコンの欄に「ブラウザタブに表示されます」と案内しているので、管理者は案内どおりの結果を得られない。
画面の文書は `frontend/index.html` の `<link rel="icon" href="/idmagic-mark.svg">`（[wi-39771](../done/wi-39771-design-original-product-mark.md)）を宣言し、すべての画面が IdMagic のデフォルトのファビコンを表示する。

優先度は、グループ `frontend-ui` の基準の p2 とした。
効果は、アップロードという既存の操作が案内どおりの結果を出すことで、事実として確かめた。
管理者はファビコンを設定する目的を今は果たせない。
工数はフロントエンドの小さな追加にとどまる。
同じグループの [wi-59368](../done/wi-59368-polish-admin-and-sign-in-ui-findings.md)（p2）とは画面の範囲が重なるが、扱う不具合が別で、どちらを先にしても互いの効果を変えない。
ファビコンの欄を当面使わせない判断（欄を隠す）になったら p3 に下げる。

## 対象範囲

- ログイン、同意、デバイス、アカウントの画面（`AuthShell`、`AccountShell`）と、テナントの管理コンソール（`AdminShell`）で、テナントのファビコンを文書の `<link rel="icon">` に反映する。
- ファビコンが未設定、取得前、取得失敗、読み込み失敗、または安全でない URL のときは、IdMagic のデフォルト（`/idmagic-mark.svg`）を使う。
- 管理コンソールで realm を切り替えたとき、前の realm のファビコンを残さない。
- 仕様の要件に、ファビコンを表示する画面とデフォルトへ戻る条件を加える。

## 対象外

- システムコンソール。REQ-FRONTEND-005 のとおり、テナントのテーマを適用せず IdMagic のデフォルトを使う。
- ファビコンの受け付ける形式と寸法の変更（ICO、SVG の受け付け、複数の寸法）。REQ-TENANCY-033 のままにする。
- 明暗のテーマごとのファビコン。
- サーバーが HTML にファビコンを埋め込む方式。設計を参照。
- ロゴの表示の不具合。wi-59368 が扱う。

## 設計

### 既存製品との比較

調査日は 2026-12-08。公式文書の本文を読んだ（[wi-39771](../done/wi-39771-design-original-product-mark.md) の調査と同じ範囲）。

| 製品 | ファビコンの扱い | 出典 |
| --- | --- | --- |
| authentik | ブランドのファビコンを、ロゴと別の設定として持ち、ブラウザーのタブに表示する。 | [Brands](https://docs.goauthentik.io/brands/) |
| Keycloak | テーマの `favicons` で差し替え、realm はログインのテーマを選んで適用する。 | [Themes](https://www.keycloak.org/ui-customization/themes) |

どちらもテナント（ブランド、realm）の設定でブラウザーのタブのファビコンを替え、設定がなければ製品のファビコンを使う。
IdMagic も同じ扱いにする。
Keycloak はテーマの単位でログイン画面だけに適用するが、IdMagic のブランド設定は管理コンソールのロゴと配色にも適用する（REQ-FRONTEND-005）ので、ファビコンも管理コンソールへ適用する。

### 方式

画面は静的な `index.html` から始まる SPA で、Caddy が配信する。
HTML を返す時点ではテナントのブランド設定を引けないので、サーバーが `<link rel="icon">` を埋め込む方式は採らない。
各シェルがブランド設定を取得した後に、文書の `<link rel="icon">` の `href` を書き換える。

- 書き換えは一つのフックに集め、シェルからはブランド設定の `favicon_url` を渡すだけにする。
- URL は `safeTenantBrandingAssetURL` で検査し、同じ origin の realm 配下の資産だけを使う。
- テナントのファビコンは PNG、JPEG、WebP、GIF なので、`type` 属性を外すか画像の種別に合わせる。デフォルトに戻すときは `image/svg+xml` に戻す。
- 読み込みの失敗は `<link>` からは観測できないので、画像として先に読み込み、成功したときだけ `href` を替える。
- シェルを離れたときと realm を替えたときは、デフォルトに戻す。

## 計画

1. `spec-change` で REQ-TENANCY-004 と REQ-FRONTEND-005 に、ファビコンを表示する画面とデフォルトへ戻る条件を加える。
2. フックを作り、三つのシェルに組み込む。

## タスク

- [ ] T001 [Spec] 要件にファビコンの表示とデフォルトへ戻る条件を加える。
- [ ] T002 [UI] ファビコンを書き換えるフックを作り、`AuthShell`、`AccountShell`、`AdminShell` に組み込む。
- [ ] T003 [Verify] 変更を検証する。

## 検証

- `mise run test-ui-unit`：テナントのファビコンへの書き換え、未設定、安全でない URL、読み込み失敗、realm の切り替えでのデフォルトへの復帰を固定する。
- `mise run test-ui-e2e-file -- tests/e2e/admin-branding.spec.ts`：アップロードしたファビコンがログイン画面の文書に反映されることを確かめる。

## リスク

ブラウザーはファビコンをキャッシュするので、`href` を替えてもタブの表示がすぐに変わらないことがある。
URL はアップロードごとに新しい ID になるので、内容の更新はキャッシュに妨げられない。
