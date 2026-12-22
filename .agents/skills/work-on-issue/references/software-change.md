# ソフトウェアの変更

リポジトリのコード、仕様、設定を変える issue の進め方である。
段階ごとのゲートと証拠は[仕様先行の開発ワークフロー](../../../../docs/development/specification-first-workflow.md)に従う。
`new-issue` で起票するまでもない小さな直しは、issue なしで同じ手順を行う。ブランチ名の番号の部分は省き、説明の `Resolves` の行は書かない。

## 準備

1. `main` から、`<type>/issue-<番号>-<短い名前>` のブランチを作り、issue に結ぶ。
   type は種類のラベルから選ぶ。`kind:feature` と、構成を足す `kind:infrastructure` は `feature`、`kind:bugfix` は `bugfix`、それ以外は `chore` にする。

   ```sh
   gh issue develop <番号> --base main --name <ブランチ名> --checkout
   ```

   既定のチェックアウトが使用中なら、`--checkout` の代わりに `--worktree .worktrees/<名前>` を使う。
2. issue、触れる仕様、設計文書、最小のコードとテストを読む。
   読んだ内容から必要になった参照だけを追加で読む。
3. issue の設計節に次を書く。
   - 製品の振る舞いを決める判断には、[同種の製品の参照](../../../../docs/development/specification-first-workflow.md#同種の製品の参照)に従った比較。
   - 中核ロジックを変えるなら、[型と副作用の設計](../../../../docs/development/specification-first-workflow.md#型と副作用の設計)に従った型、操作、作用の境界。
   - 境界を変えるなら、[境界を選ぶ判断手順](../../../../docs/design/application/design-guidelines.md#境界を選ぶ判断手順)に従った候補の比較。
   - 機能と不具合修正では、[主要ユースケースの証拠](../../../../docs/development/specification-first-workflow.md#主要ユースケースの証拠)の計画。
   - リスクが high 以上なら、セキュリティ、互換性、移行、ロールバックの前提。

## 実装と局所検証

1. 仕様を変えるなら、先に `spec-change` を使う。
   最初のコードまたはテストの編集の前に、[設計ガイドライン](../../../../docs/design/application/design-guidelines.md)と[コーディングスタイル](../../../../docs/development/coding-style.md#使い方)から触れる判断の節を読む。
   既存のコードを変えるなら、[既存コードからの書き起こし](../../../../docs/development/specification-first-workflow.md#既存コードからの書き起こし)と[特性化テスト](../../../../docs/development/specification-first-workflow.md#特性化テスト)に従い、必要なら特性化テストを先に別のコミットで足す。
2. 一つの振る舞いずつ、選んだ境界で RED を観測し、最小の変更で GREEN にし、GREEN を保ってリファクタリングする。
   リファクタリングを止める時点は[リファクタリング](../../../../docs/development/specification-first-workflow.md#リファクタリング)に従う。
   各段階で、[検証の進め方](../../../../docs/development/specification-first-workflow.md#検証の進め方)の局所検査を実行する。
3. 仕様にない分岐、エラー、イベント、作用を書くことになったら、[仕様にない振る舞いの分類](../../../../docs/development/specification-first-workflow.md#仕様にない振る舞いの分類)で判断し、Pull Request の説明に書く。
   利用者が観測する結果を変える分類は、続ける前に利用者に確かめる。
4. 構造変更と振る舞いの変更は別のコミットにする（[構造変更と振る舞いの変更を分ける](../../../../docs/development/coding-style.md#構造変更と振る舞いの変更を分ける)）。
5. 構造、境界、技術を変えたら `update-design` を使う。
6. 差分をレビューし、[最終検査の選択](../../../../docs/development/specification-first-workflow.md#最終検査の選択)に従って検査を選んで実行する。
   影響が不明なら範囲を広げる。
   集約検査 `mise run verify-changed -- <基準のコミット>` は、[集約検査の時点](../../../../docs/development/specification-first-workflow.md#集約検査の時点)に従って通す。

## Pull Request の形式

タイトルは、取り込み後のマージコミットの件名になる一文にする。
説明はそのコミットの本文として履歴に残るので、後から履歴を読む人が知るべきことだけを書く。

IdMagic の取り込み方式は merge commit なので、ブランチのコミットもそのまま履歴に残る。
Pull Request を出す前に、チェックポイントのコミットを[チェックポイントと正式なコミット](../../../../docs/development/specification-first-workflow.md#チェックポイントと正式なコミット)に従って、意味のある単位（構造変更、特性化テスト、振る舞いの変更）のコミットに整える。

```markdown
Resolves #<issue 番号>

## 要約
仕様の差分から読み取った意味上の変更と、後から読む人が知るべき判断を数行で書く。

## 仕様影響
- 触れる規範 ID と TypeSpec のシンボル。
- または「なし」と、維持する結果、永続状態、イベント、外向きの呼び出しを名指した理由。

## 証拠
- 主要ユースケースごとに、テスト名、観測結果、検出する故障。
- 振る舞いを保つ変更なら、その分類と、代わりに確かめた検査。

## 検証
- 実行した検査と、選んだ理由。実行しなかった検査とその理由。

## 対象外と残したこと
- 対象外にした作業と、担う issue の番号。
```

要約は記憶ではなく、`mise run spec-diff` と設計文書の差分を読んで書く。
仕様影響の書き方は[仕様影響の宣言](../../../../docs/development/specification-first-workflow.md#仕様影響の宣言)に従う。
着手時に設計節へ書いた計画は Pull Request へ写さず、実装中に下した判断のうち後から読む人が知るべきものだけを書く。
