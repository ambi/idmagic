# 別製品の Gateway で IdMagic の割当を執行する

IdMagic で接続先と Agent の割当を管理し、Gateway は JWT の署名、発行者、audience、有効期限とスコープを検証してツールを制限する。
Gateway から要求ごとに IdMagic 固有の評価 API を呼ぶ必要はない。
ツールの分類、引数の制限、呼び出し先、流量制限、承認の条件と上流の資格情報は Gateway 側で管理する。

## 接続先とトークンの設定

1. Gateway の公開 MCP URL を IdMagic の接続先の `resource` として登録する。
2. DPoP を検証しない Gateway では、接続先の `dpop_bound_access_tokens_required` を明示的に `false` にする。
3. Agent とクライアントの資格情報を登録し、その接続先の段階を割り当てる。
4. クライアントは IdMagic の token エンドポイントに同じ `resource` を指定する。
5. Gateway には IdMagic の発行者、JWKS と同じ audience を設定する。

Gateway や経路ごとの audience は、その接続先の URL だけに限定する。
同じ発行者と JWKS を使っていても、別の接続先の URL を `audiences` や `allowedAudience` の共通の一覧に足さない。
そうすると、別の接続先のトークンを受け入れてしまうためである。

段階と発行されるスコープは次のように対応する。

| IdMagic の割当 | 発行できる段階のスコープ |
| --- | --- |
| 閲覧だけ（`use_read`） | `mcp.read` |
| 取り消せる変更まで（`use_reversible`） | `mcp.read`、`mcp.write` |
| すべて（`use_all`） | `mcp.read`、`mcp.write`、`mcp.destructive` |

Gateway はツールをこの段階に分類し、必要なスコープを空白で区切った値として照合する。
`mcp.write` を文字列の部分一致で調べず、未知のツールは許可しない。

設定を省略した接続先と属性のない既存の登録では、送信者の束縛が必要になる。
DPoP の証明も mTLS の束縛もない要求はトークンを得られない。
既存の Bearer 利用を続ける場合は、管理者が対象を確認してから、その接続先だけで設定を無効にする。
一括してすべての接続先を無効にする移行は行わない。

`false` の接続先では、クライアントが有効な DPoP 証明を付けても、アクセストークンは `Bearer` になり、`cnf.jkt` を持たない。
その要求でリフレッシュトークンを発行する場合、更新用の鍵の束縛は残り、更新とローテーションには同じ鍵の証明が必要になる。
mTLS の束縛、クライアントに必須の DPoP と FAPI の条件は解除されない。
送信者に束縛された subject token やアサーションを Bearer に変えて償還することもできない。

## agentgateway

### JWT と CEL の設定

次は agentgateway v1.8.1 の設定例である。
IdMagic の接続先を `https://agentgateway.example/mcp` とし、DPoP の設定を不要にする。
`issuer` と `jwks.url` は実際の IdMagic のテナントに合わせる。
この例では TLS の前段が公開 URL からローカルのポート 3000 へ転送する。

```yaml
binds:
- port: 3000
  listeners:
  - routes:
    - policies:
        mcpAuthentication:
          mode: strict
          issuer: https://idp.example/realms/default
          audiences: [https://agentgateway.example/mcp]
          jwks:
            url: https://idp.example/realms/default/jwks
          resourceMetadata:
            resource: https://agentgateway.example/mcp
            scopesSupported: [mcp.read, mcp.write]
            bearerMethodsSupported: [header]
        mcpAuthorization:
          rules:
          - 'mcp.tool.name == "read_document" && has(jwt.scope) && "mcp.read" in jwt.scope.split(" ")'
          - 'mcp.tool.name == "write_document" && has(jwt.scope) && "mcp.write" in jwt.scope.split(" ")'
      backends:
      - mcp:
          targets:
          - name: documents
            mcp:
              host: http://127.0.0.1:3001/mcp
```

