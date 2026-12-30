# UI の E2E テスト

これらのテストは Bun 組み込みのテストランナーと `Bun.WebView` で動く。Playwright は使わないため、ローカル環境と CI でブラウザーのバイナリをダウンロードする必要はない。

## 実行環境の前提

`Bun.WebView` のバックエンドはプラットフォームで違い、成立の条件も違う。

| プラットフォーム | バックエンド | 成立の条件 |
| --- | --- | --- |
| macOS | WKWebView | ウィンドウサーバーへ接続できること |
| Linux、Windows | インストール済みの Chrome を CDP で駆動 | Chrome が見つかり、起動できること。Bun が `--headless` を渡すのでウィンドウサーバーは要らない |

**macOS では、OS レベルのサンドボックス（Seatbelt など）の中で `Bun.WebView` を使う spec は実行できない。**
サンドボックスはウィンドウサーバーへの接続を拒否するので、WebView は要求を出したまま応答を得られず、テストは失敗ではなくタイムアウトで終わる。

**Linux では、Chrome の sandbox が user namespace を作れるかどうかが条件になる。**
Ubuntu 23.10 以降（GitHub Actions の `ubuntu-latest` を含む）は `kernel.apparmor_restrict_unprivileged_userns=1` が既定で、既定の起動方法では Chrome が起動直後に死ぬ。
そこで判定は `--no-sandbox --disable-dev-shm-usage` を足した起動も試す。

そのままでは、これらの失敗は原因を名乗らない。
「ブラウザーを開けない」ではなく「60 秒待っても `<meta name="idmagic:page">` が現れない」として観測されるので、被験コードの回帰と見分けがつかない。
そこで `setup.ts` が実行の先頭で `detectWebViewSupport` を 1 回だけ呼び、`fixtures.ts` の `LAUNCH_CANDIDATES` を順に試して、空白ページを描いて評価を 1 つ返せた起動方法を採る。
どれも返らなければ `openWebView` がその場で失敗し、候補ごとに Bun が返したエラーを並べて、macOS と Linux それぞれで確かめるべきものを述べる。

