# マスター鍵の提供元

## 概要

この文書は、DEK をラップするマスター鍵の提供元の選択の仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | DEK を永続化する構成での提供元の明示の要求、鍵ファイルによる提供元の読み込みと拒否 |
| 行為者 | System 管理者（プロセスの起動） |
| 扱わないもの | DEK のライフサイクルは[DEK のライフサイクル](lifecycle.md)が、提供元への到達性の一覧は[DEK の健全性の一覧](health.md)が扱う |

## モデル

マスター鍵の提供元は、起動時の設定 `DATA_KEY_PROVIDER` で選ぶ。

| `DATA_KEY_PROVIDER` | マスター鍵の置き場所 | 使える `PERSISTENCE` |
| --- | --- | --- |
| 未設定 | プロセスの中で起動のたびに生成し、どこにも保存しない | `memory` |
| `static` | `DATA_MASTER_KEYSET_FILE` が指す Tink の鍵セットのファイル | `memory`、`postgres` |
| `openbao` | OpenBao Transit | `memory`、`postgres` |

ラップした DEK はデータベースに保存されるので、DEK を永続化する構成（`PERSISTENCE=postgres`）では、マスター鍵もプロセスの外に置かれていなければならない。
プロセスの中で生成したマスター鍵では、ほかのプロセスが包んだ DEK も、再起動の前に包んだ DEK も開けないためである。

鍵セットは複数の鍵を持てる。
`static` は主鍵で DEK をラップし、鍵セットにあるどの鍵でラップした DEK もアンラップする。
鍵セットから外した鍵でラップした DEK は、アンラップできない。

ラップした DEK は、ラップした提供元を示す識別子とともに保存される。
提供元を変えると、それまでにラップした DEK はアンラップできない。
提供元の間で DEK を移す手順は持たない。

- **判断**：[DEK を永続化する構成では、マスター鍵をプロセスの外に置かせる](../decisions.md#dek-を永続化する構成ではマスター鍵をプロセスの外に置かせる)。

## 操作

### プロセスの起動による提供元の選択

#### REQ-DATAKEYS-011 DEK を永続化する構成はマスター鍵の提供元の明示を要する

- `PERSISTENCE=postgres` で `DATA_KEY_PROVIDER` を指定せずにプロセスを起動した場合、DataKeys は、`DATA_KEY_PROVIDER` の明示を求める設定エラーで起動を拒否し、マスター鍵を作らない。
- `PERSISTENCE=memory` で `DATA_KEY_PROVIDER` を指定せずにプロセスを起動したとき、DataKeys は、プロセスの中で生成したマスター鍵を使う。
- **例**：EX-DATAKEYS-011-01

#### REQ-DATAKEYS-012 同じ鍵ファイルを読むプロセスは互いにラップした DEK をアンラップする

- `DATA_KEY_PROVIDER=static` では、DataKeys は、`DATA_MASTER_KEYSET_FILE` の鍵セットの主鍵で DEK をラップする。
- `DATA_KEY_PROVIDER=static` では、DEK をアンラップするとき、DataKeys は、鍵セットにあるどの鍵でラップした DEK もアンラップする。
- `DATA_KEY_PROVIDER=static` で `DATA_MASTER_KEYSET_FILE` を指定せずにプロセスを起動した場合、DataKeys は、`DATA_MASTER_KEYSET_FILE` を名指す設定エラーで起動を拒否する。
- `DATA_KEY_PROVIDER=static` で鍵ファイルを読めないか鍵セットとして解釈できない場合、DataKeys は、起動を拒否し、プロセスの中でマスター鍵を生成して続行しない。
- **例**：EX-DATAKEYS-012-01、EX-DATAKEYS-012-02
