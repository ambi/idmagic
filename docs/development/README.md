# 開発文書

開発環境を準備し、IdMagic の変更、検証、リリースを進めるための文書をまとめる。
Pull Request の手順は[貢献の手引き](../../CONTRIBUTING.md)を参照する。

## セットアップと起動

- [ローカル開発](local-development.md)で、開発環境の準備、起動、ビルド、生成の手順を確認する。
- [リポジトリ構成](repository-layout.md)で、ディレクトリごとの役割を調べる。
- [AI エージェントのガイド](ai-agents/README.md)で、エージェントと MCP サーバーの設定、確認、停止の手順を調べる。
- [AI クライアントの対応表](ai-agents/clients.md)で、Claude Code などの製品ごとに、接続できるかと設定する値を調べる。
- [Claude Code で見せるデモ](ai-agents/demo.md)で、割り当てによるアクセスの許可と拒否を 5 分で見せる。

## 変更の進め方

- [仕様先行の開発ワークフロー](specification-first-workflow.md)で、作業の順序と必要な検証の証拠を確認する。
- [コーディングスタイル](coding-style.md)と[文章の言語](writing-language.md)で、コード、文書、UI 文言の規則を調べる。
- [エージェント向けの指示](agent-guidance.md)で、AGENTS.md と skills の配置と書き方を確認する。
- [開発プロセスの計測](process-metrics.md)で、開発の進み方を測る指標の採否と理由を読む。

## 検証と CI

- [テスト方針](testing.md)で、テスト水準、実行境界、テストダブルを選ぶ。
- [継続的インテグレーション](continuous-integration.md)で、CI の設定と失敗時の切り分けを調べる。
- [OpenID Foundation の適合試験スイート](conformance-suite.md)で OpenID Connect の適合性を、[独立した SP による SAML の出力の判定](saml-consumers.md)で SAML の相互運用性を、[easyssf による SSF の接続の確認](easyssf.md)で SSF の相互運用性を確認する。
- [ブラウザー E2E の実行基盤の比較](e2e-runner-comparison.md)で、採用した実行基盤の理由を読む。

## リリース

- [リリース](release.md)で、バージョン付け、成果物、段階的な展開を確認する。
- リリースを後退させる場合は[リリースの後退](../runbooks/release-rollback.md)を参照する。ほかの障害対応と手動作業は[運用手順書](../runbooks/)にある。
