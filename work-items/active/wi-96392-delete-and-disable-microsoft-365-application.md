---
status: pending
authors: ["tn"]
risk: medium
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

# 連携したドメインを外した Microsoft 365 のアプリを削除でき、削除できない理由を画面で示す

## 動機

REQ-APPLICATION-019 は、Entra の RP に関連付いた Microsoft 365 のアプリの汎用の削除を 409 で拒否する。
アプリが消えるのは、最後のドメインの連携を解除したときだけである。 [アプリの削除の拒否](../../backend/applicationcatalog/internal/handlers_http/admin_application_handler.go)
管理者が画面で操作すると、一度作ったアプリを削除する手段がないように見える（2026-12-05）。

[[wi-30759-one-microsoft-365-application-per-entra-tenant]] は、アプリが連携を所有するモデルを採り、連携したドメインが残る間はアプリを削除できず、最後のドメインを外してもアプリを残すと決めた。
この項目は、その削除と無効化の操作を画面と API で使える形にする。

既存の機能に欠けた操作の補完なので p2 とする。

## 対象範囲

- 連携したドメインがない Microsoft 365 のアプリを、汎用のアプリの削除で削除できるようにする。割り当て、ポリシー、アイコン、使用量を同じ確定で削除する（REQ-APPLICATION-018 と同じ）。
- ドメインが残る間の削除を 409 で拒否し、画面で、先にドメインの解除（切り戻しの確認を含む）が必要なことと、解除の画面への入口を示す。
- 一時的に止めたい場合の手段として、既存の無効化（全員のサインインの拒否）を同じ画面で案内する。

## 対象外

- モデルの変更、アプリごとのエンドポイント、最後のドメインの解除でアプリを残す変更。[[wi-30759-one-microsoft-365-application-per-entra-tenant]] が扱う。
- 連携を残したままアプリだけを削除する操作。アクセスの制限が外れて連携したドメインの全員がサインインできるようになり、Okta も避けている状態なので提供しない。
- 画面の整理。[[wi-63948-tidy-entra-federation-setup-and-detail-screens]] が扱った。

## 設計

ドメインの有無の判定は、アプリの削除の確定の中で、アプリの連携の行を固定して読み直して行う。
削除の判定と並行するドメインの追加が、削除したアプリにドメインを残さないようにするためである。

## 計画

[[wi-30759-one-microsoft-365-application-per-entra-tenant]] の完了の後に着手する。

## タスク

- [ ] T001 [Spec] 削除の条件と拒否を仕様に書く。
- [ ] T002 [App] 削除の判定を確定の中で行う。
- [ ] T003 [UI] 削除できない理由と解除への入口、無効化の案内を示す。
- [ ] T004 [Verify] 変更を検証する。

## 検証

- ドメインが残るアプリの削除が 409 で、アプリ、割り当て、連携が変わらないことと、ドメインを外した後の削除で関連状態が消えることを HTTP の統合テストで確かめる。

## リスク

削除の判定とドメインの追加が競合すると、削除したアプリの連携が残り、利用者がサインインの行き場を失う。
判定を確定の中で行い、競合のテストを置く。