候補は sandbox を保った Chrome が先であり、macOS でも Chrome があれば Chrome で走る。
macOS の既定の webkit バックエンドには、下の[既知の不安定さ](#既知の不安定さ)があり、CI の Chrome とも挙動が揃わないためである。
Chrome がないホストでだけ既定の起動方法へ戻る。
`--no-sandbox` が効くのは、それ以外では起動できないホストに限られる。
先の候補を飛ばしたときは、飛ばした候補と理由を標準エラーへ出し、期限切れの本文にも採った起動方法を載せる。

判定は実行全体で 1 回であり、結果はモジュール変数に残る。
判定はスタックの起動より先に終える（実測で 0.5 秒未満）。
並べると、Go のビルドを `spawnSync` で待つ間にイベントループが止まり、Chrome が応答済みでも判定の期限だけが切れて、黙って別のバックエンドで走る。
候補ごとの猶予は 20 秒である。
GitHub Actions では Chrome の初回起動が 5 秒を超え、起動の遅さを描画できないことと取り違えて全 spec が落ちた実行があった。
どの候補でも描画できない環境では、全体が 1 分ほどで原因を述べて終わる。

WebView を開くときは `new Bun.WebView` を直接呼ばず `openWebView` を使う。
直接呼ぶと、その spec だけがこの判定を迂回して、採った起動方法も使わずに再びタイムアウトする。
`openWebView` は非同期なので必ず `await` する。

Chrome バックエンドは 1 Bun プロセスにつき Chrome を 1 つだけ起動し、同時に生きる WebView は Cookie を含む一時 data store を共有する。
そこで `openWebView` は最後の WebView が閉じるとき、CDP で Cookie と画面のオリジンの保存領域（`localStorage` など）を消してから閉じ、次の WebView はその消去を待つ。
これにより、テストごとの新しい WebView は前のテストのログイン状態も言語の選択も引き継がない。
消去は 20 ms 前後で終わり、Chrome のプロセスはテストの間で使い続ける。
CDP が失敗するか 2 秒以内に応答しなければ、Chrome プロセスを破棄し、子プロセスの終了を 1 秒待つ方法へ戻り、理由を標準エラーへ出す。
独立した 2 ブラウザーセッションを扱うテストは、1 つ目の WebView を閉じてから 2 つ目を開き、サーバー上に残った 2 セッションを観測する。

`fetch` だけで完結する spec はこの制約を受けない。
`gateway-routes.spec.ts` のようにゲートウェイの中継だけを見るものは、WebView を開かずに書ける。

前の実行がタイムアウトで打ち切られるとスタックが残り、次の実行は専用ポートが応答することを理由に起動せず失敗する。
`8082`、`5174`、`3000` を掴んでいるプロセスを止めてからやり直す。

## 既知の不安定さ

**webkit バックエンド（Chrome のない macOS で採る）では、実行あたり 0〜2 件が upstream の欠陥で落ちる。**
Chrome を入れれば、この欠陥を避けられる。
飛んでいる `evaluate` の最中に文書が入れ替わると、WebKit が完了ハンドラーを呼ばずに捨て、「1 view に 1 つ」の枠も解放しない。
ページ自身が遷移を始める（ログイン後の `location.replace` から `/authorize`、302、`/callback` の連鎖）ので、呼び出し側では避けられない。
[oven-sh/bun#43412](https://github.com/oven-sh/bun/issues/43412) が追っており、chrome バックエンドでは拒否されて view が生き残る。

この失敗は `WebViewCallExpired` として落ち、止まった呼び出しと既知の欠陥の名前を述べる。
**その名前が出ている失敗は、被験コードの回帰ではない。** 再実行して確かめる。
名前が出ていないタイムアウトは回帰として扱う。

`openWebView` が返す WebView は期限付きである。期限は待ちを短くするためではなく、返らない呼び出しがテストの持ち時間を丸ごと使って原因を名乗らずに落ちるのを防ぐためにある。

Chrome バックエンドは Chrome を起動するたびに `$TMPDIR` へプロファイル（`.<乱数>-<連番>.bun-chrome`）を作り、Bun はそれを消さない。
`chrome-profiles.ts` が、生きているどのプロセスの引数にも現れないプロファイルを実行の開始時と終了時に消す。
同時に走る別の実行の Chrome は自分のプロファイルを引数に持つので、その分は残る。
ビルドした Go の実行ファイルも終了時に消し、ログだけを残す。

失敗を追うときは、`WebViewCallExpired` の本文が挙げる Go と Vite のログ（`$TMPDIR/idmagic-e2e-api-<pid>.log`、`idmagic-e2e-vite-<pid>.log`）とページ側 `console` の最後の 30 行を読む。

## ログイン済みの画面の共有

ログインそのものを確かめないテストは `withSignedInView` を使う。
同じ利用者の画面を開いたまま次のテストへ渡すので、テストごとのログインを省ける。
引き継ぐのはログインの Cookie だけで、保存領域は消し、目的の画面を開き直してから始める。
失敗したテストの画面は閉じ、次のテストは新しくログインする。

ログイン、ログアウト、セッションの失効、セッションの分離を確かめるテストは `openWebView` を使う。
`openWebView` は共有の画面を先に閉じるので、ログインしていない状態から始まる。

## 構成

- 実行全体が 1 プロセスで、スタックの起動と停止は `setup.ts` が 1 回だけ行う。`bunfig.toml` はこれを preload として宣言する。spec ごとの `beforeAll` でスタックを起動しない。
- したがって全 spec が 1 つのサーバー状態を共有する。各 spec は自分が操作する対象を自分で作り、共有フィクスチャ (`demo`) を書き換えない。`demo` は凍結してあるので、書き換えは実行時に失敗する。
- E2E は単体テストの `bunfig.toml` を使わない。あちらの preload は Happy DOM をグローバルへ登録し、`Response` がブラウザー実装に差し替わるため、コールバック受け口の `Bun.serve` が受け取れない値を返すことになる。
- `fixtures.ts` は実際の Go サーバーと Vite サーバー、コールバックリスナー、ページマーカーのポーリング、`tests/support/` が持つ画面操作の再公開を所有する。API の起動と画面操作は、画面シナリオ（`tests/scenarios/`）と共有する。専用ポートが既に応答するときは起動せずに失敗する。前の実行が残したサーバーに対してテストが通る状態を作らないためである。
- `openWebView` で開いた WebView は `finally` で必ず閉じる。最後の close が Cookie と保存領域を消し、次のテストの状態を分離する。
- テスト仕様では待ち時間ではなく、利用者が観測できるルートと DOM の状態を優先する。
- 管理画面のナビゲーションの期待値と操作は `tests/support/admin-navigation.ts` を共有する。`src/components/AdminNavigation.test.tsx` も同じ操作を実コンポーネントへ適用するため、E2E だけ古い表示名やメニュー構造を使う変更を通常の UI テストで検出できる。
- ページの準備完了は、ルートコンポーネントがローダーの完了後に設定する `<meta name="idmagic:page">` で検出する。
- テストが扱うのはブラウザーとの統合だけである。ブラウザー固有の回帰でない限り、ハンドラーとユースケースの境界事例は Go のテストに置く。

## ここに置くテスト

ここに置くのは、ブラウザー自身の判断が結果を決めるものだけである。
画面と API の接続は、ブラウザーを使わない `tests/scenarios/` に置く。
選び方は[画面のテストの選び方](../../../../docs/development/testing-ui.md#画面のテストの選び方)が定める。

| spec | ブラウザーでしか検出できないもの |
| --- | --- |
| `authorize-golden-path` | 認可の主要経路を、実際の Cookie の規則とオリジンをまたぐ遷移で一度だけ通す |
| `front-channel-logout` | Content Security Policy を強制した iframe からの通知と、その後の遷移 |
| `authentication-accessibility` | 実際のキーによる到達と操作、フォーカスの表示と重なり |
| `language-switcher` | 狭い画面での配置と、実際のキーによる選択 |
| `admin-consistency` | 画面の高さと幅に応じた配置と、再読み込みのない遷移 |
| `admin-branding` | 算出後の配色と配置、ロゴを配信する中継の経路 |
| `agent-settings`、`group-member-picker` | 欄の位置と、算出後の輪郭 |
| `gateway-routes` | 開発用ゲートウェイの中継の範囲。ブラウザーは開かない |

## 拡張時の規則

- 作成、更新、削除の操作は `tests/scenarios/` に置く。
- ログインとルートのポーリングには、その場で待機処理を書かず `tests/support/actions.ts` を再利用する。待ちの刻みは `POLL_INTERVAL_MS` を使い、その場の数値を書かない。
- TOTP、メールアドレスの確認、リセットリンクの抽出を扱うシナリオを追加するときも、それらのヘルパーを `tests/support/` に集約する。
