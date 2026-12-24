namespace IdMagicUi;

model UpstreamOAuthAccountPages {
  @page(#{...accountContext, id: "account-connections", name: "本人の外部サービス接続", entry: "本人のポータル、上流サービス認可の戻り先", purpose: "外部サービスとの接続と再認可、解除を管理する", content: #["コネクタ名と状態", "接続・再認可の必要性", "許可済みスコープ、最終利用日時", "上流サービスの認可結果"]}) @category(Category.connections)
  connections: PageData<{
    @transition(#{...navigation, event: "接続・再接続", condition: "コネクタが有効で接続が必要", result: "上流サービスの認可へ移り、このページへ戻る", toState: "external"}, Destinations.idp) @uses(IdMagic.UpstreamOAuth.Operations.AuthorizeMyUpstreamOAuthConnection) connect: unknown;
    @transition(#{...update, event: "接続を解除", condition: "解除成功", result: "接続一覧を再取得して解除を通知する"}, UpstreamOAuthAccountPages.connections) @uses(IdMagic.UpstreamOAuth.Operations.UnlinkMyUpstreamOAuthConnection) unlink: unknown;
  }>;
}
