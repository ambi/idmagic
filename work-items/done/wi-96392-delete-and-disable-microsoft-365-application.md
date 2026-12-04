---
status: completed
---

# 連携したドメインを外した Microsoft 365 のアプリを削除でき、削除できない理由を画面で示す

REQ-APPLICATION-019 に、ドメインの有無を削除と同じ確定の中で連携を固定して判定することと、画面の案内を加えた。画面の宣言（`AdminApplicationPages`）には、詳細の削除が案内に留まる遷移を二つ加えた。
PostgreSQL では、Application の削除が Application の行の後に WsFederation の結び付け（`PrepareApplicationDeletionInTx`）で Entra の連携の行を固定し、ドメインが残れば `ErrEntraFederationDomainsRemain` で拒否する。メモリでは `DeleteEntra` が同じ判定で拒否する。HTTP ハンドラーの確定の外の事前の判定は消した。
`deletion_protected` を REQ-APPLICATION-017 のとおり組み込みのクライアントだけに戻し、Microsoft 365 のアプリでも削除のボタンを表示する。ドメインが残る間に削除を選ぶと、詳細はドメインの詳細への入口と、編集で状態を無効にする案内を表示し、`entra_relying_party` の 409 でも同じ案内を出してドメインを取り直す。一覧は 409 を同じ文言で示す。
編集の画面は、Microsoft 365 のアプリかを realm で判定して WS-Fed の設定を隠す。Okta と同じく連携の解除を削除の前提にし、削除の前の無効化は必須にしない。
