# 全体の標準仕様

プロダクト全体が従う外部規範を宣言する。ここに置くのは、二つ以上のモジュールが同じ従い方をしなければならず、モジュールごとに違う従い方をすることが選択ではなく欠陥であるものだけである。1 つのモジュールが単独で満たす規範（OAuth 2.0 と OIDC、SAML 2.0、SCIM 2.0、WS-Federation、SSF）は、そのモジュールの `standards.md` で宣言する。

`Statement` はプロダクトが何をするかを書き、標準の側の義務を要約しない。各行の規範 ID は、プロダクトのテストから名指しする。名指しの場所はテスト名に限らず、テストファイルの中であればよい。テストが名指していない行は `mise run check-spec` が拒否する。免除の一覧は無い。この規則は各モジュールの `standards.md` にも同じく効く。

## Web Content Accessibility Guidelines 2.2

W3C Recommendation — https://www.w3.org/TR/WCAG22/

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| WCAG22-KEYBOARD | required | MUST | すべての認証操作をキーボードだけで完了可能にする。 |
| WCAG22-FOCUS | required | MUST | フォーカスを視認可能にし重要な要素が完全に隠れないようにする。 |
| WCAG22-LABELS-ERRORS | required | MUST | 入力にラベルを付け、エラーをテキストで識別して修正方法を示す。 |
| WCAG22-STATUS | required | MUST | 認証結果や送信エラーをフォーカス移動なしに支援技術へ通知する。 |

## General Data Protection Regulation

Regulation (EU) 2016/679 — https://eur-lex.europa.eu/eli/reg/2016/679/oj

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| GDPR-CONSENT-WITHDRAWAL | required | MUST | ResourceOwner が同意を撤回でき、撤回後の新規発行には利用しない。`Consent` と `ConsentLifecycle` は OAuth2 Context が担う。 |
| GDPR-ERASURE | required | MUST | 稼働中のデータベースの PII の消去を、IdManagement の UserLifecycle Purge 遷移と Authentication の資格情報破棄が担う。バックアップからの復元不能は保証しない。 |
| GDPR-PROCESSING-RECORDS | required | MUST | セキュリティおよび認可イベントの監査記録を定義済みの期間保持する。保持期間は Audit Context が定める。 |

`GDPR-ERASURE` は製品の削除機能が担う範囲を示し、GDPR 準拠の完了を宣言するものではない。
削除予約の猶予期間と成果物の保持期間は各機能仕様が定め、製品共通の消去期限は定義していない。
バックアップの保持と復元時の消去の扱いは、[データライフサイクル設計](../design/data/lifecycle.md#バックアップとの相互作用)が定める。

## OpenAPI Specification 3.1.1

OpenAPI Initiative Specification — https://spec.openapis.org/oas/v3.1.1.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| OPENAPI31-OPERATION-ID | required | MUST | 生成する単一の OpenAPI 文書では、すべての operation に文書内で一意の `operationId` を与える。 |
