# DirectoryConnector

## 責務と境界

利用者の閉域に置く実行単位 `idmagic-directory-connector` として、Active Directory と OpenLDAP を読み、Sourcing が公開する Connector API へ User の差分を送る。
常駐中は同期と独立して暗号化したパスワード照合の要求を取得し、不変 ID で対象を解決して TLS 上の LDAP の bind の結果を返す。

IdMagic のサーバーとは別に配布され、別々にバージョンが進む。
このモジュールとサーバーの間の契約は、TypeSpec の Connector API（`/directory-connector/v1/...`）だけである。

[Sourcing](../sourcing/README.md) が Connector の登録と認証、送信された項目の適用を担当し、[IdManagement](../identity-management/README.md) が User の記録を管理する。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [Directory Connector の実行環境](features/runtime.md) | 公開鍵の登録、LDAP の読み取り、User の項目への対応付け、差分の送信と再試行。導入と運用の手順は同じ文書の実現方式から参照する |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [サーバーとの接続](application.md#サーバーとの接続) | DirectoryConnector の構成 |
