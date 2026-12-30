namespace IdMagicUi;

model EntraFederationPages {
  @page(#{area: Area.admin, id: "admin-entra-id-register", name: "Microsoft Entra ID の登録", entry: "アプリケーションの追加", purpose: "Entra のテナントに対応する Microsoft Entra ID のアプリを登録する", content: #["Entra のテナント ID", "Microsoft 365 などへのサインインに使うことの説明"]}) @category(Category.federation)
  register: PageData<{
    @transition(#{event: "登録", condition: "登録が成功", result: "登録したアプリの詳細へ進む"}, AdminApplicationPages.detail) @uses(IdMagic.Application.Operations.RegisterMicrosoft365Application) register: unknown;
    @transition(#{event: "キャンセル"}, AdminApplicationPages.create) cancel: unknown;
  }, FormStates>;
  @page(#{area: Area.admin, id: "admin-entra-federation-add", name: "Entra ドメインの追加", entry: "Microsoft Entra ID のアプリの詳細", purpose: "ドメインの信頼を登録する", content: #["ドメインと信頼先の設定", "Immutable ID と移行の案内"]}) @category(Category.federation)
  create: PageData<{
    @transition(#{event: "登録", condition: "保存が成功", result: "登録したドメインへ進む"}, EntraFederationPages.detail) @uses(IdMagic.WsFederation.Operations.ConfigureEntraFederation) save: unknown;
    @transition(#{event: "キャンセル"}, AdminApplicationPages.detail) cancel: unknown;
  }>;
  @page(#{area: Area.admin, id: "admin-entra-federation-domain", name: "ドメインの詳細", entry: "Microsoft Entra ID のアプリの詳細", purpose: "設定を適用し、確認ファイルを照合してサインインを確認する", content: #["アプリに割り当てがないときの警告", "連携の状態と次の操作", "適用用と確認専用のスクリプトのコピー", "確認ファイルの取り込み", "解除時の切り戻しと影響の確認"]}) @category(Category.federation)
  detail: PageData<{
    @transition(#{...update, event: "観測結果を記録", result: "信頼情報の照合結果を更新する"}, EntraFederationPages.detail) @uses(IdMagic.WsFederation.Operations.RecordEntraFederationObservation) record: unknown;
    @transition(#{event: "編集"}, EntraFederationPages.edit) edit: unknown;
    @transition(#{event: "登録解除を確認", condition: "解除が成功", result: "アプリの詳細へ戻る"}, AdminApplicationPages.detail) @uses(IdMagic.WsFederation.Operations.RemoveEntraFederationDomain) remove: unknown;
    @transition(#{event: "署名鍵を管理"}, XmlFederationKeyPages.keys) keys: unknown;
    @transition(#{event: "Microsoft Entra ID のアプリへ戻る"}, AdminApplicationPages.detail) back: unknown;
  }>;
  @page(#{area: Area.admin, id: "admin-entra-federation-edit", name: "Entra ドメインの編集", entry: "ドメイン詳細", purpose: "ドメインの信頼設定を更新する", content: #["現在の設定と変更", "保存とキャンセル"]}) @category(Category.federation)
  edit: PageData<{
    @transition(#{event: "保存", condition: "保存が成功", result: "ドメイン詳細へ戻る"}, EntraFederationPages.detail) @uses(IdMagic.WsFederation.Operations.ConfigureEntraFederation) save: unknown;
    @transition(#{event: "キャンセル"}, EntraFederationPages.detail) cancel: unknown;
  }>;
}
