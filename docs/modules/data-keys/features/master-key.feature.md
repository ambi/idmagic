# Feature: マスター鍵の提供元の例

## Rule: REQ-DATAKEYS-011 プロセスはマスター鍵の提供元の明示を要する

### Example: EX-DATAKEYS-011-01 DEK を永続化しない構成でも提供元が要る

- Given `PERSISTENCE` が `memory` または `postgres` で、`KEY_PROVIDER` は指定してある
- And `DATA_KEY_PROVIDER` を指定していない
- When プロセスを起動する
- Then どちらの `PERSISTENCE` でも、`DATA_KEY_PROVIDER` を名指す設定エラーで起動が拒否される
- Then マスター鍵も DEK も作られない

## Rule: REQ-DATAKEYS-012 同じ鍵ファイルを読むプロセスは互いにラップした DEK をアンラップする

### Example: EX-DATAKEYS-012-01 API と worker、再起動の前後

- Given API と worker が、同じ `DATA_MASTER_KEYSET_FILE` を `DATA_KEY_PROVIDER=static` で読む
- When API がテナント "tenant-a" の DEK をラップする
- Then worker は、その DEK をアンラップできる
- Then 再起動した API も、その DEK をアンラップできる

### Example: EX-DATAKEYS-012-02 鍵を足した鍵セット

- Given 鍵セットに新しい鍵を足して主鍵にした
- When 主鍵を替える前にラップした DEK をアンラップする
- Then アンラップできる
- When 新しく DEK をラップする
- Then 新しい主鍵でラップされる
