namespace IdMagicUi;

model AdminConsentPages {
  @page(#{...adminContext, id: "admin-consents", name: "同意と委任", entry: "管理メニュー", purpose: "利用者の同意を確認して取り消し、Agent への委任を確認する", content: #["ユーザー、アプリケーション、スコープと期限", "検索と再取得", "同意の取消確認", "Agent 委任の一覧"]}) @category(Category.consent)
  list: PageData<{
    @transition(#{...update, event: "検索または再取得", result: "対象の同意と委任を表示する"}, AdminConsentPages.list) @uses(IdMagic.OAuth2.Operations.ListAdminConsents, IdMagic.OAuth2.Operations.ListAdminAgentDelegations) refresh: unknown;
    @transition(#{...update, event: "取消を確認", result: "対象の同意を取り消し一覧を更新する"}, AdminConsentPages.list) @uses(IdMagic.OAuth2.Operations.RevokeAdminConsent) revoke: unknown;
  }, ListStates>;
}

model CrossAppAccessPages {
  @page(#{...adminContext, id: "admin-cross-app-access", name: "Cross App Access", entry: "管理メニュー", purpose: "Cross App Access の発行と受け入れの許可を管理する", content: #["発行の許可と受け入れの許可の一覧", "再取得、追加と削除の確認"]}) @category(Category.authorization)
  list: PageData<{
    @transition(#{...update, event: "再取得または削除を確認", result: "発行と受け入れの許可を更新する"}, CrossAppAccessPages.list) @uses(IdMagic.OAuth2.Operations.ListAdminCrossAppAccessIssuePolicies, IdMagic.OAuth2.Operations.ListAdminCrossAppAccessRedeemPolicies, IdMagic.OAuth2.Operations.DeleteAdminCrossAppAccessIssuePolicy, IdMagic.OAuth2.Operations.DeleteAdminCrossAppAccessRedeemPolicy) refresh: unknown;
    @transition(#{event: "発行の許可を追加"}, CrossAppAccessPages.issue) issue: unknown;
    @transition(#{event: "受け入れの許可を追加"}, CrossAppAccessPages.redeem) redeem: unknown;
  }, ListStates>;
  @page(#{...adminContext, id: "admin-cross-app-access-new-issue", name: "発行の許可の追加", entry: "Cross App Access", purpose: "対象アプリと発行できる範囲を登録する", content: #["一覧から選ぶ要求元のクライアントとシングルサインオンのアプリケーション", "認可サーバー、リソースとスコープ", "authorization_details の種類を置く詳細設定", "作成とキャンセル"]}) @category(Category.authorization)
  issue: PageData<{
    @transition(#{event: "追加", condition: "登録が成功", result: "許可の一覧へ戻る"}, CrossAppAccessPages.list) @uses(IdMagic.OAuth2.Operations.ListAdminOAuth2Clients, IdMagic.Application.Operations.ListAdminApplications, IdMagic.OAuth2.Operations.CreateAdminCrossAppAccessIssuePolicy) save: unknown;
    @transition(#{event: "キャンセル"}, CrossAppAccessPages.list) cancel: unknown;
  }>;
  @page(#{...adminContext, id: "admin-cross-app-access-new-redeem", name: "受け入れの許可の追加", entry: "Cross App Access", purpose: "受け入れる発行者と利用範囲を登録する", content: #["一覧から選ぶ ID プロバイダーとクライアント", "スコープ", "作成とキャンセル"]}) @category(Category.authorization)
  redeem: PageData<{
    @transition(#{event: "追加", condition: "登録が成功", result: "許可の一覧へ戻る"}, CrossAppAccessPages.list) @uses(IdMagic.OAuth2.Operations.ListAdminOAuth2Clients, IdMagic.OAuth2.Operations.CreateAdminCrossAppAccessRedeemPolicy) save: unknown;
    @transition(#{event: "キャンセル"}, CrossAppAccessPages.list) cancel: unknown;
  }>;
}

model McpResourceServerPages {
  @page(#{...adminContext, id: "admin-mcp-resource-servers", name: "MCP サーバー", entry: "管理メニュー", purpose: "AI アプリが使う MCP サーバーを管理する", content: #["名前、URL と状態", "選択した対象の使い始めるまでの手順、編集と削除の確認", "Gateway が使う MCP サーバーの削除の拒否", "ゲートウェイ コンソールへの入口と、使う場合の説明"]}) @category(Category.agents)
  list: PageData<{
    @transition(#{...update, event: "再取得または削除を確認", result: "MCP サーバーの一覧を更新する"}, McpResourceServerPages.list) @uses(IdMagic.OAuth2.Operations.ListAdminMcpResourceServers, IdMagic.OAuth2.Operations.DeleteAdminMcpResourceServer) refresh: unknown;
    @transition(#{event: "登録"}, McpResourceServerPages.create) create: unknown;
    @transition(#{event: "編集"}, McpResourceServerPages.edit) edit: unknown;
    @transition(#{event: "MCP サーバーを開く"}, McpResourceServerPages.detail) detail: unknown;
    @transition(#{event: "ゲートウェイ コンソールを開く"}, GatewayServerPages.list) gateway: unknown;
  }, ListStates>;
  @page(#{...adminContext, id: "admin-mcp-resource-server-create", name: "MCP サーバーの登録", entry: "MCP サーバーの一覧", purpose: "名前と URL だけで MCP サーバーを登録する", content: #["名前と URL"]}) @category(Category.agents)
  create: PageData<{
    @transition(#{event: "登録", condition: "登録が成功", result: "AI アプリと割当を決める画面を開く"}, McpResourceServerPages.detail) @uses(IdMagic.OAuth2.Operations.CreateAdminMcpResourceServer) save: unknown;
    @transition(#{event: "キャンセル"}, McpResourceServerPages.list) cancel: unknown;
  }>;
  @page(#{...adminContext, id: "admin-mcp-resource-server-edit", name: "MCP サーバーの編集", entry: "MCP サーバーの一覧", purpose: "MCP サーバーの名前と状態を更新する", content: #["名前、URL と状態", "詳細設定の、MCP サーバー自身が検査するスコープ", "IdMagic が中継する MCP サーバーでは、ゲートウェイ コンソールへのリンク"]}) @category(Category.agents)
  edit: PageData<{
    @transition(#{event: "保存", condition: "更新が成功", result: "一覧へ戻る"}, McpResourceServerPages.list) @uses(IdMagic.OAuth2.Operations.UpdateAdminMcpResourceServer) save: unknown;
    @transition(#{event: "ゲートウェイ コンソールで開く"}, GatewayServerPages.detail) gateway: unknown;
    @transition(#{event: "キャンセル"}, McpResourceServerPages.list) cancel: unknown;
  }>;
  @page(#{...adminContext, id: "admin-mcp-resource-server-detail", name: "MCP サーバーの利用者と AI アプリ", entry: "MCP サーバーの一覧", purpose: "社員の AI アプリから MCP サーバーを使うための許可を一か所で終える", content: #["MCP サーバーの URL、段階ごとの段階のスコープと変更度、Gateway の上流の規則による段階ごとのツール", "MCP サーバーを中継する Gateway の画面へのリンク","許可した AI アプリと AI アプリごとの接続の手順", "利用者、Group、Agent、WAG 発行ポリシーへの段階の割当と、検索による追加", "利用者と Agent の組が実行できるかの結論", "本人の代理で動く Agent には本人と Agent の両方の割当が要ることの説明"]}) @category(Category.agents)
  detail: PageData<{
    @transition(#{...update, event: "AI アプリを追加", result: "同じ URL のアプリケーションを使うか作り、接続先の AI アプリに加える"}, McpResourceServerPages.detail) @uses(IdMagic.Application.Operations.CreateAdminApplication, IdMagic.Application.Operations.UpdateApplicationOidcConfig, IdMagic.OAuth2.Operations.UpdateAdminMcpResourceServer) addApp: unknown;
    @transition(#{...update, event: "AI アプリを外す", result: "接続先の AI アプリから除く"}, McpResourceServerPages.detail) @uses(IdMagic.OAuth2.Operations.UpdateAdminMcpResourceServer) removeApp: unknown;
    @transition(#{...update, event: "主体と段階を選んで割当を確定", result: "その主体の段階を置き換えて一覧を更新する"}, McpResourceServerPages.detail) @uses(IdMagic.Authorization.Operations.WriteMcpAssignments, IdMagic.Authorization.Operations.ListMcpAssignments) assign: unknown;
    @transition(#{...update, event: "割当の取消を確定", result: "その主体の段階の割当を削除して一覧を更新する"}, McpResourceServerPages.detail) @uses(IdMagic.Authorization.Operations.WriteMcpAssignments, IdMagic.Authorization.Operations.ListMcpAssignments) revoke: unknown;
    @transition(#{...update, event: "利用者と Agent を選んで確認", result: "段階ごとの結論を表示する"}, McpResourceServerPages.detail) @uses(IdMagic.Authorization.Operations.CheckMcpAssignment) check: unknown;
    @transition(#{event: "編集"}, McpResourceServerPages.edit) edit: unknown;
    @transition(#{event: "戻る"}, McpResourceServerPages.list) back: unknown;
  }, ReadStates>;
}

model GatewayServerPages {
  @page(#{...gatewayContext, id: "gateway-servers", name: "中継する MCP サーバー", entry: "管理コンソールの MCP サーバーの一覧", purpose: "IdMagic の Gateway が中継する MCP サーバーを管理する", content: #["名前、公開 URL、中継先の認証とツールの数", "集約が載せる MCP サーバーの削除の抑止", "削除の確認と、同時に消える外部サービスと本人の接続"]}) @category(Category.agents)
  list: PageData<{
    @transition(#{...update, event: "再取得または削除を確認", result: "上流、登録、使わなくなった外部サービスを消し、一覧を更新する"}, GatewayServerPages.list) @uses(IdMagic.OAuth2.Operations.ListAdminMcpGateways, IdMagic.OAuth2.Operations.UpdateAdminMcpGateway, IdMagic.OAuth2.Operations.DeleteAdminMcpResourceServer, IdMagic.UpstreamOAuth.Operations.ListUpstreamOAuthConnectors, IdMagic.UpstreamOAuth.Operations.DeleteUpstreamOAuthConnector) refresh: unknown;
    @transition(#{event: "追加"}, GatewayServerPages.create) create: unknown;
    @transition(#{event: "MCP サーバーを開く"}, GatewayServerPages.detail) detail: unknown;
  }, ListStates>;
  @page(#{...gatewayContext, id: "gateway-server-create", name: "中継する MCP サーバーの追加", entry: "中継する MCP サーバーの一覧", purpose: "中継、ツールの規則と外部サービスを一度の保存で登録する", content: #["名前、公開パスと公開 URL、中継先の URL", "中継先の認証と、テンプレート、カスタム、登録済みから選ぶ外部サービス", "中継先の種類（MCP サーバー、REST API）", "公開するツールと変更度。条件、承認と上限は閉じておく"]}) @category(Category.agents)
  create: PageData<{
    @transition(#{...update, event: "中継先の URL を入力", result: "検出した認証と認可サーバーか、検出できない理由を示す"}, GatewayServerPages.create) @uses(IdMagic.UpstreamOAuth.Operations.DiscoverUpstreamOAuth) detect: unknown;
    @transition(#{event: "追加", condition: "保存が成功", result: "割当の画面へのリンクとリダイレクト URL を示す"}, GatewayServerPages.detail) @uses(IdMagic.OAuth2.Operations.CreateAdminMcpResourceServer) save: unknown;
    @transition(#{event: "キャンセル"}, GatewayServerPages.list) cancel: unknown;
  }>;
  @page(#{...gatewayContext, id: "gateway-server-detail", name: "中継する MCP サーバーの設定", entry: "中継する MCP サーバーの一覧", purpose: "使い始めるまでの手順を確かめ、中継の設定を変える", content: #["公開 URL、割当の画面へのリンク、対応する機能と制限", "外部サービスに登録するリダイレクト URL と、停止中の外部サービスの再開", "名前、中継先の URL と認証、外部サービスのクライアント ID、シークレットとスコープ", "公開するツールと変更度。条件、承認と上限は閉じておく", "MCP サーバーからのツールの取得と、注釈から提案した変更度", "中継先が検査する Gateway の公開鍵"]}) @category(Category.agents)
  detail: PageData<{
    @transition(#{...update, event: "保存", result: "外部サービス、上流、名前のうち変えたものを保存する"}, GatewayServerPages.detail) @uses(IdMagic.OAuth2.Operations.UpdateAdminMcpGateway, IdMagic.OAuth2.Operations.UpdateAdminMcpResourceServer, IdMagic.UpstreamOAuth.Operations.UpdateUpstreamOAuthConnector) save: unknown;
    @transition(#{...update, event: "ツールを取得", result: "取得したツールを規則の候補として示す"}, GatewayServerPages.detail) @uses(IdMagic.OAuth2.Operations.DiscoverAdminMcpGatewayUpstreamTools) discover: unknown;
    @transition(#{...update, event: "外部サービスを再開", result: "外部サービスを有効に戻す"}, GatewayServerPages.detail) @uses(IdMagic.UpstreamOAuth.Operations.UpdateUpstreamOAuthConnector) resume: unknown;
    @transition(#{event: "AI アプリと割当を開く"}, McpResourceServerPages.detail) assign: unknown;
    @transition(#{event: "戻る"}, GatewayServerPages.list) back: unknown;
  }>;
}

model GatewayAggregationPages {
  @page(#{...gatewayContext, id: "gateway-aggregations", name: "集約", entry: "ゲートウェイ コンソールのメニュー", purpose: "中継する複数の MCP サーバーをまとめた公開 URL を管理する", content: #["名前、公開 URL とまとめた MCP サーバー", "削除の確認"]}) @category(Category.agents)
  list: PageData<{
    @transition(#{...update, event: "再取得または削除を確認", result: "集約の一覧を更新する"}, GatewayAggregationPages.list) @uses(IdMagic.OAuth2.Operations.ListAdminMcpGateways, IdMagic.OAuth2.Operations.UpdateAdminMcpGateway, IdMagic.OAuth2.Operations.DeleteAdminMcpResourceServer) refresh: unknown;
    @transition(#{event: "追加"}, GatewayAggregationPages.create) create: unknown;
    @transition(#{event: "集約を開く"}, GatewayAggregationPages.detail) detail: unknown;
  }, ListStates>;
  @page(#{...gatewayContext, id: "gateway-aggregation-create", name: "集約の追加", entry: "集約の一覧", purpose: "まとめる MCP サーバーとツールを選んで公開する", content: #["名前、公開パスと公開 URL", "まとめる MCP サーバーと、MCP サーバーごとに載せるツール"]}) @category(Category.agents)
  create: PageData<{
    @transition(#{event: "追加", condition: "保存が成功", result: "割当の画面へのリンクを示す"}, GatewayAggregationPages.detail) @uses(IdMagic.OAuth2.Operations.CreateAdminMcpResourceServer, IdMagic.OAuth2.Operations.UpdateAdminMcpGateway) save: unknown;
    @transition(#{event: "戻る"}, GatewayAggregationPages.list) back: unknown;
  }>;
  @page(#{...gatewayContext, id: "gateway-aggregation-detail", name: "集約の設定", entry: "集約の一覧", purpose: "使い始めるまでの手順を確かめ、集約の内容を変える", content: #["公開 URL と、集約と MCP サーバーの両方に割当が要ることの説明", "名前、まとめる MCP サーバーと載せるツール"]}) @category(Category.agents)
  detail: PageData<{
    @transition(#{event: "保存", condition: "保存が成功", result: "一覧へ戻る"}, GatewayAggregationPages.list) @uses(IdMagic.OAuth2.Operations.UpdateAdminMcpGateway, IdMagic.OAuth2.Operations.UpdateAdminMcpResourceServer) save: unknown;
    @transition(#{event: "AI アプリと割当を開く"}, McpResourceServerPages.detail) assign: unknown;
    @transition(#{event: "戻る"}, GatewayAggregationPages.list) back: unknown;
  }>;
}

model SelfHostedGatewayPages {
  @page(#{...gatewayContext, id: "gateway-self-hosted", name: "自分で運用するゲートウェイ", entry: "ゲートウェイ コンソールのメニュー", purpose: "管理者が配置して動かす IdMagic の Gateway を管理する", content: #["名前と、守る MCP サーバーの数", "削除の確認"]}) @category(Category.agents)
  list: PageData<{
    @transition(#{...update, event: "再取得または削除を確認", result: "ゲートウェイの一覧を更新する"}, SelfHostedGatewayPages.list) @uses(IdMagic.OAuth2.Operations.ListAdminMcpGateways, IdMagic.OAuth2.Operations.DeleteAdminMcpGateway) refresh: unknown;
    @transition(#{event: "登録"}, SelfHostedGatewayPages.create) create: unknown;
    @transition(#{event: "ゲートウェイを開く"}, SelfHostedGatewayPages.detail) detail: unknown;
  }, ListStates>;
  @page(#{...gatewayContext, id: "gateway-self-hosted-create", name: "自分で運用するゲートウェイの登録", entry: "自分で運用するゲートウェイの一覧", purpose: "名前だけでゲートウェイを登録し、資格情報を得る", content: #["名前", "一度だけ示す資格情報", "作成途中の失敗時は作成済みの資格情報を保持"]}) @category(Category.agents)
  create: PageData<{
    @transition(#{...update, event: "登録", result: "資格情報とゲートウェイを登録し、結果を示す", toState: "success"}, SelfHostedGatewayPages.create) @uses(IdMagic.Application.Operations.CreateAdminApplication, IdMagic.Application.Operations.UpdateApplicationOidcConfig, IdMagic.OAuth2.Operations.CreateAdminMcpGateway) save: unknown;
    @transition(#{event: "守る MCP サーバーを追加", from: "success"}, SelfHostedGatewayPages.detail) detail: unknown;
    @transition(#{event: "キャンセルまたは一覧へ"}, SelfHostedGatewayPages.list) cancel: unknown;
  }>;
  @page(#{...gatewayContext, id: "gateway-self-hosted-detail", name: "自分で運用するゲートウェイの設定", entry: "自分で運用するゲートウェイの一覧", purpose: "守る MCP サーバーを決め、配置に使う設定の例を得る", content: #["ゲートウェイのクライアント ID", "守る MCP サーバーの追加（新しく登録するか、登録済みから選ぶ）、編集と除く操作の確認", "上流へのトークン交換の宛先", "MCP サーバーからのツールの取得と、設定ファイルの規則の雛形", "設定ファイルの例"]}) @category(Category.agents)
  detail: PageData<{
    @transition(#{...update, event: "守る MCP サーバーを保存または除く", result: "ゲートウェイの登録を更新する"}, SelfHostedGatewayPages.detail) @uses(IdMagic.OAuth2.Operations.CreateAdminMcpResourceServer, IdMagic.OAuth2.Operations.UpdateAdminMcpGateway) save: unknown;
    @transition(#{...update, event: "ツールを取得", result: "取得したツールを設定ファイルの規則の雛形として示す"}, SelfHostedGatewayPages.detail) @uses(IdMagic.OAuth2.Operations.DiscoverAdminMcpGatewayUpstreamTools) discover: unknown;
    @transition(#{event: "MCP サーバーを開く"}, McpResourceServerPages.detail) assign: unknown;
    @transition(#{event: "戻る"}, SelfHostedGatewayPages.list) back: unknown;
  }>;
}

model OAuthPages {
  // 経路は kind を認可トランザクションから決めるため、route を明示する。
  @page(#{...browserContext, id: "consent", name: "アプリケーションへの同意", route: "/consent", entry: "認可トランザクション", purpose: "開示する情報と認可詳細を確認して許可または拒否する", content: #["要求元アプリケーション", "スコープごとの説明", "認可詳細", "集約の接続先では集約に載る接続先","権限ごとの変更度と個人データの扱い、未登録の注意と申告の説明", "許可と拒否"]}) @category(Category.consent)
  consent: PageData<{
    @transition(#{...update, event: "許可・拒否", condition: "判断の記録成功", result: "認可トランザクションの結果を呼び出し元へ返す", toState: "external"}, Destinations.client) @uses(IdMagic.OAuth2.Operations.SubmitBrowserConsent) decide: unknown;
    @transition(#{...update, event: "送信", condition: "拒否または通信失敗", result: "判断が完了していないことを表示し再試行できる", toState: "error"}, OAuthPages.consent) failure: unknown;
  }>;
  @page(#{...browserContext, id: "device", name: "デバイスの認可", entry: "デバイスが提示する確認用 URL", purpose: "デバイスのコードを指定して認可を許可または拒否する", content: #["ユーザーコードの入力。URL の user_code があれば事前に入力する", "許可と拒否", "認証切れとコードの問題"]}) @category(Category.consent)
  device: PageData<{
    @transition(#{...navigation, event: "許可・拒否", condition: "判断の記録成功", result: "承認または拒否の完了を表示する"}, FrontendPages.status) @uses(IdMagic.OAuth2.Operations.SubmitBrowserDevice) decide: unknown;
    @transition(#{...navigation, event: "送信", condition: "authentication_required", result: "認証が必要なことを案内する"}, FrontendPages.status) expired: unknown;
    @transition(#{...update, event: "送信", condition: "コードまたは通信の問題", result: "コードを保持して問題を表示する", toState: "error"}, OAuthPages.device) failure: unknown;
  }>;
  @page(#{...accountContext, id: "account-applications", name: "本人の同意と Agent への委任", entry: "本人のポータル", purpose: "アプリケーションへの同意を取り消し、Agent の委任を管理する", content: #["同意したアプリケーションとスコープ", "Agent ごとの委任・期限・利用履歴", "委任の追加と、確定前のスコープの変更度、個人データの扱い、未登録の注意と申告の説明"]}) @category(Category.consent)
  applications: PageData<{
    @transition(#{...update, event: "同意を取り消す", condition: "取り消し成功", result: "アプリケーションを同意一覧から除く"}, OAuthPages.applications) @uses(IdMagic.OAuth2.Operations.RevokeMyConsent) revokeConsent: unknown;
    @transition(#{...update, event: "Agent に委任", condition: "付与成功", result: "委任を一覧へ反映し入力を消す"}, OAuthPages.applications) @uses(IdMagic.OAuth2.Operations.GrantMyAgentDelegation) grant: unknown;
    @transition(#{...update, event: "委任を取り消す", condition: "取り消し成功", result: "委任を一覧から除く"}, OAuthPages.applications) @uses(IdMagic.OAuth2.Operations.RevokeMyAgentDelegation) revokeDelegation: unknown;
    @transition(#{...update, event: "更新", condition: "API の拒否または通信失敗", result: "問題を表示して未確定の操作を残す", toState: "error"}, OAuthPages.applications) failure: unknown;
  }>;
  @page(#{...accountContext, id: "account-approvals", name: "本人宛ての承認依頼", entry: "本人のポータル", purpose: "Agent の実行や認可の依頼を確認して承認または拒否する", content: #["要求元、対象、要求内容と期限", "権限と対象ツールの変更度、個人データの扱い、未登録の注意と申告の説明", "承認と拒否", "判断の完了通知"]}) @category(Category.consent)
  approvals: PageData<{
    @transition(#{...update, event: "承認・拒否", condition: "再認証と判断の記録成功", result: "対象を一覧から除き、判断を通知する"}, OAuthPages.approvals) @uses(IdMagic.OAuth2.Operations.DecideMyApprovalRequest) decide: unknown;
    @transition(#{...update, event: "判断", condition: "再認証の中止、期限切れまたは API の拒否", result: "判断を確定せず理由を表示する", toState: "error"}, OAuthPages.approvals) failure: unknown;
  }>;
}
