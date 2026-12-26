---
name: spec-change
description: 機能と振る舞いの変更で、実装の前に規範仕様と TypeSpec を更新する。要件、公開契約、状態機械を追加、変更、廃止するときに使う。
---

# 仕様を先に変える

仕様の置き場所と再生成の手順は[仕様と設計を変えるときの IdMagic の配置と生成](../../../docs/development/specification-first-workflow.md#仕様と設計を変えるときの-idmagic-の配置と生成)に従う。
要件と例の書式は[要件と例の形式](../../../docs/formats/specification-format.md#要件と例)から、触れる節だけを読む。

1. 要件の差分を、まず issue の設計節に書く。
   追加、変更、廃止する要件を、それぞれの ID と要件文とともに書く。
   一つの変更のために機能全体を書き直さない。
2. 要件を書く前に、触れる操作ごとに[仕様の漏れを探す観点](../../../docs/development/specification-first-workflow.md#仕様の漏れを探す観点)の問いに答える。
   答えのない問いを[仕様にない振る舞いの分類](../../../docs/development/specification-first-workflow.md#仕様にない振る舞いの分類)で分け、設計節に記録する。
   利用者が観測する結果を変える分類は、利用者に確かめる。
3. 変更を所有する最小の仕様を更新する。
   - 外から観測できる新しい振る舞いには、未使用の規範 ID（`REQ-<MODULE>-NNN` など）を与え、それが支配する操作の下に宣言する。
   - 要件は、前提、応答する主体、応答の順で一文に書く。条件が組み合わさるときは表を使う。
   - 製品が保つ値（上限、期間、計算式）は要件に書き、[同種の製品の参照](../../../docs/development/specification-first-workflow.md#同種の製品の参照)に従って決める。
   - 複数の操作が共有する要件は、最も直接に支配する操作の下に一度だけ書き、ほかの操作からはリンクする。
   - 状態機械は `testdata/<Machine>.statemachine.json` で編集し、状態、遷移、すべてのセルを埋めたマトリクスを持たせる。
   - 参照されている要件を廃止するときは、ID を消したり再利用したりせず、置き換えた ID を見出しに示す。
4. 例は、境界や意外な振る舞いが要件文から読み取りにくいときだけ足す。
   要件を言い直すだけの例は足さない。
5. 公開契約（操作、要求と応答の形、ステータス、エラー、認証）は TypeSpec（`spec/`）に書き、`mise run generate-contract` で派生物を再生成する。
   公開済みの契約を変えるときは、`mise run check-rule -- published-api-compat` を通す。
6. issue の完了条件を、触れる規範 ID と同期させる。
7. `mise run check-spec` を通す。

構造、境界、技術が変わるときだけ、`update-design` も使う。
