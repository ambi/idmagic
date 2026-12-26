# リリース

## 公開状態と日常開発

公開状態の一次情報は [`spec/idmagic/release-state.json`](../../spec/idmagic/release-state.json) の `phase` である。
`unpublished` は初回公開前、`published` は守るべき公開済み契約が存在する段階を表す。
状態ファイルの欠落、不正な JSON、未知の値は検査エラーとする。

初回公開前の通常変更は、現在仕様との整合検査と作業記録で完了できる。
集約検査と CI は `mise run check-rule -- published-api-compat` の公開条件を使い、既存バージョン API との互換性を必須判定から外す。
新機能、非推奨、廃止と成熟度の変更にも利用者向け告知断片を要求しない。
既存コードを変える前の[特性化テスト](specification-first-workflow.md#特性化テスト)も求めない。
成熟度の昇格には引き続き主要ユースケースの証拠、セキュリティ確認、互換性または移行の結果を残すが、告知文書のパスは初回公開後に要求する。

公開状態は、現在仕様への整合、認可、テナント分離、既存データの保持と移行の検証を免除しない。
実在する外部消費者への契約を提供する場合は、一般公開に先行しても初回公開と同じ切り替えを行う。
差分を任意に調べる `mise run check-rule -- api-compat` は、公開状態によらず保存済みベースラインと比較する。

## リリース単位

API、各実行レーンのワーカー、バッチ、UI は、同じ Git コミットとバージョンから作る一つのリリースとして扱う。実行単位ごとに展開時刻をずらしても、異なるコミットの成果物を一つのリリース名で混ぜない。

バージョンは Semantic Versioning の `vMAJOR.MINOR.PATCH` タグで識別する。利用者に見える互換な機能追加は `MINOR`、互換性を壊す変更は `MAJOR`、互換な修正だけなら `PATCH` を上げる。固定した暦上の頻度は設けず、依存関係のない完了済みの変更を不必要に束ねない。

main の push では[イメージ公開の CI](../../.github/workflows/idmagic-images.yaml)が二つのイメージを Artifact Registry へ公開する。
PR ではビルドだけを行う。
タグにはコミット SHA を使い、公開ジョブ実行時にリリースバージョンが付いていればそれも使う。
main の push より後に Git タグを付ける場合は、対象コミットの `Publish images` ジョブを再実行する。
再実行は元と同じコミットから正式バージョンをビルドし、コミット SHA とバージョンのタグを公開する。
以前のビルドを使う環境は、そのビルドのダイジェストを指定する。
再実行できる期間は元の実行から 30 日間である。[GitHub の再実行の仕様](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs)
適用にはジョブ要約のダイジェストを使う。
単一ホストでは Ansible が、イメージと同じコミットから Compose とスキーマを取り出して VM に配置する。
ホスト構成の更新とアプリのリリースは別々に実行する。
対象プロジェクトと OIDC の変数の準備、適用、適用後の確認は[単一ホストの手順](../runbooks/single-host.md)に従う。

単一ホストの Ansible は運用端末にだけ導入する。
依存を更新するときは `mise.toml` に固定した uv と Python、および `infra/deploy/single-host/ansible/pyproject.toml` の ansible-core の版を確認する。
使う collection は ansible-core に含まれる `ansible.builtin` である。
`mise run resolve-single-host-ansible` で間接依存と配布物のハッシュを含む `uv.lock` を更新し、`mise run install-single-host-ansible` と `mise run check-single-host` で確かめる。
`mise run audit-single-host-ansible` でロックファイルの Python パッケージを調べる。
Python 本体と uv は配布元のセキュリティ情報を確認して固定版を更新する。
VM の OS パッケージとコンテナイメージは、それぞれ Ubuntu の更新情報とイメージ配布元の情報を参照する。
アプリイメージの SBOM の範囲はイメージの内容であり、端末の Ansible、Python、uv と VM の OS パッケージはアプリの SBOM の対象外である。

## リリース文書

現在状態は一次情報文書と TypeSpec で説明し、公開後のリリース固有の差分だけを `docs/releases/` に置く。
注目すべき新機能と非推奨の告知は `docs/releases/changes/<issue 番号>-<内容>.md` に、既存利用者が必要とする操作、互換性、期限、後退条件は `docs/releases/upgrades/<issue 番号>-<内容>.md` に書く。
各断片は一つの変更だけを扱い、一次情報文書の規範 ID または TypeSpec symbol への参照を書く。
一次情報文書の利用方法や現在のサポート水準を断片へ複製しない。

初回公開より前の変更には、既存利用者がいないので断片を書かない。
初回公開の担当者は、現行の一次情報文書から機能一覧と利用開始条件を確かめて公開文書を書く。

リリース担当者は断片を対象バージョンへ束ねるが、元の断片を生成物にはしない。変更の作業者が利用者への影響と移行条件を知っている間に編集し、レビューで内容を確定するためである。バージョンの変更履歴は `changes/` の対象断片を索引し、更新ガイドは `upgrades/` の対象断片を順序付ける。リリース後も断片は issue または Pull Request の番号で参照できる履歴として残す。

公開後の変更が利用者向け断片を要するかの宣言と、その機械検査は、初回公開の準備で決め直す。
現在は宣言の欄も検査も持たない。

`experimental` から `preview`、または `preview` から `supported` へ進める変更は、[主要ユースケースの証拠](specification-first-workflow.md#主要ユースケースの証拠)、セキュリティ確認、互換性または移行の結果、一次情報文書上の成熟度表示を残す。
公開後は利用者向け断片も必要になる。
成熟度は `FeatureRegistry` の差分から検出し、作業者の自己申告だけには依存しない。

## 準備

1. リリースに含める取り込み済みの変更を列挙し、未完了の依存関係が無いことを確認する。
2. `mise run verify`、`mise run check-rule -- published-api-compat`、`mise run spec-diff` を実行し、仕様と実装の差分を読む。初回公開前の保存済みベースラインは下書きなので、互換性ゲートは比較を省略する。
3. リリースするバージョンを決め、`VERSION`、`GIT_COMMIT`、`BUILD_DATE` を同じコミットから全バックエンド成果物へ埋め込む。UI も同じコミットから作る。
4. `mise run update-api-baseline` で公開する OpenAPI の互換性ベースラインを固定し、差分があればリリース準備コミットに含める。初回公開では必要な公開文書も確定し、同じ準備コミットで `spec/idmagic/release-state.json` の `phase` を `published` にする。通常の機能変更ではこのタスクを実行しない。
5. `mise run check-rule -- published-api-compat` を実行し、公開状態で検査が通ることを確認する。公開済み契約が生じた後は `unpublished` へ戻さない。
6. リリースコミットへ `vMAJOR.MINOR.PATCH` タグを付けて push する。そのコミットの公開ジョブを `gh run rerun --job <ジョブ ID>` で再実行する。ジョブ要約のダイジェスト、コミット、バージョンの対応を保存する。

## 段階的な展開

各段階では `/startupz`、`/readyz`、`/livez`、HTTP のエラー率とレイテンシー、ワーカーの失敗率とキュー深度を確認する。しきい値の一次情報は [品質要件](../requirements/quality.md) と [監視設計](../design/observability/monitoring.md) であり、この文書へ数値を複製しない。

| 段階 | 対象 | 観測時間 | 次へ進む条件 |
| --- | --- | --- | --- |
| ステージング | 本番と同じ実行単位。代表データと `mise run test-k6-smoke` を含む | 15 分 | プローブが成功し、リリースに起因するアラートとスモーク失敗が無い |
| 先行デプロイ | 本番の一部。通常より負荷の高いテナントを必ず含む | 15 分 | 新しいレプリカが受付可能で、認証、トークン、ジョブのアラートが発火しない |
| 25% | 本番トラフィックの 25% | 15 分 | 先行デプロイと同じ条件を満たす |
| 全体 | 本番の全レプリカ | 30 分 | すべての実行単位が新しいダイジェストで安定し、未処理ジョブが増え続けない |

いずれかの段階で条件を満たさなければ展開を止め、[リリースの後退](../runbooks/release-rollback.md) を開始する。機能フラグだけで影響を止められる変更は、デプロイの後退より先にフラグを戻す。

## 完了

全体展開後の観測時間を終えたら、バージョン、コミット、各成果物のダイジェスト、展開時刻、結果、後退の有無をリリース経路の記録へ残す。OpenAPI の互換性ベースラインは、実際に公開したリリースだけを表す。
