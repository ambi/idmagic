---
status: completed
---

# 強制モードの CSP でフロントチャネルのログアウトを届ける

フロントチャネルのログアウトの応答が、既定の CSP に RP の iframe のオリジンだけを許す `frame-src` と、固定の遷移スクリプトのハッシュだけを許す `script-src` を加えるようにした（REQ-OAUTH2-023、REQ-SYSTEM-029）。`frame-ancestors 'none'` と `form-action 'self'` は保つ。
戻り先は「続ける」リンクの `href` に置き、固定のスクリプトが `load` の後にそのリンクへ遷移する。従来の 500 ms の固定の待ち時間を除き、すべての iframe の読み込みを待つ。Keycloak も同じく読み込みの完了で遷移する。
ローカルセッションは応答の前に失効するので、RP に届かなくても失効の結果は変わらない。
`frontend/tests/e2e/front-channel-logout.spec.ts` が Chrome で、自己署名の HTTPS の RP への通知と、その後の戻り先への遷移を観測する。
適合試験のフロントチャネルの計画は、計画の組み込みを扱う wi-48901 で確かめる。
