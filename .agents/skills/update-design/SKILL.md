---
name: update-design
description: モジュールの境界、公開範囲、全体構造、技術、ランタイムの構成、主要な設計ガイドラインの変更を、担当する現在状態の設計文書へ反映する。issue の実装がそれらを変えたときに使う。
---

# 現在状態の設計の更新

設計文書は `docs/design/` とモジュールの文書（`docs/modules/`）にある。
どの事実をどの文書が持つかは[一次情報源の割り当て](../../../docs/formats/documentation-guide.md#一次情報源の割り当て)に従う。

1. 変更した事実を所有する最小の文書を、割り当てから選ぶ。
2. 境界の変更では、issue の設計節に記録した候補の比較に基づき、責務、公開範囲、データの所有者、索引を更新する。
   コードから導ける依存の辺は文書へ複製しない。
3. 信頼境界、主体、外部連携、シークレット、個人データを変えたら、[脅威モデル](../../../docs/design/security/threat-model.md)の該当箇所を更新する。
4. 作業固有の代替案、計画、履歴は issue に残し、現在の設計を issue や Pull Request へ委ねない。
   公開契約は TypeSpec、外から観測する振る舞いは仕様へ反映する。
5. `mise run check-spec` と `mise run check-boundaries` を通す。

代替案を比べて決め、作業が終わっても効き続ける判断は判断記録に書く。
複数のアーキテクチャ文書に作用する判断は `docs/design/architecture/decisions.md`、一つのモジュールに閉じる判断はそのモジュールの `decisions.md` に置く。
その作業の中だけで効く判断は issue に残す。
