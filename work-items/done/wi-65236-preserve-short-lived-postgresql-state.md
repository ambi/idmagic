---
status: completed
---

# PostgreSQL の保守をまたいで期限内の認証状態と拒否判定を保つ

規範仕様の差分はない（`mise run spec-diff`）。
`UNLOGGED` だった 10 テーブルを `LOGGED` にし、期限内の認証と認可の状態、再送の記録、流量制限のカウンタを PostgreSQL のクラッシュ復旧と計画メンテナンスの後も保つ。
データベース設計のテーブル種別の選択は、`UNLOGGED` を判定に影響しない再生成可能なキャッシュに限り、性能目標を下回った場合は PostgreSQL 内の対策を別ストアへの分離より先に選ぶと定めた。
未リリースのため既存環境の変換は行わない。
試験基盤に専用の PostgreSQL を即時停止して再起動する `pgtest.StartCrashable` を加え、WebAuthn のチャレンジ、SAML の AuthnRequest の再送拒否、流量制限が復旧後も保たれることをアダプターの境界で確かめる。
混合負荷での WAL とロック待ちの計測は wi-282 に残る。
