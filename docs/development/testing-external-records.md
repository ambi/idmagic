# 外部契約の記録の置き場所

この文書は、[外部契約のテスト](testing-external-contracts.md)が定める記録と模倣を、IdMagic のどこに置き、どう取得するかを定める。

開発用サーバーからの記録の取得には、`mise run record-*` のタスクを使う。
形式、再生、照合の共通部品は [`testing_httprecord`](../../idmagic/shared/testing_httprecord) にある。
相手ごとの記録と模倣は、使う範囲で置き場所を決める。

| 使う範囲 | 置き場所 |
| --- | --- |
| 複数のモジュール | `idmagic/shared` |
| 一つのモジュール | そのモジュールの内部 |
| 一つのパッケージ | そのパッケージの `testdata/` とテストファイル |
