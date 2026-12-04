---
status: completed
---

# Microsoft 365 のアプリと Entra ID の連携の関係を決め、Entra のテナントごとにアプリを持てるようにする

Entra のドメインフェデレーションを Microsoft 365 のアプリが所有する形に変えた（REQ-APPLICATION-019、REQ-WSFEDERATION-001〜004、REQ-FRONTEND-006）。
Entra のテナントごとにアプリを一つ登録し（同じテナント ID は `entra_tenant_in_use` で 409）、ドメイン、IssuerUri はアプリをまたいで一意にする。
Entra はどのテナントからも同じ realm で要求するので、受動、WS-Trust、MEX のエンドポイントをアプリごとの `/wsfed/entra/{application_id}` に分け、共通の `/wsfed` は Entra の realm を拒否する。関門はアプリの ID で割り当てとサインインポリシーを判定する。
保存は `wsfed_relying_parties` の主キーに生成列 `entra_application_key` を加え、Entra のテナント ID に一意索引を置く。既存の連携はスキーマ適用の前のデータ移行で割り当てのないアプリへ移し、移行の後は Graph の構成をアプリごとの URI へ更新する必要がある。
最後のドメインを外してもアプリと連携は残り、ドメインが残る間のアプリの削除は 409 で拒否する。汎用の RP の登録と削除は Entra の連携を扱わない。
画面はアプリの詳細の Microsoft 365 の節とアプリの下のドメインの画面に移し、サイドバーの「Microsoft Entra ID 連携」と旧 URL は互換なしで外した。登録は作成画面の「Microsoft 365」から別の画面で行う。
