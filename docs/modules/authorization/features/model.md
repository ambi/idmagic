# 認可モデル

## 概要

この文書は、テナントが認可モデルをバージョンとして登録していた機能の、廃止した要件を残す。
テナントの認可モデルと独自の型の判定は廃止し、AccessControl は組み込みの型 `idmagic_mcp_operation` の定義だけで判定する。
組み込みの定義は[関係の判定](check.md#req-authorization-016-組み込みの操作割当も共通の制約をすべて満たす必要がある)が定める。
ツールごとの条件、承認、上限は MCP Gateway の規則が扱う（[AI エージェントの統制を二層に分ける判断](../../../design/architecture/decisions.md#adr-arch-008)）。

| 項目 | 内容 |
| --- | --- |
| 責務 | なし（廃止した要件の記録） |
| 行為者 | なし |
| 扱わないもの | 接続先の利用割当の書き込みと一覧は[関係タプル](relation-tuple.md)が、判定は[関係の判定](check.md)が扱う |

## 操作

### 管理者による認可モデルの登録

#### REQ-AUTHORIZATION-001 管理者は認可モデルをバージョンとして登録でき、整合しないモデルは拒否される (superseded by REQ-AUTHORIZATION-016)

テナントの認可モデルの登録と取得をなくし、判定は組み込みの定義だけで行う。

#### REQ-AUTHORIZATION-018 基にしたバージョンが最新でない認可モデルの登録は拒否される (superseded by REQ-AUTHORIZATION-016)

認可モデルの登録をなくしたので、基にしたバージョンの照合も要らなくなった。

#### REQ-AUTHORIZATION-011 管理コンソールは認可モデルの発行を確定する前に差分を示す (superseded by REQ-AUTHORIZATION-016)

認可モデルを発行する画面をなくした。

#### REQ-AUTHORIZATION-010 認可モデルとタプルの更新も判定の呼び出しも管理者に限られる (superseded by REQ-AUTHORIZATION-020)

管理者に限る対象を、接続先の利用割当の書き込み、一覧、確認へ移した。
