---
status: pending
authors: [tn]
risk: medium
created_at: 2026-11-30
priority: p2
group: spec-conformance
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/oauth2/features/authorization.md, requirement: REQ-OAUTH2-103 }
  - { path: docs/modules/oauth2/standards.md, requirement: OIDC-CORE-REQUEST-OBJECT-UNSUPPORTED }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.Authorize }
---

# request object の拒否を、request object が求めた応答方式で返す

## 動機

2026-11-30 に wi-46371 で `response_mode=form_post` を実装し、`mise run test-conformance` で `oidcc-formpost-basic-certification-test-plan` を実行した。
次の二つの試験が中断した（結果は `.conformance/results/20261129T162057Z/run-test-plan.log`）。

- `oidcc-unsigned-request-object-supported-correctly-or-rejected-as-unsupported`
- `oidcc-request-uri-unsigned-supported-correctly-or-rejected-as-unsupported`

スイートは `response_mode=form_post` を request object の中にだけ書き、外側のクエリには書かない。
IdMagic は request object を読まずに `request_not_supported` と `request_uri_not_supported` で拒否する（OIDC-CORE-REQUEST-OBJECT-UNSUPPORTED）ので、外側にない `response_mode` を知らず、拒否を query で返す。
スイートは拒否も POST で届くことを求め（`AbstractOIDCCServerTest.processCallback` の `CheckCallbackHttpMethodIsPost`）、本文に `error` がないので試験を中断する。
中断した試験は `expected-failures.json` で吸収できない（[適合試験スイート](../../docs/development/conformance-suite.md#期待どおりの失敗と省略)）。

## 対象範囲

- 拒否する request object から、拒否の配送方式だけのために `response_mode` を読むかを決める。
  値渡しの `request` は、署名を検証せずに payload を読める。
  参照渡しの `request_uri` は、取得しない限り読めない。
- 読む場合は、読んだ値を拒否の配送方式だけに使い、ほかのパラメーターには使わない。
- 決めた扱いを REQ-OAUTH2-103 と OIDC-CORE-REQUEST-OBJECT-UNSUPPORTED に書き、テストと適合試験で確かめる。

## 対象外

- request object への対応（JAR）。[[wi-293-request-object-jar-and-jarm-signed-authorization-messages]] が扱う。JAR を実装すれば、この二つの試験は request object を処理する経路で通る。

## 設計

### 未解決の問い

- 検証していない payload の値で応答方式を選んでよいか。応答先は登録済みの `redirect_uri` に確定しており、選べる値は IdMagic が提供する `query` と `form_post` だけなので、改ざんで変わるのは配送の形だけである。
- `request_uri` の拒否を POST で届けるには外部 URL の取得が要る。取得は SSRF の面を増やすので、wi-293 の JAR の実装に任せるかを決める。
- 主要な製品（Keycloak、node-oidc-provider）が request object を拒否するとき、どの応答方式で返すかを着手時に調べる。

## タスク

- [ ] T001 [Research] 主要な製品の扱いを調べ、方針を決める。
- [ ] T002 [Spec] 要件と標準の宣言を更新する。
- [ ] T003 [App] 実装と、その RED と GREEN。
- [ ] T004 [Verify] `mise run test-conformance` で form_post の計画の二つの試験を確かめる。

## 検証

- `response_mode=form_post` を request object の中にだけ書いた要求の拒否が、決めた方式で届くこと。
- `mise run test-conformance` の form_post の計画で、二つの試験が中断しないこと。

## リスク

検証していない値を読む範囲を広げると、request object の中身を信頼したと誤解される実装へ広がりやすい。読む値を配送方式に限ることをテストで固定する。
