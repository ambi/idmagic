namespace IdMagicUi;

model WorkloadIdentityPages {
  @page(#{...adminContext, id: "admin-workload-identity", name: "ワークロード ID 連携", entry: "管理メニューの Agent の直後", purpose: "Agent が動く環境（SPIRE、Kubernetes など）が発行する ID を信頼する設定を、複数の Agent で共有するワークロード ID 連携先として管理する", content: #["発行者またはトラストドメイン、方式と状態", "再取得、登録と詳細"]}) @category(Category.workload)
  list: PageData<{
    @transition(#{...update, event: "再取得", result: "連携先の一覧を更新する"}, WorkloadIdentityPages.list) @uses(IdMagic.WorkloadIdentity.Operations.ListWorkloadTrustBundles) refresh: unknown;
    @transition(#{event: "登録"}, WorkloadIdentityPages.create) create: unknown;
    @transition(#{event: "詳細"}, WorkloadIdentityPages.detail) detail: unknown;
  }, ListStates>;
  @page(#{...adminContext, id: "admin-workload-trust-bundle-create", name: "連携先を登録", entry: "連携先の一覧", purpose: "外部発行者と検証に使う信頼情報を登録する", content: #["OIDC と SPIFFE の方式", "OIDC の発行者、SPIFFE のトラストドメイン", "署名の検証に使う鍵の、URL からの取得か貼り付けかの選択と、選んだ方の入力", "SPIFFE の発行者と最大有効期間の詳細設定", "発行者メタデータの取得候補"]}) @category(Category.workload)
  create: PageData<{
    @transition(#{...update, event: "メタデータを取得", result: "発行者の設定候補を表示する"}, WorkloadIdentityPages.create) @uses(IdMagic.WorkloadIdentity.Operations.DiscoverWorkloadIssuerMetadata) discover: unknown;
    @transition(#{event: "登録", condition: "作成が成功", result: "一覧へ戻る"}, WorkloadIdentityPages.list) @uses(IdMagic.WorkloadIdentity.Operations.RegisterWorkloadTrustBundle) save: unknown;
    @transition(#{event: "キャンセル"}, WorkloadIdentityPages.list) cancel: unknown;
  }>;
  @page(#{...adminContext, id: "admin-workload-trust-bundle-detail", name: "連携先の詳細", entry: "連携先の一覧", purpose: "発行者の信頼状態と利用している Agent を確認する", content: #["信頼情報と JWKS の更新結果", "有効化、無効化と削除の確認", "関連付けの一覧と Agent の資格情報へのリンク"]}) @category(Category.workload)
  detail: PageData<{
    @transition(#{event: "編集"}, WorkloadIdentityPages.edit) edit: unknown;
    @transition(#{...update, event: "公開鍵を再取得", result: "JWKS の更新結果を表示する"}, WorkloadIdentityPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.RefreshWorkloadTrustBundleJWKS) refresh: unknown;
    @transition(#{...update, event: "有効化または無効化を確認", result: "連携先の状態を更新する"}, WorkloadIdentityPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.EnableWorkloadTrustBundle, IdMagic.WorkloadIdentity.Operations.DisableWorkloadTrustBundle) status: unknown;
    @transition(#{event: "削除を確認", condition: "削除が成功", result: "一覧へ戻る"}, WorkloadIdentityPages.list) @uses(IdMagic.WorkloadIdentity.Operations.DeleteWorkloadTrustBundle) delete: unknown;
    @transition(#{event: "Agent の資格情報を開く"}, AdminAgentPages.credentials) credentials: unknown;
    @transition(#{event: "戻る"}, WorkloadIdentityPages.list) back: unknown;
  }>;
  @page(#{...adminContext, id: "admin-workload-trust-bundle-edit", name: "連携先を編集", entry: "連携先の詳細", purpose: "発行者の信頼情報を更新する", content: #["現在の発行者と検証設定", "鍵の取得元の切り替えと、保存済みの貼り付けた鍵を空欄で保つこと", "保存とキャンセル"]}) @category(Category.workload)
  edit: PageData<{
    @transition(#{event: "保存", condition: "更新が成功", result: "詳細へ戻る"}, WorkloadIdentityPages.detail) @uses(IdMagic.WorkloadIdentity.Operations.UpdateWorkloadTrustBundle) save: unknown;
    @transition(#{event: "キャンセル"}, WorkloadIdentityPages.detail) cancel: unknown;
  }>;
}
