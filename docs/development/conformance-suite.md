# OpenID Foundation の適合試験スイート

この文書は、OpenID Foundation の適合試験スイートを手元で実行する手順と、結果の読み方を定める。
スイートは IdMagic と独立した実装で応答を判定するので、Go のテストの期待値と実装が条文の読み違いを共有していても、その不一致を見つけられる。
スイートの試験が確かめる振る舞いを通常の CI で押さえる Go のテストは、[テスト方針](testing.md)の水準に従って別に置く。

スイートには Java のサーバー、MongoDB、ブラウザーが要り、一つの計画に数十の試験モジュールがある。
毎回の CI と定期実行には重いので、リリースの前や、OIDC の認可、トークン、discovery、動的登録の振る舞いを変えたときに手で実行する。

## 実行

Docker（手元では Colima）と Chrome を用意し、リポジトリの root で次を実行する。

```sh
mise run test-conformance
```

Docker、localhost の待受け、Chrome の起動を使うので、エージェントはサンドボックスの外で実行する。
タスクは次を順に行い、成否にかかわらず最後にスタックを破棄する。

1. IdMagic の API をコンテナ向けにビルドし、UI をビルドする。
2. スイートの実行器（`scripts/run-test-plan.py`）を、固定した commit で `.conformance/suite-<commit>/` へ取得する。二回目からは取得しない。
3. `infra/conformance/docker-compose.yaml` のスタック（スイート、MongoDB、IdMagic、UI、TLS の前段）を起動し、IdMagic の discovery とスイートの API が応答するまで待つ。
4. ホストの Chrome でブラウザーの駆動（`tools/conformance/`）を起動し、`infra/conformance/plans.txt` の計画を実行器で実行する。

利用者のパスワードとクライアントのシークレットは実行ごとに乱数で作る。
RP の実行器に渡すシークレットの一時ファイルは、スタックとともに破棄する。
IdMagic の発行者は `https://idmagic.test:9443/realms/default`、スイートは `https://localhost.emobix.co.uk:8443` で、どちらもホストの `127.0.0.1` へ公開する。
二つのポートを別の用途で使っていると起動に失敗する。
別の worktree から同時に実行すると、同じ Compose プロジェクト名を使うため、後から起動した実行が先に動いていたスタックを破棄する。

basic の計画の 38 の試験は、イメージとスイートの複製がそろっていれば 3 分ほどで終わる（2026-11-29 の計測で 163 秒）。
初回はイメージの取得と Go と UI のビルドの分だけ長い。
Ctrl-C で止めてもスタックを破棄する。
シグナルを受けられない形で強制終了した後は、次の実行が起動の前に前回のスタックを消す。

## 試験計画の選択

引数を省くと、`infra/conformance/plans.txt` にある八つの試験計画を順に実行する。
計画番号は、このファイルの空行とコメントを除いた行の順番である。

| 番号 | 計画 | 主に検査する振る舞い |
| --- | --- | --- |
| 1 | `oidcc-basic-certification-test-plan` | 認可コードフローとトークン、UserInfo |
| 2 | `oidcc-formpost-basic-certification-test-plan` | `response_mode=form_post` による認可応答 |
| 3 | `oidcc-config-certification-test-plan` | Discovery 文書と公開 JWKS |
| 4 | `oidcc-dynamic-certification-test-plan` | 動的登録と `private_key_jwt` を使う認可コードフロー |
| 5 | `oidcc-rp-initiated-logout-certification-test-plan` | RP-Initiated Logout の戻り先、`state`、`id_token_hint` の拒否 |
| 6 | `oidcc-frontchannel-rp-initiated-logout-certification-test-plan` | ログアウトの画面から RP の iframe への通知 |
| 7 | `oidcc-backchannel-rp-initiated-logout-certification-test-plan` | worker から RP への `logout_token` の配送 |
| 8 | `oidcc-client-basic-certification-test-plan` | 外部 IdP を使う認可コードフローと上流の ID トークンの検証 |

Config だけを実行するときは、`--rerun` に `3` を渡す。

```sh
mise run test-conformance -- --rerun 3
```

複数の計画を選ぶときは `--rerun 3,4` のように番号をカンマで区切る。
選択した計画では期待どおりの失敗と省略の一覧を照合する。
一覧全体に未使用の項目があるかを検査するには、引数を省いて全計画を実行する。

