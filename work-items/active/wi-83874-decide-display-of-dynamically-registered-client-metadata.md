---
status: pending
authors: [tn]
risk: medium
created_at: 2026-12-02
priority: p3
group: spec-conformance
depends_on: []
change_kind: feature
affected_spec:
  - { path: docs/modules/oauth2/features/client.md, requirement: REQ-OAUTH2-016 }
  - { path: docs/modules/oauth2/features/consent.md, requirement: REQ-OAUTH2-008 }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.RegisterClient }
---

# 動的登録したクライアントの表示情報を認可画面で使うか決める

## 動機

OpenID Foundation の Dynamic 計画は、動的登録で渡したロゴ、プライバシーポリシー、利用規約が見えるログイン画面の画像を求める。
wi-83083 の実行では三つの試験が `REVIEW` になったが、取得した画像にはどの表示情報もなかった。
動的登録の契約には `logo_uri`、`policy_uri`、`tos_uri` がなく、利用者は登録元から渡された案内を認可の判断に使えない。
任意のメタデータの採否から決めるため p3 とする。

## 対象範囲

- 三つのフィールドについて、受け付けるか、認可のどの画面で誰に表示するかを決める。
- 採る場合は、保存、登録応答、画面表示を同じ登録から確かめる。
- 見送る場合は理由を記録し、適合試験の `REVIEW` の読み方へ反映する。

## 対象外

- 管理者が設定するテナントのブランドと、Client ID Metadata Document の表示情報。

## 設計

2026-12-02 に [OIDC Dynamic Client Registration §2、§3.2、§9.1](https://openid.net/specs/openid-connect-registration-1_0.html#ClientMetadata) の本文を確認した。
三つの値は任意であり、§2 はロゴとポリシーの表示を勧告する。
§3.2 は未認識の値を無視することを求める。
スイートが求めるログイン画面と条文がロゴの表示先として挙げる承認時の画面を照合し、主要製品の扱いも調べて決める。

## 計画

表示先、受理する URL の条件、同意を省略した場合の扱いを決め、採るものを仕様に記す。

## タスク

- [ ] T001 条文と主要製品の扱いに照らし、各フィールドの採否と表示先を決める。
- [ ] T002 決定を仕様、必要な実装、適合試験の手順に反映する。

## 検証

- `mise run test-conformance -- --rerun 4` のロゴ、ポリシー、利用規約の画像を確認し、決定どおりの表示になっていることを確かめる。

## リスク

開放した動的登録で受け取る URL はクライアントが指定する。
表示を採る場合は、利用者がリンク先の運営者を取り違えないよう、表示と URL の受理条件を決める。
