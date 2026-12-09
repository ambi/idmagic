---
status: completed
---

# ルーターのエラー画面で、サーバーの失敗と権限の不足を認証の失敗として表示しない

ルーターのエラー画面が、サーバーの失敗（5xx）と接続の失敗を再読み込みの導線で、ポータル（管理コンソール、アカウントポータル、システムコンソール）の 403 と 404 を権限の不足、見つからないとポータルの最初の画面への導線で示し、どれにも再ログインを出さないようにした（REQ-FRONTEND-008 を追加）。
認証フローの画面の 4xx、401、状態のない失敗は、従来どおり認証の失敗として表示する。
`AuthenticationAPIError` は応答の HTTP の状態を `status` に持ち、`fetch` の拒否は `AuthenticationAPIError` の子ではない `NetworkError` として投げる。
UI 設計の表示状態と、共通エラー表示の宛先（`IdMagicUi.Destinations`）の説明を種類ごとの表示に合わせた。
同種の製品（Keycloak、Okta、Microsoft Entra、Google Admin）はどれも権限の不足やサーバーの失敗に再ログインを出さず、Keycloak はサーバーの失敗に再読み込みを出す。
