---
depends_on: [wi-102-realm-declarative-config-export-import]
status: pending
authors: ["tn"]
risk: medium
created_at: 2026-12-08
priority: p3
group: tenant-configuration
change_kind: feature
affected_spec:
  - { path: docs/modules/seeding/features/seed-run.md, requirement: REQ-SEEDING-009 }
---

# 構成マニフェストの 2 回目以降の適用で、変更した構成を適用先へ同期できるようにする

## 動機

wi-102 で、テナントの Application と連携先を `configuration` のマニフェストへ書き出し、別の環境の空のテナントへ作れるようになった。
しかし Seeding の適用は作成だけを行い、既存の値との差をすべて `conflict`（REQ-SEEDING-009）とする。
ステージングで構成を変えて書き出し直し、本番へもう一度適用すると、変えた要素がすべて競合で止まる。
環境の昇格を繰り返す運用には、マニフェストの変更を適用先へ反映する動作が要る。

同種の製品は、取り込みで上書きするか（Keycloak の `--override`）、要素ごとに同期か作成だけかを選ばせる（authentik の `present` と `created`）。
Seeding は進捗も前回の適用の内容も保存しないので、現在の値とマニフェストの差が、手動の変更によるものか、マニフェストの変更によるものかを区別できない。
同期を選んだ要素では、手動の変更も上書きすることを、利用者が明示的に選ぶ形にする必要がある。

新しい機能領域で、需要を確かめた利用場面がまだないので、優先度はグループの基準の p3 とする。

## 対象範囲

- マニフェストの要素ごと、または要求ごとに、差分を `conflict` とするか `update` とするかを選ぶ方法を決める。
- `update` に当たる所有者の更新操作（OIDC クライアント、SAML SP、WS-Federation RP、Application）を、通常の更新と同じ検証、監査、イベントを通して Seeding から呼べるようにする。
- 無効の Application の状態を書き出しと適用の対象に加える。
- シークレットのバージョンが変わったときのクライアントシークレットの扱いを決める。

## 対象外

- マニフェストにない要素の削除（authentik の `absent`、Auth0 の `AUTH0_ALLOW_DELETE`）。需要を確かめてから別に扱う。
- Application と連携先以外の種類（wi-26346）。

## 設計

着手時に、authentik の `present` と `created`、Keycloak の部分的な取り込みのポリシー、Auth0 の upsert を比べ、同期の単位とデフォルトを決める。

## 検証

- 書き出し、適用、元の環境での変更、書き出し直し、再適用の後に、適用先がマニフェストと一致することを確かめる往復のテスト。
- 同期を選ばない要素では、従来どおり差分を `conflict` とするテスト。
- `mise run verify`

## リスク

同期は手動の変更を上書きする。
同期をデフォルトにすると、適用先で行った緊急の修正を昇格が黙って消すので、利用者が明示的に選ぶ形にする。
