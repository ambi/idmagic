# モジュールの設計

モジュールの設計で使う判断基準は[設計ガイドライン](../design/application/design-guidelines.md)が定める。変更に関係する節を選ぶ。

## 境界を選ぶ判断手順

モジュールの追加や統合、公開範囲の拡大、依存の追加、データの所有者の変更では、[境界を選ぶ判断手順](../design/application/design-guidelines.md#境界を選ぶ判断手順)に沿って候補を比較する。比較結果は[モジュール境界の変更](workflow.md#モジュール境界の変更)に従って issue に記録する。

## モジュール内の構成

- [モジュールの深さと情報隠蔽](../design/application/design-guidelines.md#モジュールの深さと情報隠蔽)で、判断を隠す範囲と公開する操作を決める。
- [依存の向きと差し替え点](../design/application/design-guidelines.md#依存の向きと差し替え点)と[アダプターと表現](../design/application/design-guidelines.md#アダプターと表現)で、実装の依存先とデータ変換の位置を決める。
- [型の所有と不変条件](../design/application/design-guidelines.md#型の所有と不変条件)と[失敗の表し方](../design/application/design-guidelines.md#失敗の表し方)で、値を検証する場所と失敗を返す形式を決める。
- [一貫性の境界と永続化](../design/application/design-guidelines.md#一貫性の境界と永続化)と[作用の境界](../design/application/design-guidelines.md#作用の境界)で、状態の確定方法と外部への作用を決める。
