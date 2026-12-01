---
status: pending
authors: [tn]
risk: low
reversibility: reversible
created_at: 2026-12-02
priority: p2
group: development-process
depends_on: []
change_kind: tooling
spec_impact: { kind: none, reason: "適合試験のスタックにバックチャネル配送の実行環境を用意する。製品の配送契約と非公開 IP の保護は変えない。" }
---

# 適合試験スタックからバックチャネルのログアウトを届ける

## 動機

適合試験の Compose 構成では API がメモリのジョブキューを使い、配送のジョブを処理する worker が起動しない。
また、Compose の別名 `localhost.emobix.co.uk` は非公開 IP に解決され、製品の配送用 HTTP クライアントが接続を拒否する。
スイートの証明書は自己署名なので、接続先の信頼も構成する必要がある。
この構成では、ログアウトが受理された後の `backchannel_logout_uri` への配送をスイートで検査できない。

## 対象範囲

- API が登録したジョブを処理し、試験 RP へ署名済みログアウトトークンを届ける、使い捨ての構成を用意する。
- スイートで実際に受信したトークンと、ログアウト後のセッションの状態を確かめる。

## 対象外

- 製品の非公開 IP の保護や TLS 検証を緩める変更。
- ログアウト後の戻り先の動的登録は [wi-88700](../done/wi-88700-register-post-logout-redirect-uris.md)、計画の組み込みは [wi-48901](wi-48901-add-the-oidc-logout-conformance-plans.md) で扱う。

## 設計

2026-12-02 に [OpenID Connect Back-Channel Logout 1.0 の本文 2.5 節](https://openid.net/specs/openid-connect-backchannel-1_0.html#BCRequest) と [OpenID Foundation の OP ログアウト試験の手順](https://openid.net/certification/connect_op_logout_testing/) を確認した。
スイートは `backchannel_logout_uri` に届く `logout_token` の POST と、ログアウト後の戻り先への遷移の両方を待つ。
共有 PostgreSQL と製品の worker を使う構成と、既存の HTTP 統合テストが使う配送クライアントの差し替えを隔離した試験環境で使う構成を比べる。
選定には、実際のジョブ実行を検証できること、配送先を試験の RP に限定できること、製品の保護を保持できることを求める。

## 計画

最初に worker と API が同じキューと署名鍵を使い、試験の TLS 宛先へ到達できる構成を選ぶ。
ログアウト後の戻り先の動的登録が直った後にフロー全体を確認する。

## タスク

- [ ] T001 [Design] ジョブ、署名鍵、配送先の組み立てを決める。
- [ ] T002 [Stack] 試験専用の配送の経路を構成する。
- [ ] T003 [Verify] スイートの RP が配送を受信し、署名とクレームを検証することを確かめる。

## 検証

- `mise run test-conformance` の Back-Channel Logout 正常系で、スイートがログアウトトークンを受信し、後続の `prompt=none` まで完了することを確かめる。

## リスク

worker の既定のポーリング間隔は 2 秒で、一回目の失敗後の再試行は最大 30 秒の待機から始まる。
初回配送が成功する構成を確認し、再試行に依存した成功を避ける。