`mcpAuthorization` は未許可のツールを `tools/list` から外し、`tools/call` も拒否する。
一覧から隠すだけで呼び出しを許可する構成にはしない。
この設定にない削除や公開のツールは、スコープにかかわらず許可されない。
引数の値は `mcpAuthorization` の変数には含まれないため、引数の制限が必要なツールには agentgateway の別の規則を設定する。

### 実物での再現

Docker を起動し、リポジトリのルートで次を実行する。

```sh
mise run test-agentgateway
```

タスクは `mise.toml` でダイジェストまで固定した agentgateway v1.8.1 を使う。
IdMagic の公開管理 API で Agent、接続先と割当を準備し、正式な token エンドポイントが発行した JWT を実物の agentgateway に渡す。
上流は Go MCP SDK の通常のサーバーで、IdMagic 固有の認可を持たない。
Docker からホストへの HTTP 転送はテスト用であり、SDK の localhost の Host 検査は無効にしない。

| 検査 | 観測する結果 |
| --- | --- |
| DPoP 証明を付けた発行 | DPoP 不要の接続先には、`cnf.jkt` のない Bearer トークンを返す |
| 閲覧の割当だけ | 一覧は `read_document` だけになり、読み取りの実行回数が増える |
| 同じトークンで更新 | `write_document` の呼び出しを拒否し、上流の更新回数が増えない |
| 別の接続先のトークン | audience の不一致で接続を拒否する |
| 取り消せる変更までの割当 | 新しいトークンでは両方が一覧に出て、更新の実行回数が増える |
| IdMagic との通信 | JWKS 以外の IdMagic 向け HTTP 要求を使わず、独自の評価 API を呼ばない |

検査の本体は `backend/shared/http/server_http/agentgateway_e2e_test.go` にある。
結果は `.verification/test-agentgateway.json` に出る。

## AgentCore Gateway

**AWS は使っておらず、以下は公式文書に基づく設定とインターセプターの例である。実機での相互運用は未確認である。**

### 入口の JWT 認証

IdMagic には AgentCore Gateway の公開 MCP URL を接続先として登録し、DPoP を不要にする。
Gateway の authorizer は `CUSTOM_JWT` とし、Discovery は IdMagic のテナントの `/.well-known/openid-configuration` を指定する。
`allowedAudience` は接続先の `resource` と同じ URL に限定する。
`allowedScopes` に `mcp.read` を設定しても、ツール単位の段階は判定できないので、インターセプターでも検査する。

次は Gateway の作成または更新に渡す設定の抜粋である。
Lambda の ARN と audience は実際の値に置き換える。

```json
{
  "authorizerType": "CUSTOM_JWT",
  "authorizerConfiguration": {
    "customJWTAuthorizer": {
      "discoveryUrl": "https://idp.example/realms/default/.well-known/openid-configuration",
      "allowedAudience": ["https://agentcore-gateway.example/mcp"],
      "allowedScopes": ["mcp.read"]
    }
  },
  "interceptorConfigurations": [{
    "interceptor": {"lambda": {"arn": "<Lambda の ARN>"}},
    "interceptionPoints": ["REQUEST", "RESPONSE"],
    "inputConfiguration": {"passRequestHeaders": true}
  }]
}
```

### ツールのスコープを検査する例

REQUEST は未許可の呼び出しを上流へ送らず、RESPONSE は一覧から未許可のツールを除く。
Lambda の環境変数 `TOOL_SCOPES` に、実際の一覧に出る完全なツール名と必要なスコープの JSON オブジェクトを入れる。
たとえば読み取りの名前には `mcp.read`、更新には `mcp.write` を対応させる。
未登録の名前は拒否する。

次の例の JWT のデコードは署名検証ではない。
`CUSTOM_JWT` が署名、発行者、audience と有効期限を検証した後に呼ぶことを前提に、検証済みの Authorization ヘッダーからスコープだけを読む。
Lambda をほかの入口から呼べないように IAM の権限をその Gateway に限定する。
この前提なしに、例を独立した認証処理として使うことはできない。

