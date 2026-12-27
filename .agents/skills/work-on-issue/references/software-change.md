# ソフトウェアの変更

リポジトリのコード、仕様、設定を変える issue の進め方である。
段階ごとのゲートと証拠は[仕様先行の開発ワークフロー](../../../../docs/development/specification-first-workflow.md#開発サイクル)に従う。
`new-issue` で起票するまでもない小さな直しは、issue なしで同じ手順を行う。ブランチ名の番号の部分は省き、説明の `Resolves` の行は書かない。

## 準備

1. `main` から、`<type>/issue-<番号>-<短い名前>` のブランチを作り、issue に結ぶ。
   type は種類のラベルから選ぶ。`kind:feature` と、構成を足す `kind:infrastructure` は `feature`、`kind:bugfix` は `bugfix`、それ以外は `chore` にする。

   ```sh
   gh issue develop <番号> --base main --name <ブランチ名> --checkout
   ```

   既定のチェックアウトが使用中なら、`--checkout` に `--worktree .worktrees/<名前>` を加える。すでに作業ブランチがあれば、ローカル issue の時点で作ったブランチも含め、そのブランチで再開する。
   手元で管理中の issue では、`issue-<番号>` の部分を `local-issue-<番号>`（`L-42` なら `local-issue-42`）に替え、`main` から Git で作り、名前を作業記録に残す。
2. issue、触れる仕様、設計文書、最小のコードとテストを読む。
   読んだ内容から必要になった参照だけを追加で読む。
3. issue の設計節に次を書く。
   - 製品の振る舞いを決める判断には、[同種の製品の参照](../../../../docs/development/specification-first-workflow.md#同種の製品の参照)に従った比較。
   - 中核ロジックを変えるなら、[型と副作用の設計](../../../../docs/development/specification-first-workflow.md#型と副作用の設計)に従った型、操作、作用の境界。
   - 境界を変えるなら、[境界を選ぶ判断手順](../../../../docs/design/application/design-guidelines.md#境界を選ぶ判断手順)に従った候補の比較。
   - 機能と不具合修正では、[主要ユースケースの証拠](../../../../docs/development/specification-first-workflow.md#主要ユースケースの証拠)の計画。
   - リスクが high 以上なら、セキュリティ、互換性、移行、ロールバックの前提。

## 実装前の仕様の確認

要件、公開契約、状態機械を追加、変更、廃止するときは、実装の前に規範仕様と TypeSpec を更新する。
仕様の置き場所と再生成の手順は[仕様と設計を変えるときの IdMagic の配置と生成](../../../../docs/development/specification-first-workflow.md#仕様と設計を変えるときの-idmagic-の配置と生成)に従う。
要件と例の書式は[要件と例の形式](../../../../docs/formats/specification-format.md#要件と例)から、触れる節だけを読む。

1. 要件の差分を、まず issue の設計節に書く。
   追加、変更、廃止する要件を、それぞれの ID と要件文とともに書く。
   一つの変更のために機能全体を書き直さない。
2. 要件を書く前に、触れる操作ごとに[仕様の漏れを探す観点](../../../../docs/development/specification-first-workflow.md#仕様の漏れを探す観点)の問いに答える。
   答えのない問いを[仕様にない振る舞いの分類](../../../../docs/development/specification-first-workflow.md#仕様にない振る舞いの分類)で分け、設計節に記録する。
   利用者が観測する結果を変える分類は、利用者に確かめる。
3. 変更を所有する最小の仕様を更新する。
   - 外から観測できる新しい振る舞いには、未使用の規範 ID（`REQ-<MODULE>-NNN` など）を与え、それが支配する操作の下に宣言する。
   - 要件は、前提、応答する主体、応答の順で一文に書く。条件が組み合わさるときは表を使う。
   - 製品が保つ値（上限、期間、計算式）は要件に書き、[同種の製品の参照](../../../../docs/development/specification-first-workflow.md#同種の製品の参照)に従って決める。
   - 複数の操作が共有する要件は、最も直接に支配する操作の下に一度だけ書き、ほかの操作からはリンクする。
   - 状態機械は `testdata/<Machine>.statemachine.json` で編集し、状態、遷移、すべてのセルを埋めたマトリクスを持たせる。
   - 参照されている要件を廃止するときは、ID を消したり再利用したりせず、置き換えた ID を見出しに示す。
4. 例は、境界や意外な振る舞いが要件文から読み取りにくいときだけ足す。
   要件を言い直すだけの例は足さない。
5. 公開契約（操作、要求と応答の形、ステータス、エラー、認証）は TypeSpec（`spec/`）に書き、`mise run generate-contract` で派生物を再生成する。
   公開済みの契約を変えるときは、`mise run check-rule -- published-api-compat` を通す。
6. issue の完了条件を、触れる規範 ID と同期させる。
7. `mise run check-spec` を通す。

## 実装と局所検証

1. 仕様を変えるなら、先に[実装前の仕様の確認](#実装前の仕様の確認)を行う。
   最初のコードまたはテストの編集の前に、[設計ガイドライン](../../../../docs/design/application/design-guidelines.md)と[コーディングスタイル](../../../../docs/development/coding-style.md#使い方)から触れる判断の節を読む。
   既存のコードを変えるなら、[既存コードからの書き起こし](../../../../docs/development/specification-first-workflow.md#既存コードからの書き起こし)と[特性化テスト](../../../../docs/development/specification-first-workflow.md#特性化テスト)に従い、必要なら特性化テストを先に別のコミットで足す。
2. 一つの振る舞いずつ、選んだ境界で RED を観測し、最小の変更で GREEN にし、GREEN を保ってリファクタリングする。
   リファクタリングを止める時点は[リファクタリング](../../../../docs/development/specification-first-workflow.md#リファクタリング)に従う。
   各段階で、[検証の進め方](../../../../docs/development/specification-first-workflow.md#検証の進め方)の局所検査を実行する。
3. 仕様にない分岐、エラー、イベント、作用を書くことになったら、[仕様にない振る舞いの分類](../../../../docs/development/specification-first-workflow.md#仕様にない振る舞いの分類)で判断し、Pull Request の説明に書く。
   利用者が観測する結果を変える分類は、続ける前に利用者に確かめる。
4. 構造変更と振る舞いの変更は別のコミットにする（[構造変更と振る舞いの変更を分ける](../../../../docs/development/coding-style.md#構造変更と振る舞いの変更を分ける)）。
5. 実装後に[変更に伴う文書の更新](#変更に伴う文書の更新)を行う。
6. 差分をレビューし、[最終検査の選択](../../../../docs/development/specification-first-workflow.md#最終検査の選択)に従って検査を選んで実行する。
   影響が不明なら範囲を広げる。
   集約検査 `mise run verify-changed -- <基準のコミット>` は、[集約検査の時点](../../../../docs/development/specification-first-workflow.md#集約検査の時点)に従って通す。

## 変更に伴う文書の更新

モジュールの境界、公開範囲、全体構造、技術、ランタイムの構成、主要な設計ガイドラインを変えたら、現在状態の設計文書へ反映する。運用の変更で古くなった手順書も直す。
設計文書は `docs/design/` とモジュールの文書（`docs/modules/`）にあり、どの事実をどの文書が持つかは[一次情報源の割り当て](../../../../docs/formats/documentation-guide.md#一次情報源の割り当て)に従う。

1. 変更した事実を所有する最小の文書を、割り当てから選ぶ。
2. 境界の変更では、issue の設計節に記録した候補の比較に基づき、責務、公開範囲、データの所有者、索引を更新する。
   コードから導ける依存の辺は文書へ複製しない。
3. 信頼境界、主体、外部連携、シークレット、個人データを変えたら、[脅威モデル](../../../../docs/design/security/threat-model.md)の該当箇所を更新する。
4. 作業固有の代替案、計画、履歴は issue に残し、現在の設計を issue や Pull Request へ委ねない。
   公開契約は TypeSpec、外から観測する振る舞いは仕様へ反映する。
5. `mise run check-spec` と `mise run check-boundaries` を通す。

代替案を比べて決め、作業が終わっても効き続ける判断は、[開発プロセスの設定](../../../../AGENTS.md#開発プロセスの設定)の判断記録に書く。
その作業の中だけで効く判断は issue に残す。
