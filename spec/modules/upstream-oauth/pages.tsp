namespace IdMagicUi;

model UpstreamOAuthAdminPages {
  @page(#{...adminContext, id: "admin-upstream-oauth", name: "外部サービスの OAuth 設定", entry: "管理メニュー", purpose: "エージェントが利用者の代わりに呼ぶ外部サービスの OAuth クライアントの設定を管理する", content: #["接続名、状態、トークン URL、外部サービスに登録するリダイレクト URL と規則数", "再取得、新規登録、有効化と停止・削除の確認"]}) @category(Category.connections)
  list: PageData<{
    @transition(#{event: "登録"}, UpstreamOAuthAdminPages.create) create: unknown;
    @transition(#{...update, event: "再取得", result: "外部サービスの一覧を更新する"}, UpstreamOAuthAdminPages.list) @uses(IdMagic.UpstreamOAuth.Operations.ListUpstreamOAuthConnectors) refresh: unknown;
    @transition(#{...update, event: "有効化または停止・削除を確認", result: "定義の状態と一覧を更新する"}, UpstreamOAuthAdminPages.list) @uses(IdMagic.UpstreamOAuth.Operations.UpdateUpstreamOAuthConnector, IdMagic.UpstreamOAuth.Operations.DeleteUpstreamOAuthConnector) status: unknown;
  }, ListStates>;
  @page(#{...adminContext, id: "admin-upstream-oauth-create", name: "外部サービスの登録", entry: "外部サービスの OAuth 設定", purpose: "OAuth の接続先と利用を許可する要求を登録する", content: #["テンプレート（Google Workspace、Microsoft 365、Slack、GitHub、Box）またはカスタムの選択と、外部サービスで行う準備", "認可、トークンと失効のエンドポイント、クライアント認証", "許可するスコープと、行で編集する実行の規則"]}) @category(Category.connections)
  create: PageData<{
    @transition(#{event: "登録", condition: "作成が成功", result: "外部サービスの一覧へ戻る"}, UpstreamOAuthAdminPages.list) @uses(IdMagic.UpstreamOAuth.Operations.CreateUpstreamOAuthConnector) save: unknown;
    @transition(#{event: "キャンセル"}, UpstreamOAuthAdminPages.list) cancel: unknown;
  }>;
}

model UpstreamOAuthAccountPages {
  @page(#{...accountContext, id: "account-connections", name: "本人の外部サービス接続", entry: "本人のポータル、上流サービス認可の戻り先", purpose: "外部サービスとの接続と再認可、解除を管理する", content: #["コネクタ名と状態", "接続・再認可の必要性", "許可済みスコープ、最終利用日時", "上流サービスの認可結果"]}) @category(Category.connections)
  connections: PageData<{
    @transition(#{...navigation, event: "接続・再接続", condition: "コネクタが有効で接続が必要", result: "上流サービスの認可へ移り、このページへ戻る", toState: "external"}, Destinations.idp) @uses(IdMagic.UpstreamOAuth.Operations.AuthorizeMyUpstreamOAuthConnection) connect: unknown;
    @transition(#{...update, event: "接続を解除", condition: "解除成功", result: "接続一覧を再取得して解除を通知する"}, UpstreamOAuthAccountPages.connections) @uses(IdMagic.UpstreamOAuth.Operations.UnlinkMyUpstreamOAuthConnection) unlink: unknown;
  }>;
}