```python
import base64
import json
import os

TOOL_SCOPES = json.loads(os.environ["TOOL_SCOPES"])


def lambda_handler(event, context):
    data = event["mcp"]
    request = data["gatewayRequest"]
    body = request["body"]
    headers = {k.lower(): v for k, v in request["headers"].items()}
    scheme, _, token = headers["authorization"].partition(" ")
    if scheme.lower() != "bearer":
        raise ValueError("Bearer token required")
    claims = json.loads(base64.urlsafe_b64decode(token.split(".")[1] + "==="))
    scope = claims.get("scope")
    if not isinstance(scope, str):
        raise ValueError("scope required")
    scopes = set(scope.split())

    def allowed(name):
        return name in TOOL_SCOPES and TOOL_SCOPES[name] in scopes

    response = data.get("gatewayResponse")
    if response is not None:
        if body["method"] == "tools/list" and "result" in response["body"]:
            result = response["body"]["result"]
            result["tools"] = [t for t in result["tools"] if allowed(t["name"])]
        return {"interceptorOutputVersion": "1.0", "mcp": {
            "transformedGatewayResponse": response
        }}

    method = body["method"]
    permitted = method in {"initialize", "notifications/initialized", "ping", "tools/list"}
    if method == "tools/call":
        permitted = allowed(body["params"]["name"])
    if not permitted:
        return {"interceptorOutputVersion": "1.0", "mcp": {
            "transformedGatewayResponse": {"statusCode": 403, "body": {
                "jsonrpc": "2.0", "id": body.get("id"),
                "error": {"code": -32001, "message": "forbidden"}
            }}
        }}
    return {"interceptorOutputVersion": "1.0", "mcp": {
        "transformedGatewayRequest": {"body": body}
    }}
```

`passRequestHeaders` は両方の時点で必要である。
イベントと Authorization ヘッダー、トークン、資格情報をログに書かない。
例外や不正なイベントで呼び出しを通すフォールバックを設けない。
ページ分割した一覧、ストリーミング、未知のメソッドと Lambda の失敗時の結果は実環境で別途確かめる。
上流の認証は Gateway 側の資格情報として設定し、入口の Bearer トークンをそのまま上流へ渡さない。

## 取り消しと監査の範囲

この構成の Gateway は、発行時に割当から絞ったスコープを JWT の期限まで使う。
割当の削除、Agent の停止、接続先の設定変更が、すでに発行した JWT を各 Gateway で即時に無効にすることは保証しない。
IdMagic は新しい発行を止め、Gateway は期限を検査する。
短いトークン期限を接続先に設定し、それより早い取り消しが必要なら、選んだ製品の取り消し機能を別途設計する。

発行と設定の変更は IdMagic の監査で、個々のツールの許可と拒否は Gateway の監査で確認する。
Gateway の判断が IdMagic の `ResourceAccessEvaluated` に毎回記録される構成ではない。

## 参照した公式文書

- [agentgateway の MCP 認証の設定例（v1.8.1）](https://github.com/agentgateway/agentgateway/blob/v1.8.1/examples/mcp-authentication/config.yaml)
- [agentgateway の MCP 認可](https://agentgateway.dev/docs/standalone/latest/documentation/configuration/security/authorization/mcp-authz/)
- [AgentCore Gateway の入口の認証](https://docs.aws.amazon.com/bedrock-agentcore/latest/devguide/gateway-inbound-auth.html)
- [AgentCore Gateway のインターセプターの設定](https://docs.aws.amazon.com/bedrock-agentcore/latest/devguide/gateway-interceptors-configuration.html)
- [AgentCore Gateway のインターセプターの入出力](https://docs.aws.amazon.com/bedrock-agentcore/latest/devguide/gateway-interceptors-types.html)
