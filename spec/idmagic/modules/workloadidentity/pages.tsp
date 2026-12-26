namespace IdMagicUi;

model WagProviderPages {
  @page(#{...adminContext, id: "admin-wag-providers", name: "WAG 発行元", entry: "ワークロード ID 発行元", purpose: "外部ワークロードの WAG 発行元とテナントの受け入れ状態を管理する", content: #["発行元の名前、issuer、プロファイルと有効性", "テナント全体の受け入れ状態と確認付きの変更"]}) @category(Category.workload)
  list: PageData<{
    @transition(#{...update, event: "再取得", result: "一覧と受け入れ状態を更新する"}, WagProviderPages.list) @uses(IdMagic.WorkloadIdentity.Operations.ListWagProviders, IdMagic.WorkloadIdentity.Operations.GetWagSettings) refresh: unknown;
    @transition(#{...update, event: "受け入れ状態の変更を確認", result: "テナント全体の受け入れ状態を更新する"}, WagProviderPages.list) @uses(IdMagic.WorkloadIdentity.Operations.PutWagSettings) settings: unknown;
    @transition(#{event: "登録"}, WagProviderPages.create) create: unknown;
    @transition(#{event: "詳細"}, WagProviderPages.detail) detail: unknown;
  }, ListStates>;
  @page(#{...adminContext, id: "admin-wag-provider-create", name: "WAG 発行元の登録", entry: "WAG 発行元の一覧", purpose: "発行元と発行ポリシーを一回で登録する", content: #["issuer、検証プロファイル、区別クレームと aud_tenant", "公開鍵の取得元の選択", "宛先、クレーム条件、許可スコープとデフォルトスコープ"]}) @category(Category.workload)
  create: PageData<{
    @transition(#{event: "登録", condition: "登録が成功", result: "詳細を再取得し成功を通知する"}, WagProviderPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.CreateWagProvider) save: unknown;
    @transition(#{event: "キャンセル"}, WagProviderPages.list) cancel: unknown;
  }>;
  @page(#{...adminContext, id: "admin-wag-provider-detail", name: "WAG 発行元の詳細", entry: "WAG 発行元の一覧", purpose: "信頼登録とポリシーを参照し有効性を管理する", content: #["発行元、鍵取得元と発行ポリシーの参照専用表示", "編集と確認付きの有効性変更", "無効化後も発行済みトークンは期限まで使えること"]}) @category(Category.workload)
  detail: PageData<{
    @transition(#{event: "編集"}, WagProviderPages.edit) edit: unknown;
    @transition(#{...update, event: "有効性の変更を確認", result: "発行元を更新し再取得する"}, WagProviderPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.UpdateWagProvider, IdMagic.WorkloadIdentity.Operations.GetWagProvider) status: unknown;
    @transition(#{event: "戻る"}, WagProviderPages.list) back: unknown;
  }>;
  @page(#{...adminContext, id: "admin-wag-provider-edit", name: "WAG 発行元の編集", entry: "WAG 発行元の詳細", purpose: "名前、公開鍵の取得元と発行ポリシーを一回で保存する", content: #["変更できない発行元の識別条件", "公開鍵の取得元と既存の鍵を保持する選択", "発行ポリシー、保存とキャンセル"]}) @category(Category.workload)
  edit: PageData<{
    @transition(#{event: "保存", condition: "更新が成功", result: "詳細を再取得し成功を通知する"}, WagProviderPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.UpdateWagProvider) save: unknown;
    @transition(#{event: "キャンセル"}, WagProviderPages.detail) cancel: unknown;
  }>;
}

model WorkloadIdentityPages {
  @page(#{...adminContext, id: "admin-workload-identity", name: "ワークロード ID 発行元", entry: "Agent 一覧のタブ", purpose: "Agent が動く環境（SPIRE、Kubernetes など）が発行する ID を信頼する設定を、複数の Agent で共有する発行元として管理する", content: #["エージェントとワークロード ID 発行元のタブ", "発行者またはトラストドメイン、方式と状態", "再取得、登録と詳細"]}) @category(Category.workload)
  list: PageData<{
    @transition(#{...update, event: "再取得", result: "ワークロード ID 発行元の一覧を更新する"}, WorkloadIdentityPages.list) @uses(IdMagic.WorkloadIdentity.Operations.ListWorkloadTrustBundles) refresh: unknown;
    @transition(#{event: "WAG 発行元を管理"}, WagProviderPages.list) wag: unknown;
    @transition(#{event: "登録"}, WorkloadIdentityPages.create) create: unknown;
    @transition(#{event: "詳細"}, WorkloadIdentityPages.detail) detail: unknown;
  }, ListStates>;
  @page(#{...adminContext, id: "admin-workload-trust-bundle-create", name: "ワークロード ID 発行元の登録", entry: "ワークロード ID 発行元", purpose: "外部発行者と検証に使う信頼情報を登録する", content: #["GitHub Actions、GitLab CI、Kubernetes、SPIFFE のテンプレートの選択", "OIDC と SPIFFE の方式", "OIDC の発行者、SPIFFE のトラストドメイン", "署名の検証に使う鍵の、URL からの取得か貼り付けかの選択と、選んだ方の入力", "SPIFFE の発行者と最大有効期間の詳細設定", "発行者メタデータの取得候補"]}) @category(Category.workload)
  create: PageData<{
    @transition(#{...update, event: "メタデータを取得", result: "発行者の設定候補を表示する"}, WorkloadIdentityPages.create) @uses(IdMagic.WorkloadIdentity.Operations.DiscoverWorkloadIssuerMetadata) discover: unknown;
    @transition(#{event: "登録", condition: "作成が成功", result: "一覧へ戻る"}, WorkloadIdentityPages.list) @uses(IdMagic.WorkloadIdentity.Operations.RegisterWorkloadTrustBundle) save: unknown;
    @transition(#{event: "キャンセル"}, WorkloadIdentityPages.list) cancel: unknown;
  }>;
  @page(#{...adminContext, id: "admin-workload-trust-bundle-detail", name: "ワークロード ID 発行元の詳細", entry: "ワークロード ID 発行元", purpose: "発行者の信頼状態と利用している Agent を確認する", content: #["信頼情報と JWKS の更新結果", "有効化、無効化と削除の確認", "関連付けの一覧と Agent の資格情報へのリンク"]}) @category(Category.workload)
  detail: PageData<{
    @transition(#{event: "編集"}, WorkloadIdentityPages.edit) edit: unknown;
    @transition(#{...update, event: "公開鍵を再取得", result: "JWKS の更新結果を表示する"}, WorkloadIdentityPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.RefreshWorkloadTrustBundleJWKS) refresh: unknown;
    @transition(#{...update, event: "有効化または無効化を確認", result: "ワークロード ID 発行元の状態を更新する"}, WorkloadIdentityPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.EnableWorkloadTrustBundle, IdMagic.WorkloadIdentity.Operations.DisableWorkloadTrustBundle) status: unknown;
    @transition(#{event: "削除を確認", condition: "削除が成功", result: "一覧へ戻る"}, WorkloadIdentityPages.list) @uses(IdMagic.WorkloadIdentity.Operations.DeleteWorkloadTrustBundle) delete: unknown;
    @transition(#{event: "Agent の資格情報を開く"}, AdminAgentPages.credentials) credentials: unknown;
    @transition(#{event: "戻る"}, WorkloadIdentityPages.list) back: unknown;
  }>;
  @page(#{...adminContext, id: "admin-workload-trust-bundle-edit", name: "ワークロード ID 発行元の編集", entry: "ワークロード ID 発行元の詳細", purpose: "発行者の信頼情報を更新する", content: #["現在の発行者と検証設定", "鍵の取得元の切り替えと、保存済みの貼り付けた鍵を空欄で保つこと", "保存とキャンセル"]}) @category(Category.workload)
  edit: PageData<{
    @transition(#{event: "保存", condition: "更新が成功", result: "詳細へ戻る"}, WorkloadIdentityPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.UpdateWorkloadTrustBundle) save: unknown;
    @transition(#{event: "キャンセル"}, WorkloadIdentityPages.detail) cancel: unknown;
  }>;
}
