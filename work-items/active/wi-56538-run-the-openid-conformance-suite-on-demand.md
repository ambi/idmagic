---
status: pending
authors: [tn]
risk: low
reversibility: reversible
created_at: 2026-11-29
priority: p3
group: development-process
depends_on: []
change_kind: tooling
spec_impact: { kind: none, reason: "OpenID Foundation の適合試験スイートを使い捨ての環境で手動実行するタスクを足す。規範シナリオ、標準の宣言、TypeSpec シンボル、製品のコードは変えない。スイートが見つけた不一致は、規範への違反なら別の項目に起票する。" }
---

# OpenID Foundation の適合試験スイートを、手元で手動実行できるようにする

## 動機

[[wi-33-protocol-conformance-ci]] は、OpenID Foundation の適合試験スイートの試験が確かめる振る舞いを、通常の CI で回る Go のテストで押さえる。
Go のテストの期待値は OIDC Core の条文から書くが、書くのは IdMagic の実装者であり、条文の読み違いを実装と共有しうる。
スイートは IdMagic と独立した実装で応答を判定するので、この共有を見つけられる。

スイートには Java のサーバー、MongoDB、ブラウザーが要り、basic の計画だけで 38 の試験モジュールを持つ。
毎回の CI と毎晩の定期実行には重いので、リリースの前などに手で実行する入口にする。

## 対象範囲

- `mise run test-conformance` を追加し、使い捨てのスタック（スイート、MongoDB、IdMagic、UI、TLS の前段）の起動、試験計画の実行、結果の保存、破棄を一つの操作にする。
- 試験計画は OIDC の basic の計画（`oidcc-basic-certification-test-plan`、discovery と動的登録）から始める。
- 期待どおりの失敗と省略を、スイートの `expected-failures` と `expected-skips` の形式で置き、試験の ID、根拠、wi-33 の対応表の行を書く。未知の失敗と、一覧にあるのに起きなかった失敗は、スイートの実行器が失敗にする。
- 結果（スイートが出す zip とログ）を `.conformance/results/` に残し、ローカルの再現手順を `docs/development/` の該当する文書に書く。

## 対象外

- 毎回の CI と定期実行（`idmagic-scheduled.yaml`）への組み込み。重さに見合わない。頻度を上げる必要が出たら、そのときに起票する。
- FAPI 2.0 の計画。mTLS の証明書と鍵の準備が要るので、basic の計画が通ってから広げる。
- スイートの試験が確かめる振る舞いの Go のテスト。[[wi-33-protocol-conformance-ci]] が扱う。
- OIDC と FAPI の正式な認定の申請。
- SAML と SCIM。手元で動かせる公式の適合試験スイートがない。SAML の出力は [[wi-13863-verify-idmagic-outputs-with-independent-real-consumers]] が扱う。

## 設計

2026-11-29 に wi-33 の着手で試作し、次を確かめた。

- スイートは公開イメージ（`registry.gitlab.com/openid/conformance-suite:release-v5.3.5` と同じ版の `nginx`）があり、ソースからの Maven のビルドは要らない。実行器 `scripts/run-test-plan.py` はイメージに入っていないので、同じ版のリポジトリを commit の SHA で固定して取得する。
- IdMagic の発行者は `https://idmagic.test:9443/realms/default` にする。WebAuthn の RP ID がドメインの形を求めるので、Compose のサービス名ではなくネットワークの別名を使う。TLS は Caddy の内部 CA で前段に終端する。
- スイートの組み込みブラウザー（HtmlUnit）は `<script type="module">` を実行せず、IdMagic の SPA のログイン画面を描画できない（試作で `["wait","id","username",10]` が時間切れになった）。そこで試験の構成に `browser` を書かず、スイートの API（`GET /api/runner/running`、`GET /api/runner/browser/{id}`、`POST /api/runner/browser/{id}/visit`）が示す URL を、ホストの Chrome（Bun.WebView の chrome バックエンド、`--host-resolver-rules` でスタックへ向ける）で訪問する駆動を `tools/conformance/` に置く。利用者が手で試験を進める経路と同じである。
- 一つの試験の間は Cookie を保ち（`prompt=none` などがセッションを前提にする）、試験が変わったら Chrome を起動し直す。
- Colima はホームディレクトリの外を共有しないので、バイナリ、スイートの複製、結果はリポジトリの `.conformance/`（Git の対象外）に置く。

試作の残る不具合: コンセント画面の許可のボタンを、描画の直後に押そうとして `timeout waiting for 'button.tenant-primary-cta' to be actionable` で駆動が落ち、スイートが訪問を待ち続けた。押せる状態を待ってから押し、駆動の例外で全体を止めずに、その試験だけを失敗として記録する。

## 計画

1. 試作のブランチ `work-item/wi-56538` のチェックポイントから始める。wi-33 の取り込みの後に main へ rebase する。
2. 駆動の不具合を直し、basic の計画を最後まで実行して、所要時間と失敗を記録する。
3. 失敗を、IdMagic の違反、スイートの構成の誤り、IdMagic が採らない任意の機能に分ける。違反は wi-33 の対応表に照らして起票し、任意の機能は根拠とともに期待どおりの失敗の一覧に書く。

## タスク

- [ ] T001 [Harness] スタックの起動、スイートの複製の取得、計画の実行、破棄を `mise run test-conformance` にする。
- [ ] T002 [Driver] 訪問の駆動の不具合を直し、試験の選択の純粋な部分に単体テストを置く。
- [ ] T003 [Run] basic の計画を実行し、失敗を分類して、期待どおりの失敗の一覧と起票に反映する。
- [ ] T004 [Docs] ローカルでの実行手順と結果の読み方を書く。
- [ ] T005 [Verify] 変更から選んだ検査を実行する。

## 検証

- `mise run test-conformance` が basic の計画を最後まで実行し、期待どおりの失敗の一覧の外に失敗がない。
- 一覧から一つの項目を外すと、実行が失敗する。一覧が空虚でないことを確かめる。
- `tools/conformance` の単体テスト、`mise run lint-tools`、`mise run typecheck-tools`、`mise run lint-repo`。

## リスク

スイートの版が上がると試験が増え、期待どおりの失敗の一覧が古くなる。
版は固定し、上げるときに一覧を見直す。
