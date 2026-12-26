# 廃止したマネージド型 MCP Gateway

## 概要

IdMagic の `api` プロセスは、MCP の要求を中継せず、上流の資格情報を保管しない。
中継、規則、集約、本人の外部サービスへの接続は、別のプロセスで動く [McpGateway](../../mcp-gateway/README.md) が扱う。
マネージド型は、IdMagic の運用者がそのゲートウェイを運用してテナントへ提供する構成である（[ゲートウェイの管理](../../mcp-gateway/features/management.md)）。

この文書は、廃止した要件の置き換え先を示す。

## 操作

### 廃止した要件

#### REQ-OAUTH2-091 マネージド型の Gateway の上流は、公開パスから決まる公開 URL と、上流の URL と認証の方式を持つ (superseded by REQ-MCPGATEWAY-030)

上流はゲートウェイの管理画面で登録する。

#### REQ-OAUTH2-123 マネージド型の Gateway の規則は上流ごとに保存され、次の要求から適用される (superseded by REQ-MCPGATEWAY-030)

規則はゲートウェイの上流が持つ。

#### REQ-OAUTH2-100 管理者は接続 URL と対応条件を登録後にも確認できる (superseded by REQ-OAUTH2-119)

接続 URL は接続先の画面が示す。

#### REQ-OAUTH2-092 マネージド型は毎回の評価と外向きの防御を通った要求だけを転送する (superseded by REQ-MCPGATEWAY-003)

判定、転送、上限は McpGateway の要件が定める。
テナントごとの流量の制限は [REQ-MCPGATEWAY-040](../../mcp-gateway/features/management.md#req-mcpgateway-040-一つのテナントの要求でほかのテナントの中継を止めない) が定める。

#### REQ-OAUTH2-101 上流の本人の接続を復旧する案内を認可拒否と区別する (superseded by REQ-MCPGATEWAY-036)

本人の接続と案内はゲートウェイの接続画面が扱う。

#### REQ-OAUTH2-135 管理者が選んだ REST API の操作を Gateway のツールとして登録できる (superseded by REQ-MCPGATEWAY-023)

REST の上流はゲートウェイの設定が持つ。

#### REQ-OAUTH2-136 REST の上流は選択された操作のうち認可を満たす要求だけを実行する (superseded by REQ-MCPGATEWAY-024)

REST の上流への変換はゲートウェイが行う。

#### REQ-OAUTH2-129 集約の登録は、マネージド型の Gateway の上流から載せる上流とツールを選んで保存される (superseded by REQ-MCPGATEWAY-034)

集約はゲートウェイの設定が持つ。

#### REQ-OAUTH2-130 集約の URL の `tools/list` は、載せた上流の一覧を名前空間付きで束ね、失敗した上流を除いて返す (superseded by REQ-MCPGATEWAY-034)

一覧の束ね方はゲートウェイの集約の要件が定める。

#### REQ-OAUTH2-131 集約の URL の `tools/call` は、名前空間から上流を決め、集約と上流の両方の割当と上流の規則で評価し、上流ごとの資格情報で転送する (superseded by REQ-MCPGATEWAY-034)

集約の宛先へのスコープの割当が、載せた上流への割当になる。
上流の割当を呼び出しごとに確かめることはしない。

#### REQ-OAUTH2-132 集約の接続先への同意の画面は、集約に載る接続先を示す (superseded by REQ-MCPGATEWAY-034)

IdMagic は集約の構成を持たないので、同意の画面には集約の接続先の名前だけを示す。
