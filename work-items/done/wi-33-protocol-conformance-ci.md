---
status: completed
---

# OpenID の適合試験が確かめる OIDC の振る舞いを、通常の CI で回る Go のテストで押さえる

OpenID Foundation の適合試験スイート（release-v5.3.5）の OIDC basic の計画にある 38 の試験モジュールを、既存の Go のテスト、足したテスト、条文への違反、採らない任意の機能に分けた。
条文どおりなのにテストのなかった振る舞いには、HTTP の流れのテスト（`oidc_conformance_test.go`）とリフレッシュトークンのユースケースのテストを足した。対象は、ID トークンの公開の JWKS による検証、任意と未知の認可パラメーター、パラメーターの順序、セッションのある `prompt=none`、`max_age` と `auth_time`、`response_type` の欠落、`acr_values`、GET と POST の UserInfo、別のクライアントのリフレッシュトークンである。
足したテストはどれも、本番のコードへ一時的に入れた故障で失敗することを確かめた。
規範の差分はない（`mise run spec-diff`）。

起票時の計画（PR ごとの smoke と夜間の全件）は、利用者の判断で改めた。
スイートは重いので手動で実行する入口（wi-56538）に分け、毎回の CI での保証は Go のテストに置いた。
スイートの組み込みブラウザーは ES モジュールを実行せず、IdMagic の SPA のログイン画面を描画できない。wi-56538 は、スイートの API が示す URL を外部の Chrome で訪問する方式の試作から始める。
条文への違反は、ID トークンの RS256（wi-19032）、POST の認可要求（wi-89417）、`request` と `request_uri` の未対応の応答（wi-29789）として起票した。
