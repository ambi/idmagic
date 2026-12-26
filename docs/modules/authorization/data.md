# AccessControl のデータ

この文書は、Authorization の Aggregate を扱う。

## 集約

| Aggregate | 境界の内側にあるもの | 他の Aggregate との関係 |
| --- | --- | --- |
| `RelationTuple` | `(idmagic_mcp_operation:登録 ID, use, subject)` の接続先の利用割当と、許すスコープの範囲 | `Tenant` を `tenant_id` で参照する。型と関係は組み込みの定義が宣言したものに限る |

組み込みの定義（`ResourceTypeDefinition`、`RelationDefinition`、`RelationRewrite`）はコードに置き、保存しない。
テナントごとに単調に増える書き込みのバージョンを持ち、書き込みは整合トークンを返す。

- **判断**：関係の定義を和だけで組む理由は、[書き換え規則を和だけで組み交差と差集合を入れない](decisions.md#書き換え規則を和だけで組み交差と差集合を入れない)。
