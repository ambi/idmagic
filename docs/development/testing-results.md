# テストの実行と結果

この文書は、テストと検査の結果をどこまで証拠として読めるか、変更操作の契約テストの宣言、race 検査と Docker を使う試験の選び方を定める。
作業の中で検査を広げる順序は[検証の進め方](verification.md)が定める。

## 検証結果の区分

検査が終了コード 0 を返しても、対象のすべてが検証済みになるとは限らない。
静的検査は、操作ごとに次のどれかを保存する。

| 区分 | 意味 |
| --- | --- |
| `verified` | 解析できた範囲で差分がない。検査が比べる契約の範囲を越える保証には使わない |
| `unverified` | 解析対象外、または部分解析。件数を表示し、`--list-unresolved` で理由を列挙する |
| `failed` | 差分または検査の失敗 |

テストへの参照、実行結果、検出能力は別の事実である。
`check-spec` が確かめるのは、規範 ID の引用がソースに存在することだけである。
スキップ、未実行、失敗したパッケージの中の成功は、証拠に数えない。

PostgreSQL を起動できない環境では、DB を使うテストは失敗する。
検証を省く必要があるときだけ `PGTEST_ALLOW_SKIP=1 mise run test-go-package -- <package>` のように明示して Skip を許し、その Skip は未検証として報告する。

## 結果の参照

結果は `.verification/` へ保存する。
`mise run report-verification` は `test-go` の結果を表示し、現在の入力と異なる結果を `stale` と示す。
別のタスクの結果は `mise run report-verification -- .verification/test-go-package.json` のように指定する。

手元の Go のテストは、入力が変わらないパッケージの結果を Go の結果キャッシュから返す。
返るのは同じ入力で通した成功だけなので、証拠として扱ってよい。
実行し直すか、前後の所要時間を比べるときは、`go clean -testcache` を直接実行する。

子プロセスが読むファイル、ネットワークの先のサービスの状態、現在時刻のように、キャッシュの鍵に入らない入力へ依存するテストは、`_ = os.Getenv("VERIFICATION_RUN_ID")` で実行ごとに変わる値を読み、再利用の対象から外す。
CI は結果キャッシュを使わない。

## 変更操作の代替証拠

全体の Go テストタスクは、変更が影響する API の操作を選び、静的解析が不完全な操作には、同じ実行で成功した契約テストを要求する。
契約テストの直上に、操作 ID と観測する契約を次の形で書く。

```go
//verify:operation CreateThing: 要求と成功応答の本文、拒否応答と状態コード
func TestCreateThingContract(t *testing.T) {
```

- 契約の本文と状態コードの両方を表明するテストに付ける。成功ステータスだけの表明には付けない。
- 規範 ID を引く `//spec:covers` とは別に書く。
- 同じ操作を宣言したテストは、すべて成功しなければならない。未実行、失敗、スキップをほかの成功で補えない。
- 静的検査が検出した違反は、この宣言で免除できない。

形式の誤りは `mise run check-rule -- operation-references` が示す。

## Go の通常テストと race 検査

手元のテストと push の CI は race 検出器を使わない。
data race の自動検査は、`main` の全体を検査する[定期実行](continuous-integration.md#定期実行)が担う。
変更ごとに race の要否を判断すると、迷うたびに時間のかかる検査を選ぶことになるので、判断させない。

goroutine、チャネル、同期、リースやキャッシュのような共有状態の管理を新しく書くか変える作業では、race 検査を明示して選び、問題となる並行経路を実行するテストを用意する。

| 範囲 | タスク |
| --- | --- |
| 一つのパッケージ | `mise run test-go-package -- <package> --race` |
| 変更したパッケージと逆依存 | `mise run test-go-changed -- [base] --race` |
| 全体 | `mise run test-go-race` |

`mise run test-go-one -- <package> <test>` はテスト名の完全一致で実行し、一致するテストがなければ失敗する。
`A|B` の形と、パッケージ全体を表す `'.*'` も使える。

## OpenLDAP 試験の実行区分

OpenLDAP の実物を使う試験は、通常の Go のテストと `verify` に含まれず、専用のタスクで実行する。
LDAP アダプター、Connector の入口、OpenLDAP の試験支援を変えるときは、手元でも `test-go-openldap` を実行する。

| タスク | 対象 |
| --- | --- |
| `test-go-openldap-integration` | LDAP アダプターの TLS、bind、ページングの結合試験 |
| `test-go-openldap-e2e` | Connector の正式な入口、LDAP、IdMagic の HTTP ルーターを通す登録と同期 |
| `test-go-openldap` | 上の二つと、タグ付きコードの静的検査 |

どれも稼働中の Docker エンジンを必要とし、接続できなければスキップせずに失敗する。