Dynamic は、認可コードフローを選んだ場合も、Implicit の応答タイプと `request_uri` を検査する。
IdMagic が提供していない振る舞いは、認定条件との差として結果に残る。 [OpenID Connect Core §15.2](https://openid.net/specs/openid-connect-core-1_0.html#DynamicMTI)

## 構成

スイートの組み込みブラウザー（HtmlUnit）は `<script type="module">` を実行せず、IdMagic の SPA のログイン画面を描画できない。
そこで試験の構成に `browser` を書かず、スイートの API が示す訪問先の URL を、ブラウザーの駆動がホストの Chrome で訪問する。
利用者が画面を見ながら手で試験を進める経路と同じである。
駆動は一つの試験の間 Cookie を保ち（`prompt=none` などの試験がセッションを前提にする）、試験が変わると最初の訪問の前に Cookie を消す。
ログインには `alice`、同意の画面では許可を選ぶ。
エラーの画面やログイン画面のスクリーンショットを求める試験には、駆動がその画面を撮ってスイートへ送る。
画像を受けた試験の結果は `REVIEW` になり、画面が試験の求めるものかは人が結果の zip で確かめる。
ロゴ、ポリシー、利用規約の試験では画像を送った時点で訪問を終える。
その後のログイン操作を続けると、スイートが次の試験に割り当てたコールバック先へ前の試験の応答が届くためである。

| ファイル | 役割 |
| --- | --- |
| `scripts/test-conformance.sh` | スイートのバージョンと実行器の commit を固定し、ビルド、起動、実行、破棄を行う |
| `infra/conformance/docker-compose.yaml` | スタックの構成。発行者の名前とポートを、コンテナの中とホストの Chrome の両方から同じに見せる。API と worker は PostgreSQL のキューを共有する |
| `infra/conformance/plans.txt` | 実行する計画と変種。一行に一つ書く |
| `infra/conformance/oidcc-config.json` | 計画に渡す試験の構成 |
| `infra/conformance/oidcc-rp-config.json` | RP の計画に渡す発行者の alias と静的なクライアント登録 |
| `infra/conformance/run-suite.py` | ブラウザーでサインインを確認して中断した試験を、実行器の照合で省略として扱う |
| `infra/conformance/expected-failures.json`、`expected-skips.json` | 期待どおりの失敗と省略 |
| `tools/conformance/` | ブラウザーの駆動 |

## ログアウトの計画

ログアウトの三つの計画（5 から 7）は、認可コードフローと動的クライアント登録を使う。
スイートは `post_logout_redirect_uris` と、計画に応じた通知先を RP の登録時に指定する。
ログアウト後の戻り先に加え、フロントチャネルでは iframe が RP に届いたこと、バックチャネルでは RP が `logout_token` を受け取ったことを確認する。 [OpenID Foundation の OP ログアウト試験](https://openid.net/certification/connect_op_logout_testing/)
三つだけを実行するときは `--rerun 5,6,7` を渡す。
全計画の試験は、動的登録で 100 を超えるクライアントをデフォルトのテナントに作り、製品のデフォルトの上限（テナントあたり 100）を超える。
そこでタスクは、試験の前に使い捨てのスタックのデフォルトのテナントの上限を 1000 に上書きする。

RP-Initiated Logout の拒否の試験と、パラメーターのない試験は、画面のスクリーンショットを求めるので結果が `REVIEW` になる。
拒否の試験では IdMagic がエラーを示し、パラメーターのない試験ではサインアウトした画面を示すことを、結果の zip の画像で確かめる。
フロントチャネルの通知は、Chrome が強制する CSP の下で iframe を読み込み、読み込みを終えてから戻り先へ遷移する。駆動は戻り先への到達まで同じ Chrome を使う。

バックチャネルの `logout_token` は、本番と同じ `idmagic-worker` が PostgreSQL のキューから取り出して配送する。
製品の配送クライアントは、非公開 IP へ接続せず、TLS の証明書を検証する。
そこで worker を、文書用のアドレス範囲 `203.0.113.0/24` を使う中継用のネットワークに置く。
このネットワークでは、スイートの公開名 `localhost.emobix.co.uk` が TLS の中継（`delivery-relay`）へ解決される。
中継は Caddy の内部 CA の証明書で TLS を終端し、worker はそのルート証明書だけを信頼する。
スイートの nginx の自己署名の証明書は SAN を持たず Go が検証できないため、中継から nginx への一区間だけが検証を省く。
Session Management の計画は、`session_state` の照合を実装してから扱う。

## 外部 IdP を使う RP の計画

RP の Basic 計画だけを実行するときは `--rerun 8` を渡す。

```sh
mise run test-conformance -- --rerun 8
```

スイートが OP を演じ、IdMagic は静的に登録した RP として認可コードを交換する。
駆動は管理 API で発行者 `https://localhost.emobix.co.uk:8443/test/a/idmagic-rp/` の接続を作って有効にする。
トークンエンドポイントのクライアント認証は `client_secret_basic` を使う。
上流の `sub` を利用者名にも割り当て、試験用の利用者を初回のサインインで作る。
IdMagic の API からスイートへの通信はログアウトの試験と同じ TLS 中継を使う。
アカウントポータルのクライアントには、試験スタックの公開 URL をコールバック先としてシードで登録する。

駆動は試験ごとに新しいブラウザーの状態でアカウントポータルを開き、ログイン画面で外部 IdP を選ぶ。
サインインの成立は、アカウントポータルに着き、試験の利用者としてアカウントを読めることで確かめる。
拒否は、OIDC コールバックが `federation_failed` を返し、未認証のままであることで確かめる。
この判定により、スイートが上流の UserInfo 要求を受けずに拒否と判定したときも、IdMagic 側の結果を確認できる。
ブラウザーで見つかった規範違反は、issue への参照を付けて `oidcc-rp-config.json` の `browser_expected_failures` に記録する。

固定版の計画には 14 件あり、Basic RP の認定では、認可コードを交換した後に UserInfo を呼ぶ試験がある。
IdMagic は上流の ID トークンから利用者のクレームを得る。
UserInfo を待つ試験では、駆動がブラウザーでサインインを確認した後に待機を中断する。
実行器はその中断を `expected-skips.json` と照合する。
結果の zip にはスイートが記録した状態と結果が残り、`browser.log` にブラウザーの判定が残る。
この計画には有効期限だけを変える試験はない。

## 期待どおりの失敗と省略

`expected-failures.json` と `expected-skips.json` は、スイートの実行器の形式で、起きると分かっている失敗と省略を並べる。
実行器は、一覧にない失敗と、一覧にあるのに起きなかった失敗の両方を失敗にする。
各項目の `comment` には、失敗または省略の根拠を書く。

- 起票済みの規範への違反：違反を直す issue の番号。直すと実行器が「起きなかった失敗」を報告するので、そのときに項目を外す。
- 認定プロファイルの要件と提供範囲の差。該当するプロファイル、条文、提供を見送った機能を書く。
- IdMagic が採らない任意の機能：採らない理由と、条文の該当箇所。
- 条文が許す IdMagic の選択（ID トークンに載せるクレームなど）：選んだ理由。
- 試験の構成の限界（シードの利用者が持たない属性など）：何が足りないか。

固定版の実行器は、状態が `INTERRUPTED` になった試験でも、試験の状態とログを取得できた場合は一覧と照合する。
試験の状態と結果は `INTERRUPTED` と `FAILED` のまま残り、中断後に予定されていた検査は行われない。
状態やログを取得できなかった試験や、打ち切りで実行できなかった試験があれば、実行は失敗する。
Dynamic の末尾には依存する機能が重なる試験が 6 件続くため、このスタックでは連続中断の打ち切りを 7 件に設定して結果を回収する。

新しい失敗は、規範への違反なら issue に起票してから一覧へ足す。
スイートの構成の誤りなら、一覧へ足さず `infra/conformance/` か駆動を直す。
一覧の `test-name` は fnmatch の形を受け付けるが、警告の出ない試験にも当たると「起きなかった警告」になるので、試験を名指しする。
同名の試験で結果が変種によって異なる場合は、一覧の `variant` に違いを指定する。

## 結果の読み方

結果は `.conformance/results/<UTC の時刻>/` に残る（Git の対象外）。

| ファイル | 内容 |
| --- | --- |
| `run-test-plan.log` | 実行器の出力。末尾に試験ごとの結果と、期待外の失敗の一覧がある |
| `*.zip` | スイートが出す計画ごとの記録。試験ごとの要求と応答とログを含む |
| `browser.log` | 駆動が訪問した URL と、到達した画面の種類 |
| `stack.log` | スタックのコンテナのログ |

`browser.log` に `DRIVER FAILED` があれば、駆動が画面を操作できず、スイートがその試験の訪問を待って時間切れにしている。
IdMagic の失敗と取り違えないよう、先に駆動の側を確かめる。
`stayed on idmagic-page` は、IdMagic がエラーの画面か JSON のエラーに留まったことを示し、試験が拒否を期待する場合は正しい結果である。
`upload screenshot` は、試験が求めたスクリーンショットを駆動が送ったことを示す。

## スイートのバージョンを上げる

`scripts/test-conformance.sh` の `suite_tag` と `suite_commit` を同じリリースへ揃えて変え、計画を実行し直す。
試験が増えると期待どおりの失敗の一覧が古くなるので、実行器が報告した差分から一覧を見直す。
