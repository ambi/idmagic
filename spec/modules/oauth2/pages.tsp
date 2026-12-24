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
  @page(#{...adminContext, id: "admin-mcp-resource-servers", name: "MCP リソースサーバー", entry: "管理メニュー", purpose: "AI アプリが使う MCP の接続先と、ツール以外の操作の規則を管理する", content: #["接続先と有効状態", "選択した対象の詳細、編集と削除確認", "Gateway の上流か集約が参照する接続先の削除の拒否", "AI アプリと割当の概要"]}) @category(Category.agents)
  list: PageData<{
    @transition(#{...update, event: "再取得または削除を確認", result: "対象サーバーの一覧を更新する"}, McpResourceServerPages.list) @uses(IdMagic.OAuth2.Operations.ListAdminMcpResourceServers, IdMagic.OAuth2.Operations.DeleteAdminMcpResourceServer) refresh: unknown;
    @transition(#{event: "登録"}, McpResourceServerPages.create) create: unknown;
    @transition(#{event: "編集"}, McpResourceServerPages.edit) edit: unknown;
    @transition(#{event: "接続先を開く"}, McpResourceServerPages.detail) detail: unknown;
  }, ListStates>;
  @page(#{...adminContext, id: "admin-mcp-resource-server-create", name: "MCP リソースサーバーの登録", entry: "リソースサーバー一覧", purpose: "接続方法を選び、MCP サーバーを一度の保存で登録する", content: #["名前、リソース URL、スコープと接続方法（直接接続、IdMagic 経由で中継）", "中継では公開パスと公開 URL、上流の URL、認証方式、ツール", "スコープの個人データの扱いと申告の説明", "詳細設定のアクセストークンの有効期間と DPoP の束縛"]}) @category(Category.agents)
  create: PageData<{
    @transition(#{event: "登録", condition: "登録が成功", result: "接続先の画面を開く"}, McpResourceServerPages.detail) @uses(IdMagic.OAuth2.Operations.CreateAdminMcpResourceServer) save: unknown;
    @transition(#{event: "キャンセル"}, McpResourceServerPages.list) cancel: unknown;
  }>;
  @page(#{...adminContext, id: "admin-mcp-resource-server-edit", name: "MCP リソースサーバーの編集", entry: "リソースサーバー一覧", purpose: "接続先の名前、スコープ、規則、状態を更新する", content: #["現在の名前、スコープと状態", "行で編集するツール以外の操作の規則", "スコープの個人データの扱いと申告の説明", "保存とキャンセル"]}) @category(Category.agents)
  edit: PageData<{
    @transition(#{event: "保存", condition: "更新が成功", result: "一覧へ戻る"}, McpResourceServerPages.list) @uses(IdMagic.OAuth2.Operations.UpdateAdminMcpResourceServer) save: unknown;
    @transition(#{event: "キャンセル"}, McpResourceServerPages.list) cancel: unknown;
  }>;
  @page(#{...adminContext, id: "admin-mcp-resource-server-detail", name: "接続先", entry: "リソースサーバー一覧", purpose: "社員の AI アプリから接続先を使うための許可を一か所で終える", content: #["接続先の URL、スコープ、段階ごとの段階のスコープと変更度、Gateway の上流の規則による段階ごとのツール", "接続先を中継する Gateway の上流か集約へのリンク","許可した AI アプリと AI アプリごとの接続の手順", "利用者、Group、Agent、WAG 発行ポリシーへの段階の割当と、検索による追加", "利用者と Agent の組が実行できるかの結論", "本人の代理で動く Agent には本人と Agent の両方の割当が要ることの説明"]}) @category(Category.agents)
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

model McpGatewayPages {
  @page(#{...adminContext, id: "admin-mcp-gateways", name: "ゲートウェイ", entry: "管理メニュー", purpose: "MCP サーバーを中継する Gateway の配置、上流、集約を管理する", content: #["Gateway と配置方法、上流と集約の数", "削除確認"]}) @category(Category.agents)
  list: PageData<{
    @transition(#{...update, event: "再取得または削除を確認", result: "Gateway の一覧を更新する"}, McpGatewayPages.list) @uses(IdMagic.OAuth2.Operations.ListAdminMcpGateways, IdMagic.OAuth2.Operations.DeleteAdminMcpGateway) refresh: unknown;
    @transition(#{event: "登録"}, McpGatewayPages.create) create: unknown;
    @transition(#{event: "Gateway を開く"}, McpGatewayPages.detail) detail: unknown;
  }, ListStates>;
  @page(#{...adminContext, id: "admin-mcp-gateway-create", name: "ゲートウェイの登録", entry: "ゲートウェイの一覧", purpose: "配置方法と Gateway のクライアントを選んで Gateway を登録する", content: #["名前と配置方法（マネージド型、セルフホスト型）", "ゲートウェイの資格情報の新規作成または既存のサービスの利用", "登録結果と初期資格情報", "作成途中の失敗時は作成済みの対象を保持"]}) @category(Category.agents)
  create: PageData<{
    @transition(#{...update, event: "登録", result: "必要なアプリケーションと Gateway を登録し結果を表示する", toState: "success"}, McpGatewayPages.create) @uses(IdMagic.Application.Operations.CreateAdminApplication, IdMagic.Application.Operations.UpdateApplicationOidcConfig, IdMagic.OAuth2.Operations.CreateAdminMcpGateway) save: unknown;
    @transition(#{event: "上流を追加", from: "success"}, McpGatewayPages.detail) detail: unknown;
    @transition(#{event: "キャンセルまたは一覧へ"}, McpGatewayPages.list) cancel: unknown;
  }>;
  @page(#{...adminContext, id: "admin-mcp-gateway-detail", name: "ゲートウェイの詳細", entry: "ゲートウェイの一覧", purpose: "Gateway の上流と集約を編集し、接続と配置の手順を得る", content: #["上流ごとの公開パス、接続先、上流 URL と認証（マネージド型）、下流の宛先（セルフホスト型）", "上流を追加するときの接続先の作成または選択", "マネージド型の上流の Gateway の規則（ツール名、変更度、条件、承認と上限）", "MCP サーバーからのツールの取得と、注釈から提案した変更度", "集約の公開パス、載せる上流とツール", "上流と集約を除く操作の確認", "マネージド型の公開 URL、対応条件と準備手順", "セルフホスト型の設定ファイルの例"]}) @category(Category.agents)
  detail: PageData<{
    @transition(#{...update, event: "上流を追加", result: "接続先を作るか選び、Gateway の上流に加える"}, McpGatewayPages.detail) @uses(IdMagic.OAuth2.Operations.CreateAdminMcpResourceServer, IdMagic.OAuth2.Operations.UpdateAdminMcpGateway) addUpstream: unknown;
    @transition(#{...update, event: "ツールを取得", result: "発見したツールを規則の候補として表示する"}, McpGatewayPages.detail) @uses(IdMagic.OAuth2.Operations.DiscoverAdminMcpGatewayUpstreamTools) discover: unknown;
    @transition(#{...update, event: "保存", result: "上流、規則、集約を保存して表示を更新する"}, McpGatewayPages.detail) @uses(IdMagic.OAuth2.Operations.UpdateAdminMcpGateway, IdMagic.OAuth2.Operations.GetAdminMcpGateway) save: unknown;
    @transition(#{event: "接続先を開く"}, McpResourceServerPages.detail) resourceServer: unknown;
    @transition(#{event: "戻る"}, McpGatewayPages.list) back: unknown;
  }, ReadStates>;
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
