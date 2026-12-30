# UI ページ

この文書は、利用者の作業で分類したページ設計の入口を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

## 個別ページの読み方

個別ページには、そのページに固有の内容だけを示す。共通の内容は次の場所で読む。

- 利用者と利用条件は、[領域](#領域)の索引が示す。
- 状態の名前と表示の仕方は、[共通の UI 設計](../../design/application/user-interface.md#表示状態)が定める。
- 入力項目は実装の画面が持つ。受理範囲は API 契約と[検証の分担](../../design/application/user-interface.md#検証の分担)が定める。
- 操作の表に列がなければ、どの操作もデフォルトの値を取る。

| 列 | デフォルトの値 |
| --- | --- |
| 起点 | `ready` の状態 |
| 条件 | 常時 |
| API | なし。UI の中で完結する |
| データ | ページ内を更新する操作は対象の識別子と操作の入力値、ほかのページへ移る操作はなし |

到達先に状態がなければ、`ready` へ移る。

## 主担当のモジュール

| モジュール | ページ数 |
| --- | --- |
| [ApiTokens](../../modules/api-tokens/pages/README.md) | 4 |
| [Application](../../modules/application/pages/README.md) | 7 |
| [Audit](../../modules/audit/pages/README.md) | 2 |
| [Authentication](../../modules/authentication/pages/README.md) | 14 |
| [DataKeys](../../modules/data-keys/pages/README.md) | 1 |
| [Frontend](../../modules/frontend/pages/README.md) | 5 |
| [IdManagement](../../modules/identity-management/pages/README.md) | 28 |
| [Jobs](../../modules/jobs/pages/README.md) | 2 |
| [OAuth2](../../modules/oauth2/pages/README.md) | 13 |
| [Provisioning](../../modules/provisioning/pages/README.md) | 2 |
| [Saml](../../modules/saml/pages/README.md) | 4 |
| [SigningKeys](../../modules/signing-keys/pages/README.md) | 3 |
| [Sourcing](../../modules/sourcing/pages/README.md) | 4 |
| [Tenancy](../../modules/tenancy/pages/README.md) | 11 |
| [WorkloadIdentity](../../modules/workloadidentity/pages/README.md) | 6 |
| [WsFederation](../../modules/ws-federation/pages/README.md) | 4 |

## 領域

| 領域 | カテゴリ | ページ数 |
| --- | --- | --- |
| [認証](authentication/README.md) | サインイン、アカウント復旧、入口と共通表示、プロフィール、同意と承認 | 12 |
| [アカウントポータル](account/README.md) | API トークン、アプリケーション、セキュリティ、入口と共通表示、プロフィール、同意と承認 | 13 |
| [管理コンソール](admin/README.md) | API トークン、セキュリティ、アプリケーション、監査、フェデレーション、入口と共通表示、Agent 管理、ユーザー管理、グループ管理、ジョブ、同意と承認、認可、プロビジョニング、鍵、ディレクトリ連携、設定、ワークロード ID 発行元 | 75 |
| [システムコンソール](system/README.md) | 監査、鍵、ジョブ、テナント | 10 |

## 共通の設計

- [UI の共通規則](../../design/application/user-interface.md)
- [フロントエンド設計](../../design/application/frontend.md)
- [共通表示と外部の到達先](../../modules/frontend/pages/shared.md)
