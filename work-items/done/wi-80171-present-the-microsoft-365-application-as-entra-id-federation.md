---
status: completed
---

# Microsoft 365 のアプリを Microsoft Entra ID の連携として示し、登録から割り当ての選択を外す

REQ-APPLICATION-019 を変え、Entra のテナント ID だけで登録できるようにした（`assignments` は任意で、省略と空の配列は割り当てのないアプリを作る）。
TypeSpec の `Microsoft365ApplicationRequest.assignments` から `@minItems(1)` を外した。
REQ-FRONTEND-006 に、作成の画面の入口、テナント ID だけの登録の画面、種別「Microsoft Entra ID」、割り当てのないアプリの詳細とドメインの詳細での警告を足した。
画面は登録の URL とページ ID を `/admin/applications/entra-id/new`、`admin-entra-id-register` に改め、利用者とグループの全件の読み込みをやめ、連携の節から「再読み込み」を外して署名鍵をテナント ID の横に置いた。
規範の文書、TypeSpec の説明、runbook の呼び名を「Microsoft Entra ID のアプリ」に改めた（REQ-APPLICATION-007、REQ-WSFEDERATION-001〜004 ほかは呼び名だけの変更）。
判断：締め出しの危険は適用の時点にあるので、サーバーでの拒否ではなく適用の手順を示す画面で警告する。公開 API の経路、操作 ID、コードの識別子と、登録で作るアプリの既定の名前（ポータルで Microsoft 365 を開く「Microsoft 365」）は変えていない。
