# ast-grep のパターンの解析

この文書は、ast-grep のパターンがソースに一致しないときの直し方を示す。

ast-grep はパターンを単独の断片として解析するので、ソースの中とは別の構文木になることがある。
Go の `pkg.Func($A)` と `$P.Func($A)` は型変換（`type_conversion_expression`）として解析され、ソースの関数呼び出しに一致しない。
パターンを関数の本体に置き、`--selector call_expression` で呼び出しの部分を取り出す。

```sh
ast-grep run -l go -p 'func t() { $P.Func($A) }' --selector call_expression -r '$P.Func(id, $A)' -U idmagic/...
```

`$A` は一つのノードにだけ一致し、二つ以上の引数には `$$$A` を使う。
一致が 0 件のときは、別の手段へ切り替える前に `--debug-query=pattern` でパターンの構文木を読み、ソースの書き方と比べる。
