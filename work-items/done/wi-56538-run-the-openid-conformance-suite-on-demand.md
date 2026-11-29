---
status: completed
---

# OpenID Foundation の適合試験スイートを、手元で手動実行できるようにする

`mise run test-conformance` を足した。OpenID Foundation の適合試験スイート（release-v5.3.5）、MongoDB、IdMagic、UI、TLS の前段を使い捨てのスタックで起動し、OIDC の basic の計画（discovery、動的登録）の 38 の試験を実行して、結果を `.conformance/results/` に残してから破棄する。2026-11-29 の計測で 160 秒ほどかかる。
スイートの組み込みブラウザーは IdMagic の SPA を描画できないので、スイートの API が示す URL をホストの Chrome（Bun.WebView）で訪問する駆動を `tools/conformance/` に置いた。ログインと同意を進め、スクリーンショットを求める試験には画面を撮って送る。
期待どおりの失敗と省略の一覧（`infra/conformance/expected-*.json`）には、起票した違反（wi-19032、wi-80700、wi-62776、wi-71512）、IdMagic の選択、採らない任意の機能、シードの属性の不足を理由付きで書いた。一覧の項目を一つ外すと実行が失敗することを確かめた。
実行器は、スイートが失敗で止めた試験を一覧で吸収できず、3 件続くと計画を打ち切る。そのため、試験を止めていた違反を先に直した。確定した `redirect_uri` へのエラーの返却は wi-62541、`scope` を省いた動的登録の標準のスコープは wi-23668 で直した。
手順と結果の読み方は `docs/development/conformance-suite.md` に書いた。Git の対象外の `.conformance/` を、リンクの検査、作業項目の移動、秘密情報の走査の対象から外した。
