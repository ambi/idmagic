# IdMagic での適用

この文書は、[共通の開発文書](agent-guidance.md#共通の開発文書)の規則を IdMagic で適用するときの違いと補足を定める。食い違うときは、この文書に従う。

## 規範 ID の参照

規範 ID（要件、例、標準要件）と脅威 ID は、テスト関数の直前に次の形で引用し、テストが固定する内容を省かずに書く。

```go
//spec:covers EX-OAUTH2-005-06: 拒否の種類、トークンを返さないこと、イベントを発行しないこと
```

複数の ID は `,` で区切り、続きの行も `//spec:covers` で始める。例を持つ要件は、[すべての例](../formats/specification-format.md#例)を引用する。

## そのほか

- インターフェース定義は TypeSpec、仕様の差分は `mise run spec-diff [ref]` の出力を指す。
- 既存の利用者がいるかは、[公開状態](release.md#公開状態と日常開発)が `published` かで判断する。
- テストの時刻は `time.Now().UTC().Truncate(time.Microsecond)`、DB を使うなら `pgtest.Now()` で作る。端数が残ると Linux の CI でだけ失敗し、手元では気付けない。
- テストの参照追従と認めるのは、Go のパッケージの移動だけである。
