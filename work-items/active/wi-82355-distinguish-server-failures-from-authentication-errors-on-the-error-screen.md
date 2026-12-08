---
status: pending
authors: ["tn"]
risk: low
reversibility: reversible
created_at: 2026-12-08
priority: p1
group: frontend-ui
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/frontend/features/hosted-ui.md, requirement: REQ-SYSTEM-015 }
---

# ルーターのエラー画面で、サーバーの失敗と権限の不足を認証の失敗として表示しない

## 動機

ルーターのエラー画面（`frontend/src/router.tsx` の `ErrorScreen`）は、`AuthenticationAPIError` のすべてを「認証を続行できません」と表示し、ポータルの画面では再ログインへ誘導する。
`AuthenticationAPIError` は名前に反して API の失敗全般の型であり、`responseAPIError` は 500 などのサーバーエラー、403、404 もこの型で返す（`frontend/src/api/core.ts`）。
エラー画面が別に扱うのは、この型でない描画の失敗だけである（`pageFailedTitle`）。
`frontend/src/router.test.tsx` は、描画の失敗と `UnauthenticatedError` の二つだけを検査している。

2026-12-08 に wi-59368 の確認中、`ListGroupsByUsers` の SQL の不具合で `/admin/users` の読み込みが 500 になり、利用者には認証の失敗として見えた。
利用者は原因を認証の設定やセッションに求めて再ログインを試すが、サーバーの失敗は再ログインでは直らない。
[UI 設計の表示状態](../../docs/design/application/user-interface.md#表示状態)は失敗を成功のように見せないことを求めるが、失敗の種類を取り違えて見せることも同じく利用者を誤らせる。

優先度は p1 にした。
利用者が誤った結果（サーバーの失敗に対する認証の失敗の案内と再ログインの誘導）を受け取る欠陥であり（利用者への影響、確かめた事実）、同じ画面を経由するすべての読み込みの失敗に当たる（共通原因の除去）。
同じグループの wi-59368 は画面の見た目の改善であり、こちらは表示の誤りなので先に扱う。
エラーの種類ごとの表示を別の部品で直す項目が起票されたら、分担を見直す。

## 対象範囲

- `ErrorScreen` が、未認証（`UnauthenticatedError`）、ログイン要求の期限切れ、それ以外の認証フローの失敗を、権限の不足（403）、見つからない（404）、サーバーの失敗（5xx）、ネットワークの失敗と区別して表示する。
- 再ログインの導線は、再ログインで回復できる種類にだけ出す。
- 区別に要る HTTP の状態を、`responseAPIError` が返すエラーから読めるようにする（本文の `status` に頼らず、応答の状態を保持する）。
- `router.test.tsx` に、種類ごとの表示と、再ログインの導線を出さないことを検査する例を足す。
- [UI 設計の表示状態](../../docs/design/application/user-interface.md#表示状態)の「エラー（画面を表示できない）」の行と、[共通の画面](../../docs/modules/frontend/pages/shared.md)の共通エラー表示を、種類ごとの表示に合わせて書き直す。

## 対象外

- `AuthenticationAPIError` の改名と、それを参照する画面ごとの `catch` の書き換え。型の意味を表示で区別できれば足り、改名は振る舞いを変えない構造変更として別にする。
- 画面内の操作の失敗の表示（共通の持続するメッセージ表示）。ルーターのエラー画面だけを扱う。
- 401 からの再認可の手順（REQ-SYSTEM-015）。既存の振る舞いを保つ。

## 設計

### 判断

エラー画面は、エラーの型と HTTP の状態で表示を選ぶ。

| 種類 | 判定 | 表示 | 導線 |
| --- | --- | --- | --- |
| 描画の失敗 | `AuthenticationAPIError` でない | この画面を表示できません（既存） | なし（既存） |
| 未認証 | `UnauthenticatedError`、または 401 | 認証を続行できません | 再ログイン（既存） |
| ログイン要求の期限切れ | 既存の `transaction` の判定 | ログイン要求の期限切れ（既存） | ポータルと管理コンソール（既存） |
| 権限の不足 | 403（ステップアップの要求を除く） | T001 で決める | T001 で決める |
| 見つからない | 404 | T001 で決める | T001 で決める |
| サーバーの失敗 | 5xx | この画面を表示できません。時間をおいて再試行を促す | 再読み込み。再ログインは出さない |
| ネットワークの失敗 | 応答がない | T001 で決める | 再読み込み |

ログイン画面のように、認証フローの API が 4xx で返す失敗は、従来どおり認証の失敗として表示する。
認証フローとそれ以外の API の失敗は、状態だけでは分けられないので、T001 で判定の入力（呼び出した経路、エラーコード）を決める。

### 採らなかった案

- 本文の `status`（RFC 9457 の `status`）で判定する：本文を返さないプロキシやゲートウェイの 502、504 を区別できないので、応答の状態を使う。
- 5xx の場合も一律に再ログインを出す：サーバーの失敗は再ログインで直らず、利用者を誤った原因へ向かわせる。

### 未解決の問い

- 403 と 404 の画面の表示と導線。同種の製品（Microsoft Entra 管理センター、Okta 管理コンソール、Google Admin コンソール、Keycloak 管理コンソール）の扱いを T001 で調べ、[同種の製品の参照](../../docs/development/specification-first-workflow.md#同種の製品の参照)の形式で設計に書いてから決める。
- 認証フローの API の失敗と管理 API の失敗を分ける判定の入力。

## 計画

1. T001 で同種の製品を調べ、未解決の問いを決める。
2. `spec-change` で REQ-SYSTEM-015 の隣に、エラー画面の種類ごとの表示の要件を書く。
3. `router.test.tsx` で種類ごとの RED を確かめ、`ErrorScreen` と `responseAPIError` を直す。

## タスク

- [ ] T001 [Research] 同種の製品のエラー画面の扱いを調べ、403、404、ネットワークの失敗の表示と、認証フローの失敗の判定を決めて設計に書く。
- [ ] T002 [Spec] エラー画面の種類ごとの表示の要件を書き、UI 設計の表示状態と共通の画面の行を書き直す。
- [ ] T003 [UI] `router.test.tsx` で 5xx、403、404、ネットワークの失敗の RED を確かめ、`ErrorScreen` を直す。
- [ ] T004 [Verify] 変更を検証する。

## 検証

- `mise run test-ui-unit-file -- src/router.test.tsx`：種類ごとの表示と、再ログインの導線の有無を検査する。
- `mise run test-ui-e2e-file -- tests/e2e/admin-session-recovery.spec.ts`：401 からの再認可が保たれることを実ブラウザーで確かめる。
- `mise run verify-ui`

## リスク

- 認証フローの失敗を認証以外として表示すると、ログインの途中の利用者が回復の導線を失う。既存の認証フローの失敗の表示を、テストで固定してから判定を変える。
