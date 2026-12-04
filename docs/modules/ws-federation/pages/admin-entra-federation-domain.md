# ドメインの詳細

この文書は、ドメインの詳細の操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[WsFederation](../README.md) / [ページ一覧](README.md) / ドメインの詳細

分類：[管理コンソール](../../../design/application/pages/admin/README.md) / [フェデレーション](../../../design/application/pages/admin/federation/README.md)

`admin-entra-federation-domain`　`/admin/federation/entra/$domain`

設定を適用し、確認ファイルを照合してサインインを確認する

| 項目 | 内容 |
| --- | --- |
| 主担当 | [WsFederation](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | Microsoft Entra ID 連携 |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | 連携の状態と次の操作、適用用と確認専用のスクリプトのコピー、確認ファイルの取り込み、Microsoft 365 アプリの登録と適用されるアクセス条件、解除時の切り戻しと影響の確認 |

利用手順は[WsFederation のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| registerApp | ready | 割り当てを確認して登録 | 常時 | IdMagic.Application.Operations.RegisterMicrosoft365Application | 登録したアプリへのリンクを表示する | [ドメインの詳細](admin-entra-federation-domain.md) / ready | 対象の識別子と操作の入力値 |
| application | ready | Microsoft 365 アプリを開く | 常時 | UI 内の操作 | 移動先を表示する | [アプリケーション詳細](../../application/pages/admin-application-detail.md) / ready | なし |
| record | ready | 観測結果を記録 | 常時 | IdMagic.WsFederation.Operations.RecordEntraFederationObservation | 信頼情報の照合結果を更新する | [ドメインの詳細](admin-entra-federation-domain.md) / ready | 対象の識別子と操作の入力値 |
| edit | ready | 編集 | 常時 | UI 内の操作 | 移動先を表示する | [Entra ドメインを編集](admin-entra-federation-edit.md) / ready | なし |
| remove | ready | 登録解除を確認 | 解除が成功 | IdMagic.WsFederation.Operations.RemoveEntraFederationDomain | 一覧へ戻る | [Microsoft Entra ID 連携](admin-entra-federation.md) / ready | なし |
| keys | ready | 署名鍵を管理 | 常時 | UI 内の操作 | 移動先を表示する | [XML フェデレーションの署名鍵](../../signing-keys/pages/admin-xml-federation-key.md) / ready | なし |
| back | ready | 戻る | 常時 | UI 内の操作 | 移動先を表示する | [Microsoft Entra ID 連携](admin-entra-federation.md) / ready | なし |

## 表示状態

| 状態 | 表示 |
| --- | --- |
| ready | 取得した内容を表示する。 |
| loading | ページ移動中は直前の表示を保つ。初回の取得はルーターが扱う。 |
| error | 表示できなければ共通エラーを表示し、操作失敗は操作の近くに残す。 |
| forbidden | 権限不足を表示し、未反映の状態を保つ。 |
| expired | 認証が必要なページでは再認可し、復帰できなければログインへ移る。 |
| success | 成功した操作を一度通知し、表示内容を再取得する。 |
| invalid | 入力不備の表示は共通フォーム規則に従う。項目ごとの規則は別に定義する。 |
| submitting | 実行中の操作を示し、二重送信を防ぐ。 |

## 関連する設計

- [TypeSpec の定義](../../../../spec/modules/ws-federation/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[WsFederationのページ一覧へ戻る](README.md)
