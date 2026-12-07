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
  - { path: docs/modules/seeding/features/configuration-export.md, requirement: REQ-SEEDING-014 }
---

# 構成マニフェストで、Application と連携先以外のテナントの構成も書き出して作れるようにする

## 動機

wi-102 は、構成マニフェストの種類を Application と連携先（OIDC クライアント、SAML SP、WS-Federation RP）に絞った。
テナントの構成には、ほかにもグループ、Application の割り当て、サインインのポリシー、属性のスキーマ、クレームの開示、署名鍵のポリシー、SAML の IdP プロファイル、プロビジョニング、カテゴリー、アイコンがある。
これらを書き出せない間、昇格した環境では Application を手で割り当て、ポリシーを手で作り直す必要がある。
wi-102 の書き出しは、表せない構成を理由とともに報告するので、どの種類が足りないかは報告から分かる。

新しい機能領域で、需要を確かめた利用場面がまだないので、優先度はグループの基準の p3 とする。

## 対象範囲

- 上に挙げた種類から、環境の昇格で必要になる順に種類を選び、種類ごとにマニフェストの文法、所有者の作成操作、ドリフトの比較、書き出しを加える。
- 種類の間の参照（割り当てが指すグループ、SP が指す IdP プロファイル、クレームの規則が指す属性）を、適用の順と計画で解決する。
- 一つの記録が大きくなる場合は、種類ごとに作業項目を分ける。

## 対象外

- User とグループの所属など運用のデータ。バックアップと復元が扱う。
- 2 回目以降の同期（wi-47114）。

## 設計

着手時に、Keycloak のレルムの書き出しと authentik の Blueprint が、各種類と種類の間の参照をどう表すかを比べて、種類の順を決める。

## 検証

- 加えた種類ごとに、書き出し、空のテナントへの適用、もう一度の書き出しで同じマニフェストになる往復のテスト。
- 種類の間の参照の解決できない適用を、書き込みの前に拒否するテスト。
- `mise run verify`

## リスク

種類の間の参照を ID のまま書くと、適用先で参照先が別の ID になる種類（IdP プロファイルなど）で解決できない。
参照を論理キーで書くかを種類ごとに決める。
