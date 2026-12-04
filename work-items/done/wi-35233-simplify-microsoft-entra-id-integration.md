---
status: completed
---

# Microsoft Entra ID 連携の設定を簡潔にし、Microsoft 365 のアプリから利用者のアクセスを管理できるようにする

REQ-FRONTEND-006 で「Microsoft Entra ID 連携」の名称をそろえ、設定、外部への適用、設定の照合、サインイン確認の順に案内する。
REQ-WSFEDERATION-007 で、接続先と検証済みドメインを確認してから適用する PowerShell と、確認ファイルを読み取り専用で作る PowerShell をドメイン詳細に追加した。

REQ-APPLICATION-007 と REQ-APPLICATION-019 で、既存の Entra ID の定型 RP を最初の割り当てとともに Microsoft 365 のアプリに関連付ける専用操作を定めた。
WS-Federation と WS-Trust は共通の割り当てとサインインポリシーを使い、Microsoft 365 の入口をポータルに表示する。
関連付けは管理者が対象ドメインとアクセス条件を確認してから行い、既存の信頼設定を保持する。
アプリのプロトコル設定とクレームは Entra ID の定型設定が管理する。

REQ-WSFEDERATION-001 で、最後のドメインとアプリを削除する前に、切り戻しと管理者が確認したアプリの ID を照合する。
管理発行の API アクセストークンには連携とアプリの両方の変更権限を求める。
Graph による直接適用は WI-33604、実テナントでの相互運用の確認は WI-79 が扱う。
