# DirectoryConnector の構成

## サーバーとの接続

Connector API のワイヤ型は TypeSpec の契約に合わせ、サーバーの実装パッケージを import しない。
LDAP の方言、属性の対応付け、差分の位置は Connector が扱い、サーバーへ正規化した項目を送る。
利用者が管理する Connector 固有の設定ファイルから起動する。
