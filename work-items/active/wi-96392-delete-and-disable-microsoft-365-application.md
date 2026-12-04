---
status: pending
authors: ["tn"]
risk: high
reversibility: reversible
created_at: 2026-12-05
priority: p2
group: directory-and-entra
depends_on: [wi-30759-one-microsoft-365-application-per-entra-tenant]
change_kind: feature
affected_spec:
  - { path: docs/modules/application/features/catalog.md, requirement: REQ-APPLICATION-019 }
  - { path: docs/modules/application/features/catalog.md, requirement: REQ-APPLICATION-018 }
  - { path: docs/modules/ws-federation/features/relying-party.md, requirement: REQ-WSFEDERATION-001 }
---

# Microsoft 365 のアプリを、連携への影響を確認してから削除または無効化できるようにする

## 動機

REQ-APPLICATION-019 は、Entra の RP に関連付いた Microsoft 365 のアプリの汎用の削除を 409 で拒否する。
アプリが消えるのは、最後のドメインの連携を解除したときだけである。 [アプリの削除の拒否](../../backend/applicationcatalog/internal/handlers_http/admin_application_handler.go)
管理者が画面で操作すると、一度作ったアプリを削除する手段がないように見える（2026-12-05）。

既存の機能に欠けた操作の補完なので p2 とする。

## 対象範囲

- [[wi-30759-one-microsoft-365-application-per-entra-tenant]] が決めたモデルに従って、Microsoft 365 のアプリの削除と無効化の結果を定める。
  - アプリが連携を所有するモデルなら、削除は所有するドメインの解除（切り戻しの確認を含む）と同じ確定で行う。
  - 連携にアプリを関連付けるモデルなら、削除はアプリと割り当てとポリシーを消し、連携を残す。その場合、割り当てによる制限がなくなり、連携したドメインの全員がサインインできるようになることを確認させる。
- 削除の前に、影響（サインインできる利用者の変化、連携の残否）を画面で示し、確認を求める。
- 管理発行の API アクセストークンでの削除に、連携の変更の権限（`wsfed:write`）も求めるかを決める。

## 対象外

- モデルの判断そのもの。[[wi-30759-one-microsoft-365-application-per-entra-tenant]] が扱う。
- 画面の整理。[[wi-63948-tidy-entra-federation-setup-and-detail-screens]] が扱う。

## 設計

モデルの判断の後に書く。
アプリの無効化（`disabled`）は既にあり、全員のサインインを拒否する。
削除と無効化のどちらを主な操作として案内するかも、モデルの判断に合わせて決める。

## 計画

[[wi-30759-one-microsoft-365-application-per-entra-tenant]] の判断の後に着手する。

## タスク

- [ ] T001 [Spec] 削除と無効化の結果を仕様に書く。
- [ ] T002 [App] 削除の操作と確定を実装する。
- [ ] T003 [UI] 影響の表示と確認を実装する。
- [ ] T004 [Verify] 変更を検証する。

## 検証

- 削除の後の Entra のサインインの可否を、HTTP の統合テストで確かめる。
- 削除が失敗した場合に、アプリ、割り当て、RP が変わらないことを確かめる。

## リスク

連携を残してアプリを消すと、アクセスの制限が外れてサインインできる利用者が広がる。
確認と権限の要求で、意図しない拡大を防ぐ。
