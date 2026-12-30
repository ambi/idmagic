# 追加検査のタスク

この文書は、[追加検査](testing-exploration.md)を IdMagic で実行するタスク、引数、報告の読み方を定める。

## ファジングとプロパティテスト

- 一つのファズ対象の探索には `mise run test-go-fuzz -- <package> <target> <time>`、一括には `mise run test-go-fuzz-all -- <time>` を使う。
- 構造を持つ値は `math/rand/v2` で生成する。プロパティテストのライブラリは導入しない。
- seed を名前に含めた事例は、`mise run test-go-one -- <package> '<テスト>/<関係>/seed=<seed>'` で再現する。

## 状態遷移表から予測するテスト

一次情報の `*.statemachine.json` は `idmagic/shared/testing_statematrix` で読み、予測と比較にも同じ部品を使う。

## ミューテーションテスト

`mise run test-go-mutation -- <package directory>` は、一つの Go パッケージを対象にする。

### 実行の引数

引数は `<package directory> [workers] [cache-file] [report-file] [base-revision] [local|integration]` の順に渡す。

| 目的 | 指定 |
| --- | --- |
| 通常の調査 | ディレクトリだけを渡す |
| Pull Request の説明に記録する実行 | 第 3 引数を `off` にし、キャッシュを使わない。キャッシュは一部の変更を取りこぼし得る |
| 変更した行だけの調査 | 第 5 引数に実装前のリビジョンを渡す。差分の外の変異は `Pending` になり、その検出能力は判断できない |
| 呼び出し元のパッケージのテストが振る舞いを観測している | 第 6 引数を `integration` にする。逆依存のテストを構築するので時間がかかる |

```console
mise run test-go-mutation -- idmagic/oauth2/internal/handlers_http 2 off /tmp/idmagic-oauth-mutation.json main
mise run test-go-mutation -- idmagic/signinpolicy/domain 2 off /tmp/signin-policy-mutation.json '' integration
```

一件だけを再実行するときは、報告にある ID を `mise run test-go-mutation-mutant -- <package directory> '<mutant-id>'` に渡す。

### 報告の読み方

| 状態 | 判定 |
| --- | --- |
| `Killed` | テストが検出した |
| `Survived` | 生き残った。`statusReason` の `not infected` は到達したが値が変わらず、`not detected` は値が変わったがテストが検出しなかった |
| `NoCoverage` | どのテストも変異箇所に到達しなかった |
| `CompileError` | 変異を加えると構築できない |
| `Timeout` | 制限時間を超えた。検出に数える |
| `Pending` | 選択範囲の外で、判定していない |
| `Ignored` | コメントや受理、等価の判定によって集計から除いた |

- 終了コード 4 は、変異を加えない基準のテストが壊れていることを示す。
- 負荷や時間に依存する不安定なテストは判定から外れ、報告の `gamut.unstableTests` に名前が出る。`NoCoverage` を不足と読む前に、そのテストの待ち時間の余裕を見直す。

変異テストのツールのバージョンを更新した後と、記録に残す実行の前には、`mise run check-go-mutation-tool` で判定を検算する。
更新のときは変更履歴も読む。1.0.0 までは、報告の形式と ID の計算が変わり得る。
