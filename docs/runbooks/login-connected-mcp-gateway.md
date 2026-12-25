# ログイン連携型 MCP Gateway の導入と運用

Cloudflare MCP server portal や IBM ContextForge を OIDC のアプリケーションとして登録し、IdMagic の利用者の割当を段階ごとの入口に反映する。
クレームの発行は [REQ-OAUTH2-138](../modules/oauth2/features/token.md) に従う。

## IdMagic の設定

1. 管理コンソールの「MCP サーバー」で、名前と URL を登録し、利用者または Group に段階を割り当てる。
2. Gateway の OIDC アプリケーションを登録する。連携先が指定するコールバック URL と、`openid profile email` など連携先が求めるスコープを設定する。
3. アプリケーションの割り当てに Gateway を利用する User または Group を追加する。
4. アプリケーションの編集画面の OIDC 設定にある「ゲートウェイに公開する MCP サーバーの割り当て」で連携先に公開する MCP サーバーだけを選び、保存する。
5. 連携先に OIDC のクライアント ID、クライアントシークレットと、IdMagic のテナントの探索文書で示す各エンドポイントを設定する。

接続先 `https://mcp.example.com/mcp` に取り消せる変更までの割当がある利用者がログインした場合、ID トークンには次のクレームが載る。

```json
{
  "idmagic_mcp_entitlements": [
    "https://mcp.example.com/mcp#mcp.read",
    "https://mcp.example.com/mcp#mcp.write"
  ]
}
```

## Cloudflare MCP server portal

### OIDC の接続

Cloudflare One の Integrations > Identity providers で OpenID Connect の IdP を追加する。
[Generic OIDC の設定手順](https://developers.cloudflare.com/cloudflare-one/integrations/identity-providers/generic-oidc/) に従い、IdMagic のアプリケーションの情報を設定する。
OIDC Claims に `idmagic_mcp_entitlements` を追加し、Test で `oidc_fields` にクレームの配列があることを確かめる。

### 段階ごとのポータルと Access ポリシー

[MCP server portals の設定手順](https://developers.cloudflare.com/cloudflare-one/access-controls/ai-controls/mcp-portals/) に従い、上流の MCP サーバーを登録する。
同じ接続先に段階ごとのポータルを作り、各ポータルで公開するツールを明示して有効にする。
ツールの追加時に下位の段階へ自動公開しないように、許可リスト方式を設定する。

| ポータル | OIDC Claim の値 | 公開するツール |
| --- | --- | --- |
| 読み取りだけ | `https://mcp.example.com/mcp#mcp.read` | 読み取り |
| 取り消せる変更まで | `https://mcp.example.com/mcp#mcp.write` | 読み取りと取り消せる変更 |
| すべて | `https://mcp.example.com/mcp#mcp.destructive` | すべての許可対象 |

各ポータルの Access ポリシーで IdMagic の IdP を使い、OIDC Claim の名前を `idmagic_mcp_entitlements`、値を表に示した文字列全体とする。
ポータルと上流 MCP サーバーの Access ポリシーの両方を設定し、上流だけの入口や別のポリシーから上位のツールに到達できないことを確かめる。
各ポータルの URL を MCP クライアントへ渡す。

割当を縮小した場合、IdMagic は次にログインして ID トークンを発行するときに値を更新する。
Cloudflare の [Managed OAuth](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/managed-oauth/) の Grant session duration と Access token lifetime を短く設定し、再認証までの時間を抑える。

### SCIM による利用者の停止

1. Cloudflare の Generic OIDC の IdP の設定で Enable SCIM と Enable user deprovisioning を有効にし、発行された SCIM Endpoint と SCIM Secret を取得する。
2. IdMagic の同じ OIDC アプリケーションの詳細から「プロビジョニング」を開く。SCIM Endpoint を接続先に、SCIM Secret を Bearer 認証の認証情報に設定する。
3. 対象範囲をこのアプリに割り当て済みのユーザーとし、ユーザーの作成、更新、無効化、削除を有効にする。ユーザー削除時の方針を削除に設定する。検証用の接続では猶予期間を 0 日にする。
4. テスト利用者が Cloudflare に一度ログインした後、接続テストと個別プロビジョニングを実行する。Cloudflare 側の利用者と IdMagic の User の照合が成功するように `userName` とメールアドレスの属性対応付けを確認する。
5. プロビジョニングタスクの履歴と Cloudflare の SCIM ログを照合し、利用者のリモート側の対応関係ができたことを確認してから停止を試す。

Cloudflare の SCIM の説明では、利用者を SCIM アプリケーションから除くと Access セッションを取り消せる。
新規利用者は先に Cloudflare へのログインが必要になる。
削除は IdMagic の同期タスクが成功した後に反映される。

### 実機での確認

検証環境では、読み取り用の利用者と、すべての段階を割り当てた利用者を作り、MCP クライアントから各ポータル URL へ接続して次の結果を記録する。

| 操作 | 期待結果 |
| --- | --- |
| 読み取りの利用者で各ポータルに接続 | 読み取りのポータルだけで認証とツール実行に成功する |
| すべての利用者で各ポータルに接続 | 3 個のポータルで許可されたツールを実行できる |
| 読み取り用ポータルから変更ツールを名前で直接呼ぶ | 上流で変更が実行されない |
| すべてから読み取りへ割当を縮小して再ログインする | 上位のポータルに到達できない |
| 利用者の無効化を SCIM で反映する | 下流の無効化をログで確認し、既存セッションでのツール実行の可否を記録する |
| テスト利用者を削除し、SCIM の DELETE が成功する | Cloudflare がセッションを取り消し、既存の MCP トークンによるツール実行と再ログインが拒否される |

2026-12-21 時点では Cloudflare Zero Trust の専用検証環境がないため、上の実機検証は未実施である。
実際の SCIM 接続の成立、セッション取り消しから MCP の呼び出しが拒否されるまでの時間、各ポータルの拒否結果は [#214](https://github.com/ambi/idmagic/issues/214) に記録する。

## IBM ContextForge

[Generic OIDC の設定](https://ibm.github.io/mcp-context-forge/manage/sso-generic-oidc-tutorial/) に従って IdMagic を登録する。
`SSO_GENERIC_GROUPS_CLAIM=idmagic_mcp_entitlements` を設定し、接続先と段階の文字列を `team_mapping` で仮想サーバーにアクセスできるチームへ対応付ける。
管理者のロールは別に管理し、段階のクレームによるチームのロールは `member` とする。
仮想サーバーを段階ごとに作り、該当するチームだけに見えるようにして許可するツールを選ぶ。

カスタムクレームの名前は [ContextForge の設定](https://ibm.github.io/mcp-context-forge/manage/configuration/) と[チームへの対応付けの説明](https://github.com/IBM/mcp-context-forge/discussions/5655) で確認した。
ID トークンだけのクレームで対応付けが成立すること、再ログイン後にチームの所属が縮むこと、既存の MCP セッションから上位の実行が拒否されることは実機で確認する必要がある。
確認結果は [#214](https://github.com/ambi/idmagic/issues/214) に記録する。
