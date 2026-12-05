---
status: completed
---

# よく使う SaaS の統合テンプレートから Application を作成できるようにする

REQ-APPLICATION-020（統合テンプレートのカタログの一覧）と REQ-APPLICATION-021（テンプレートと連携先の値からの SAML のアプリケーションの作成）を足し、TypeSpec に `ListApplicationTemplates`（`GET /api/admin/v1/application-templates`）と `CreateApplicationFromTemplate`（`POST /api/admin/v1/applications/from-template`）とそのモデルを加えた。
REQ-APPLICATION-004 の `applications:read` の参照の対象にカタログを加え、REQ-FRONTEND-006 の作成の画面の Microsoft Entra ID の入口をカタログの一項目に改めた。
画面の宣言に `admin-application-template-create`（`/admin/applications/templates/$templateId/new`）を足した。
カタログは ApplicationCatalog が埋め込む一項目一 JSON の静的なデータで、最初の項目は GitHub Enterprise Cloud（組織）、Atlassian Cloud、AWS IAM Identity Center と、専用の登録を持つ Microsoft Entra ID である。
テンプレートはすべて公式の文書だけで確かめた `documentation` で、実際の連携先では確かめていない。
判断：Microsoft Entra ID は予約した realm と専用の登録を持つので、テンプレートとして展開せず入口だけを置く。
クレームの開示は Saml の作成入力（`Rules`）に含めて SP と同じ保存で確定し、Entra の作成後に設定する二段階は採らない。
汎用の作成の HTTP 契約は変えていない。
由来のテンプレートの記録は wi-58403 へ分け、OIDC のテンプレート、ロゴの同梱、SCIM の既定値、検索と分類は対象外とした。
Slack、Zoom、Salesforce は公式の文書を取得できず見送った。
