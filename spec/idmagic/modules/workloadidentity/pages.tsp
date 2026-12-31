namespace IdMagicUi;

model WagProviderPages {
  @page(#{area: Area.admin, id: "admin-wag-provider-detail", name: "WAG 発行元の詳細", entry: "ワークロード ID 発行元", purpose: "信頼登録を参照し、外部の主体を Agent に対応付ける", content: #["発行元、鍵取得元と識別クレームの参照専用表示", "編集と確認付きの有効性変更", "エージェントへの対応付けの一覧、個別か条件での追加、有効性の変更と削除", "発行元のすべての個体を対象にする条件と、個別の対応付けの削除の警告", "対応先がなく拒否した外部主体と、その主体からの対応付けの開始"]}) @category(Category.workload)
  detail: PageData<{
    @transition(#{event: "編集"}, WagProviderPages.edit) edit: unknown;
    @transition(#{...update, event: "有効性の変更を確認", result: "発行元を更新し再取得する"}, WagProviderPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.UpdateWagProvider, IdMagic.WorkloadIdentity.Operations.GetWagProvider) status: unknown;
    @transition(#{...update, event: "対応付けを追加、有効化、無効化または削除", result: "保存した対応付けを再取得する"}, WagProviderPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.ListWagAgentLinks, IdMagic.WorkloadIdentity.Operations.CreateWagAgentLink, IdMagic.WorkloadIdentity.Operations.UpdateWagAgentLink, IdMagic.WorkloadIdentity.Operations.DeleteWagAgentLink) agentLinks: unknown;
    @transition(#{event: "戻る"}, WorkloadIdentityPages.list) back: unknown;
  }>;
  @page(#{area: Area.admin, id: "admin-wag-provider-edit", name: "WAG 発行元の編集", entry: "WAG 発行元の詳細", purpose: "名前と公開鍵の取得元を一回で保存する", content: #["変更できない発行元の識別条件と識別クレーム", "公開鍵の取得元と既存の鍵を保持する選択", "保存とキャンセル"]}) @category(Category.workload)
  edit: PageData<{
    @transition(#{event: "保存", condition: "更新が成功", result: "詳細を再取得し成功を通知する"}, WagProviderPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.UpdateWagProvider) save: unknown;
    @transition(#{event: "キャンセル"}, WagProviderPages.detail) cancel: unknown;
  }>;
}

model WorkloadIdentityPages {
  @page(#{area: Area.admin, id: "admin-workload-identity", name: "ワークロード ID 発行元", entry: "Agent 一覧のタブ", purpose: "Agent が動く環境（SPIRE、Kubernetes など）が発行する ID を信頼する設定を、複数の Agent で共有する発行元として管理する", content: #["エージェントとワークロード ID 発行元のタブ", "SPIFFE、OIDC、WAG、Claude Managed Agents の発行元の名前、種類、発行者またはトラストドメインと状態", "テナント全体の WAG の受け入れ状態と確認付きの変更", "再取得、登録と詳細"]}) @category(Category.workload)
  list: PageData<{
    @transition(#{...update, event: "再取得", result: "ワークロード ID 発行元の一覧を更新する"}, WorkloadIdentityPages.list) @uses(IdMagic.WorkloadIdentity.Operations.ListWorkloadTrustBundles, IdMagic.WorkloadIdentity.Operations.ListWagProviders, IdMagic.WorkloadIdentity.Operations.GetWagSettings) refresh: unknown;
    @transition(#{...update, event: "WAG の受け入れ状態の変更を確認", result: "テナント全体の受け入れ状態を更新する"}, WorkloadIdentityPages.list) @uses(IdMagic.WorkloadIdentity.Operations.PutWagSettings) wagSettings: unknown;
    @transition(#{event: "WAG の発行元の詳細"}, WagProviderPages.detail) wagDetail: unknown;
    @transition(#{event: "登録"}, WorkloadIdentityPages.create) create: unknown;
    @transition(#{event: "詳細"}, WorkloadIdentityPages.detail) detail: unknown;
  }, ListStates>;
  @page(#{area: Area.admin, id: "admin-workload-trust-bundle-create", name: "ワークロード ID 発行元の登録", entry: "ワークロード ID 発行元", purpose: "外部発行者と検証に使う信頼情報を登録する", content: #["OIDC、SPIFFE、WAG、Claude Managed Agents の種類の選択", "GitHub Actions、GitLab CI、Kubernetes、SPIFFE のテンプレートの選択", "OIDC の発行者、SPIFFE のトラストドメイン", "署名の検証に使う鍵の、URL からの取得か貼り付けかの選択と、選んだ方の入力", "SPIFFE の発行者と最大有効期間の詳細設定", "検証した主体を発行するトークンに載せるかの選択", "発行者メタデータの取得候補", "WAG の発行者、区別クレーム、aud_tenant、識別クレームと公開鍵の取得元"]}) @category(Category.workload)
  create: PageData<{
    @transition(#{...update, event: "メタデータを取得", result: "発行者の設定候補を表示する"}, WorkloadIdentityPages.create) @uses(IdMagic.WorkloadIdentity.Operations.DiscoverWorkloadIssuerMetadata) discover: unknown;
    @transition(#{event: "登録", condition: "作成が成功", result: "一覧へ戻る"}, WorkloadIdentityPages.list) @uses(IdMagic.WorkloadIdentity.Operations.RegisterWorkloadTrustBundle) save: unknown;
    @transition(#{event: "WAG の発行元を登録", condition: "作成が成功", result: "詳細を再取得し成功を通知する"}, WagProviderPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.CreateWagProvider) saveWag: unknown;
    @transition(#{event: "キャンセル"}, WorkloadIdentityPages.list) cancel: unknown;
  }>;
  @page(#{area: Area.admin, id: "admin-workload-trust-bundle-detail", name: "ワークロード ID 発行元の詳細", entry: "ワークロード ID 発行元", purpose: "発行者の信頼状態と利用している Agent を確認する", content: #["信頼情報と JWKS の更新結果", "有効化、無効化と削除の確認", "関連付けの一覧と Agent の資格情報へのリンク"]}) @category(Category.workload)
  detail: PageData<{
    @transition(#{event: "編集"}, WorkloadIdentityPages.edit) edit: unknown;
    @transition(#{...update, event: "公開鍵を再取得", result: "JWKS の更新結果を表示する"}, WorkloadIdentityPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.RefreshWorkloadTrustBundleJWKS) refresh: unknown;
    @transition(#{...update, event: "有効化または無効化を確認", result: "ワークロード ID 発行元の状態を更新する"}, WorkloadIdentityPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.EnableWorkloadTrustBundle, IdMagic.WorkloadIdentity.Operations.DisableWorkloadTrustBundle) status: unknown;
    @transition(#{event: "削除を確認", condition: "削除が成功", result: "一覧へ戻る"}, WorkloadIdentityPages.list) @uses(IdMagic.WorkloadIdentity.Operations.DeleteWorkloadTrustBundle) delete: unknown;
    @transition(#{event: "Agent の資格情報を開く"}, AdminAgentPages.credentials) credentials: unknown;
    @transition(#{event: "戻る"}, WorkloadIdentityPages.list) back: unknown;
  }>;
  @page(#{area: Area.admin, id: "admin-workload-trust-bundle-edit", name: "ワークロード ID 発行元の編集", entry: "ワークロード ID 発行元の詳細", purpose: "発行者の信頼情報を更新する", content: #["現在の発行者と検証設定", "鍵の取得元の切り替えと、保存済みの貼り付けた鍵を空欄で保つこと", "検証した主体を発行するトークンに載せるかの選択", "保存とキャンセル"]}) @category(Category.workload)
  edit: PageData<{
    @transition(#{event: "保存", condition: "更新が成功", result: "詳細へ戻る"}, WorkloadIdentityPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.UpdateWorkloadTrustBundle) save: unknown;
    @transition(#{event: "キャンセル"}, WorkloadIdentityPages.detail) cancel: unknown;
  }>;
}
