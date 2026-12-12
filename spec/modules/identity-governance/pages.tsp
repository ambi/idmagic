namespace IdMagicUi;

model LifecycleWorkflowPages {
  @page(#{...adminContext, id: "admin-lifecycle-workflows", name: "ライフサイクルワークフロー", entry: "管理メニュー", purpose: "状態変化に応じた自動処理と実行結果を管理する", content: #["ワークフローの一覧と選択した定義", "有効化、無効化と削除確認", "試行ダイアログと実行履歴", "失敗した実行の再試行"]}) @category(Category.lifecycle)
  list: PageData<{
    @transition(#{event: "追加"}, LifecycleWorkflowPages.create) create: unknown;
    @transition(#{event: "編集"}, LifecycleWorkflowPages.edit) edit: unknown;
    @transition(#{...update, event: "再取得または実行履歴を選択", result: "定義と実行結果を表示する"}, LifecycleWorkflowPages.list) @uses(IdMagic.IdGovernance.Operations.ListLifecycleWorkflows, IdMagic.IdGovernance.Operations.ListLifecycleWorkflowRuns) refresh: unknown;
    @transition(#{...update, event: "有効化または無効化・削除を確認", result: "対象の状態と一覧を更新する"}, LifecycleWorkflowPages.list) @uses(IdMagic.IdGovernance.Operations.EnableLifecycleWorkflow, IdMagic.IdGovernance.Operations.DisableLifecycleWorkflow, IdMagic.IdGovernance.Operations.DeleteLifecycleWorkflow) status: unknown;
    @transition(#{...update, event: "試行または失敗した実行を再試行", result: "試行結果または再実行の状態を表示する"}, LifecycleWorkflowPages.list) @uses(IdMagic.IdGovernance.Operations.DryRunLifecycleWorkflow, IdMagic.IdGovernance.Operations.RetryLifecycleWorkflowRun) run: unknown;
  }, ListStates>;
  @page(#{...adminContext, id: "admin-lifecycle-workflow-create", name: "ワークフローの追加", entry: "ワークフロー一覧", purpose: "開始条件と順序付きの処理を定義する", content: #["対象と開始条件", "アクションの追加、順序変更と削除", "作成とキャンセル"]}) @category(Category.lifecycle)
  create: PageData<{
    @transition(#{event: "追加", condition: "登録が成功", result: "作成したワークフローの編集へ進む"}, LifecycleWorkflowPages.edit) @uses(IdMagic.IdGovernance.Operations.CreateLifecycleWorkflow) save: unknown;
    @transition(#{event: "キャンセル"}, LifecycleWorkflowPages.list) cancel: unknown;
  }>;
  @page(#{...adminContext, id: "admin-lifecycle-workflow-edit", name: "ワークフローの編集", entry: "一覧または作成後", purpose: "リビジョンを確認して処理の定義を変更する", content: #["現在の定義とリビジョン", "対象と順序付きアクションの編集", "保存後も編集に留まり、競合と失敗を表示する"]}) @category(Category.lifecycle)
  edit: PageData<{
    @transition(#{...update, event: "保存", condition: "リビジョンが一致し更新が成功", result: "更新した定義とリビジョンを表示する"}, LifecycleWorkflowPages.edit) @uses(IdMagic.IdGovernance.Operations.UpdateLifecycleWorkflow) save: unknown;
    @transition(#{event: "キャンセルまたは戻る"}, LifecycleWorkflowPages.list) cancel: unknown;
  }>;
}

model AccessReviewPages {
  @page(#{...adminContext, id: "admin-access-reviews", name: "アクセスの見直し", entry: "管理メニュー", purpose: "見直し計画の一覧と次回の開始を確認する", content: #["見直しの目的と計画の作成の操作", "計画ごとの対象の種類、次回以降の実施の状態、次回の開始と開始の失敗", "計画の詳細への入口"]}) @category(Category.lifecycle)
  list: PageData<{
    @transition(#{...update, event: "再取得", result: "計画の一覧を更新する"}, AccessReviewPages.list) @uses(IdMagic.IdGovernance.Operations.ListAccessReviewPlans) refresh: unknown;
    @transition(#{event: "追加"}, AccessReviewPages.create) create: unknown;
    @transition(#{event: "詳細"}, AccessReviewPages.detail) detail: unknown;
  }, ListStates>;
  @page(#{...adminContext, id: "admin-access-review-create", name: "見直し計画の追加", entry: "見直し計画の一覧", purpose: "何を、誰が、いつ見直し、未回答のときにどうするかを順に指定する", content: #["1. 対象：名前、対象の種類と見直す対象", "2. 確認担当者：確認担当者と代替担当者をサーバー検索で選ぶ", "3. 時期：開始日時、実施期間と周期", "4. 期限後の処置：未回答時の処置と次回以降の実施", "設定の要約を示す保存の確認ダイアログ"]}) @category(Category.lifecycle)
  create: PageData<{
    @transition(#{event: "追加", condition: "保存が成功", result: "作成した計画の詳細へ進む"}, AccessReviewPages.detail) @uses(IdMagic.IdGovernance.Operations.CreateAccessReviewPlan) save: unknown;
    @transition(#{event: "キャンセル"}, AccessReviewPages.list) cancel: unknown;
  }>;
  @page(#{...adminContext, id: "admin-access-review-edit", name: "見直し計画の編集", entry: "計画の詳細", purpose: "次回以降の見直しの条件を変更する", content: #["追加と同じ 4 つの節に現在の設定を入れた form", "設定の要約を示す保存の確認ダイアログ"]}) @category(Category.lifecycle)
  edit: PageData<{
    @transition(#{event: "保存", condition: "更新が成功", result: "現在値を取得した詳細へ戻る"}, AccessReviewPages.detail) @uses(IdMagic.IdGovernance.Operations.UpdateAccessReviewPlan) save: unknown;
    @transition(#{event: "キャンセル"}, AccessReviewPages.detail) cancel: unknown;
  }>;
  @page(#{...adminContext, id: "admin-access-review-detail", name: "見直し計画の詳細と結果", entry: "計画の一覧または保存後", purpose: "計画の設定と、回ごとの進み具合と適用の結果を確認する", content: #["対象、確認担当者、時期と未回答時の処置の要約", "次回の開始、開始の失敗と通知の失敗", "回ごとの状態、期限と、全項目、未回答、維持、失効、適用の失敗の件数", "回ごとに開く項目ごとの判断と適用の結果", "計画の無効化と削除を確認するダイアログ"]}) @category(Category.lifecycle)
  detail: PageData<{
    @transition(#{event: "編集"}, AccessReviewPages.edit) edit: unknown;
    @transition(#{...update, event: "有効化または無効化を確認", result: "計画の有効状態を更新する"}, AccessReviewPages.detail) @uses(IdMagic.IdGovernance.Operations.UpdateAccessReviewPlan) toggle: unknown;
    @transition(#{...update, event: "再取得", result: "計画とレビュー結果を更新する"}, AccessReviewPages.detail) @uses(IdMagic.IdGovernance.Operations.ListAccessReviewPlans, IdMagic.IdGovernance.Operations.ListAccessReviews) refresh: unknown;
    @transition(#{event: "削除を確認", condition: "開始した回がなく削除が成功", result: "削除を知らせて一覧へ戻る"}, AccessReviewPages.list) @uses(IdMagic.IdGovernance.Operations.DeleteAccessReviewPlan) delete: unknown;
    @transition(#{event: "戻る"}, AccessReviewPages.list) back: unknown;
  }>;
  @page(#{...accountContext, id: "account-access-reviews", name: "担当するアクセスの見直し", entry: "本人のポータル", purpose: "担当するアクセスの維持または失効を判断する", content: #["判断が期限後に適用されることの説明", "回ごとの期限、未回答時の処置、判断済みの件数と全項目数", "未回答を先に並べた項目と、未回答かつ期限前の項目への維持と失効の操作", "失効の確認ダイアログ", "アプリケーションの割り当てへの注意"]}) @category(Category.lifecycle)
  mine: PageData<{
    @transition(#{...update, event: "継続または取消を確認", condition: "レビューが未回答かつ期限前", result: "判断と反映結果を表示する"}, AccessReviewPages.mine) @uses(IdMagic.IdGovernance.Operations.DecideAccessReview) decide: unknown;
    @transition(#{...update, event: "再取得", result: "担当レビューを更新する"}, AccessReviewPages.mine) @uses(IdMagic.IdGovernance.Operations.ListMyAccessReviews) refresh: unknown;
  }, ListStates>;
}
