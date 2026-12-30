namespace IdMagicUi;

model DirectoryConnectorPages {
  @page(#{area: Area.admin, id: "admin-directory-connectors", name: "ディレクトリ同期", entry: "管理メニュー", purpose: "ディレクトリとの接続状態を確認する", content: #["接続名、状態と最終接続", "作成、詳細と再取得"]}) @category(Category.directories)
  list: PageData<{
    @transition(#{...update, event: "再取得", result: "接続状態を更新する"}, DirectoryConnectorPages.list) @uses(IdMagic.Sourcing.Operations.ListDirectoryConnectors) refresh: unknown;
    @transition(#{event: "登録"}, DirectoryConnectorPages.create) create: unknown;
    @transition(#{event: "詳細"}, DirectoryConnectorPages.detail) detail: unknown;
  }, ListStates>;
  @page(#{area: Area.admin, id: "admin-directory-connector-create", name: "Directory Connector の登録", entry: "ディレクトリ同期の一覧", purpose: "接続を登録し、登録トークンを取得する", content: #["接続名の登録", "認証専用 Connector の SCIM 取り込み元とカスタム属性の設定", "登録トークンの一度だけの表示", "登録後のセットアップ案内"]}) @category(Category.directories)
  create: PageData<{
    @transition(#{...update, event: "登録", result: "登録トークンを表示する", toState: "success"}, DirectoryConnectorPages.create) @uses(IdMagic.Sourcing.Operations.CreateDirectoryConnector) save: unknown;
    @transition(#{event: "詳細へ", from: "success"}, DirectoryConnectorPages.detail) detail: unknown;
    @transition(#{event: "キャンセルまたは戻る"}, DirectoryConnectorPages.list) cancel: unknown;
  }>;
  @page(#{area: Area.admin, id: "admin-directory-connector-detail", name: "Directory Connector の詳細", entry: "接続の一覧または登録後", purpose: "接続の登録状態と取り込み結果を確認する", content: #["接続日時、鍵と登録期限", "登録トークン再発行と無効化の確認", "取り込み履歴と展開した失敗の詳細", "委任認証への入口"]}) @category(Category.directories)
  detail: PageData<{
    @transition(#{...update, event: "登録トークンの再発行を確認", result: "新しいトークンを一度だけ表示する"}, DirectoryConnectorPages.detail) @uses(IdMagic.Sourcing.Operations.ReissueDirectoryConnectorEnrollment) reissue: unknown;
    @transition(#{...update, event: "無効化を確認", result: "接続の無効状態を表示する"}, DirectoryConnectorPages.detail) @uses(IdMagic.Sourcing.Operations.DisableDirectoryConnector) disable: unknown;
    @transition(#{event: "委任認証"}, DirectoryConnectorPages.delegation) delegation: unknown;
    @transition(#{event: "戻る"}, DirectoryConnectorPages.list) back: unknown;
  }>;
  @page(#{area: Area.admin, id: "admin-directory-delegated-authentication", name: "ディレクトリの委任認証", entry: "Directory Connector の詳細", purpose: "認証委任の設定と疎通を確認する", content: #["有効状態、ドメインと失敗時の扱い", "認証専用 Connector での SCIM User の関連付けと解除", "ユーザーとパスワードによる認証テスト", "テスト後にパスワードを消し結果を表示する"]}) @category(Category.directories)
  delegation: PageData<{
    @transition(#{...update, event: "保存", result: "委任認証の設定を更新する"}, DirectoryConnectorPages.delegation) @uses(IdMagic.Sourcing.Operations.ConfigureDirectoryDelegation) save: unknown;
    @transition(#{...update, event: "認証をテスト", result: "認証結果を表示し送信したパスワードを消す"}, DirectoryConnectorPages.delegation) @uses(IdMagic.Sourcing.Operations.TestDirectoryDelegation) test: unknown;
    @transition(#{...update, event: "検証して関連付ける", result: "AD 認証の関連付けの成否を表示する"}, DirectoryConnectorPages.delegation) @uses(IdMagic.Sourcing.Operations.LinkScimDirectoryUser) link: unknown;
    @transition(#{...update, event: "関連付けの解除を確認", result: "解除の成否を表示する"}, DirectoryConnectorPages.delegation) @uses(IdMagic.Sourcing.Operations.UnlinkScimDirectoryUser) unlink: unknown;
    @transition(#{event: "戻る"}, DirectoryConnectorPages.detail) back: unknown;
  }>;
}
