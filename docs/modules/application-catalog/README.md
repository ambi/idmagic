# ApplicationCatalog

## 責務と境界

アプリケーションの管理とポータルの HTTP を提供し、Application と各プロトコルの公開操作を編成する。
Application と各プロトコルの公開する入力型と操作を使い、HTTP の入力と表示用データへの変換を担当する。
状態の更新と規則の検証は所有側へ任せる。
独自のテーブル、保存型とアクセス評価器は持たない。

[Application](../application/README.md) が状態と割り当てを保存し、[SignInPolicy](../sign-in-policy/README.md) が条件を定義する。
クライアント、SP、RP の保存と通信は、各プロトコルのモジュールに委ねる。

## 機能一覧

外部へ提供する契約と状態の保証は、Application の機能仕様が定める。

| 機能 | 内容 |
| --- | --- |
| [カタログ](../application/features/catalog.md) | アプリケーションとプロトコル設定の管理、シークレットとアイコン |
| [割り当て](../application/features/assignment.md) | 管理 API による割り当ての操作 |
| [サインインポリシー](../application/features/sign-in-policy.md) | 個別とテナントのデフォルトのポリシーの管理 |
| [ポータル](../application/features/portal.md) | 割り当て済みアプリケーションの一覧と並び順 |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [管理 API とポータル](application.md#管理-api-とポータル) | ApplicationCatalog の管理 API の構成 |

状態と原子性は [Application のデータ設計](../application/data.md)、依存と公開範囲は[バックエンド設計](../../design/application/backend.md#モジュール間の依存規則)を参照する。
