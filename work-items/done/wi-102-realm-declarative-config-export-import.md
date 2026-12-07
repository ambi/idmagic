---
status: completed
---

# テナントの Application と連携先を構成マニフェストへ書き出し、別の環境へ同じ構成を作れるようにする

Seeding に `configuration` プロファイルと、マニフェストの `application` の要素を加えた（REQ-SEEDING-001、002、004、007 を変更）。
`configuration` は realm で指定した既存のテナントへ書き込み（REQ-SEEDING-011）、本番でも受け付ける。シークレットはステージングと本番で `file` の提供元に限る。
`application` の要素は、連携先（OIDC クライアント、SAML SP、WS-Federation RP）を作ってから、関連付けた Application を作る。既存の値と異なる要素と、有効なシークレットのどれとも一致しないクライアントは競合とする（REQ-SEEDING-012）。
書き出し元のテナントが同じ DB にあり、書き込み先と異なる場合は、ID が衝突するので計画の前に拒否する（REQ-SEEDING-013）。
`idmagic-seed export -tenant <realm>` は、テナントの Application と連携先を ID の昇順の構成マニフェストにする（REQ-SEEDING-014）。クライアントシークレットは `file` の `clients/<client_id>` の参照に置き換え、表せない構成は理由とともに報告する（REQ-SEEDING-015）。
マニフェストの項目は Seeding が所有する型で表し、所有者の型の全フィールドを、書き出す項目か除く項目の表へ分類させるテストで、書き出しの取りこぼしを検出する。
クライアントシークレットの照合規則は `OAuth2Client.AcceptsClientSecret` に移し、トークンエンドポイントと Seeding が共有する。
マニフェストの読み込みは、アンカーとエイリアスを構文木から探すようにし、引用した値の ` & ` を誤って拒否しなくなった。
2 回目以降の同期は wi-47114、ほかの構成の種類は wi-26346 で扱う。
