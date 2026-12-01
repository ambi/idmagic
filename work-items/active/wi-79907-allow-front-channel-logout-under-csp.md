---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-12-02
priority: p1
group: spec-conformance
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/oauth2/features/logout.md, requirement: REQ-OAUTH2-023 }
  - { path: docs/modules/oauth2/standards.md, requirement: OIDC-FRONTCHANNEL-IFRAME }
  - { path: docs/modules/oauth2/standards.md, requirement: OIDC-FRONTCHANNEL-BEST-EFFORT }
---

# 強制モードの CSP でフロントチャネルのログアウトを届ける

## 動機

`renderFrontChannelLogout` は RP を読み込む iframe と、ログアウト後の戻り先に遷移するインラインスクリプトを返す。
既定のレスポンスヘッダーは `default-src 'none'` を強制し、このレスポンスには `frame-src` と `script-src` の指定がない。
ブラウザーでは両方がブロックされる。
既存の `TestEndSessionFrontChannelLogout_OIDC_FRONTCHANNEL_IFRAME` は HTML の内容を検査するため、ブラウザーから RP への到達は別に確かめる必要がある。

## 対象範囲

- ログアウトのレスポンスに必要な iframe の読み込みと戻り先への遷移を、強制モードの CSP の下で通す。
- 到達した RP が `iss` と `sid` を受け取り、到達できない RP があってもローカルセッションは失効することを確認する。

## 対象外

- ログアウト後の戻り先の動的登録は [wi-88700](../done/wi-88700-register-post-logout-redirect-uris.md) で扱う。
- 認定計画の組み込みは [wi-48901](wi-48901-add-the-oidc-logout-conformance-plans.md) で扱う。

## 設計

2026-12-02 に [OpenID Connect Front-Channel Logout 1.0 の本文 2 節と 3 節](https://openid.net/specs/openid-connect-frontchannel-1_0.html#RPLogout) を確認した。
OP は登録先の URI を iframe の `src` として返し、利用者のブラウザーが RP に通知する。
既存の自動送信フォームと同じく、応答ごとの CSP とスクリプトのハッシュまたは nonce の利用を比較する。
全応答に適用する CSP を緩めると他の画面にも許可が広がるため、ログアウト応答で必要な RP のオリジンとスクリプトに限定する。

## 計画

有効な戻り先とフロントチャネル通知先を持つ RP で、実ブラウザーから通知先と戻り先への要求を観測する。
同じ応答で埋め込み先とスクリプトの許可範囲を検査する。

## タスク

- [ ] T001 [Acceptance] CSP を強制したときの iframe と戻り先の到達を Chrome で確かめる。
- [ ] T002 [HTTP] 必要な埋め込み先とスクリプトの許可をログアウト応答に限定する。
- [ ] T003 [Verify] 到達できない RP がある場合もローカルセッションが失効することを確かめる。

## 検証

- `mise run test-go-package -- ./backend/shared/http/server_http` でレスポンスとローカルセッションの失効を検証する。
- Chrome を使う試験で RP の受信と戻り先への遷移を確認する。wi-88700 の完了後は `mise run test-conformance` のフロントチャネル試験でも確認する。

## リスク

CSP の変更は埋め込み先やスクリプトの許可を広げる可能性がある。
対象のレスポンスと、登録済みの RP のオリジンに範囲を絞る。
