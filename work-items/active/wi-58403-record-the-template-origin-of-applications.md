---
depends_on: [wi-72-application-integration-template-catalog]
status: pending
authors: ["tn"]
risk: medium
created_at: 2026-12-05
priority: p3
group: federation-protocols
change_kind: feature
affected_spec:
  - { path: docs/modules/application/features/catalog.md, requirement: REQ-APPLICATION-007 }
---

# 作成したアプリに由来の統合テンプレートを記録する

## 動機

[wi-72](../done/wi-72-application-integration-template-catalog.md) は、同梱の統合テンプレートから SAML のアプリを作る操作を加える。
ただし作成したアプリは、どのテンプレートから作ったかを保存しない（2026-12-05 時点の `Application` の型と `applications` テーブルに該当する項目がない）。
そのため、管理者は一覧と詳細で、アプリがテンプレートの既定値に基づくことや、その既定値をいつ何で確かめたかを知れない。
将来テンプレートが変わったときに、影響するアプリを探す手掛かりもない。

Microsoft Entra ID のアプリケーションテンプレートは、作成したアプリとサービスプリンシパルに `applicationTemplateId` を残す（[instantiate](https://learn.microsoft.com/en-us/graph/api/applicationtemplate-instantiate?view=graph-rest-1.0) の応答の例、2026-12-05 に本文を読んだ）。

wi-72 から分けた理由は、この変更が Application の保存の移行を伴い、カタログの一覧と作成とは独立して受け入れられるためである。

## 対象範囲

- Application にテンプレートの ID を任意の項目として保存する。テンプレートからの作成（wi-72 の REQ-APPLICATION-021）だけが設定し、作成の後に変えない。
- 管理の一覧と詳細の応答に由来の ID を加え、管理コンソールの詳細にテンプレートの名前、確認日、確認の方法を示す。
- `applications` テーブルへの列の追加、sqlc のクエリ、メモリーと PostgreSQL の共有契約。

## 対象外

- テンプレートの更新を作成済みのアプリへ反映すること、更新の通知。
- 既存のアプリへ由来を遡って付けること。

## 設計

未解決の問いは次の二つである。

- Microsoft Entra ID のアプリにも由来（`microsoft-entra-id`）を付けるか。付けると、一覧の「Microsoft Entra ID」の表示を由来から作れる。しかし種別の判定は WsFederation が予約した realm によるので、情報源が二つになる。
- カタログから消えた ID を由来に持つアプリを、詳細でどう示すか。wi-72 はカタログの `id` の消失を検査で防ぐが、将来の廃止の印の扱いと合わせて決める。

## 検証

- 受け入れ：テンプレートから作ったアプリの取得と一覧が由来の ID を返し、汎用の作成で作ったアプリは返さない。
- アダプター：メモリーと PostgreSQL の共有契約で、由来の保存と読み出しが一致する。
- `mise run verify`

## リスク

由来の ID は API で返すので、公開した後はカタログの `id` を改名できなくなる。
