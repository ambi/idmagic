namespace IdMagicUi;

/**
 * ページの操作と表示状態。入力項目は宣言しない。
 * 入力の一覧は実装の画面が一次情報で、受理範囲は API プロパティの制約が定める。
 */
model PageData<Actions, States = FormStates> {
  states: States;
  actions: Actions;
}

const navigation = #{condition: "リンクを選択したとき"};
const update = #{mode: "data"};

/**
 * 共通の状態。表示の仕方は docs/design/application/user-interface.md の「表示状態」が定める。
 * 個別のページは、固有の状態をこのモデルへ加える。
 */
@commonStates
model ReadStates {
  ready: "取得した内容を表示する。";
  loading: "ページ移動中は直前の表示を保つ。初回の取得はルーターが扱う。";
  error: "表示できなければ共通エラーを表示し、操作失敗は操作の近くに残す。";
  forbidden: "権限不足を表示し、未反映の状態を保つ。";
  expired: "認証が必要なページでは再認可し、復帰できなければログインへ移る。";
  success: "成功した操作を一度通知し、表示内容を再取得する。";
}

/** 入力を伴うページに適用する状態。 */
@commonStates
model FormStates {
  ...ReadStates;
  invalid: "入力不備の表示は共通フォーム規則に従う。項目ごとの規則は別に定義する。";
  submitting: "実行中の操作を示し、二重送信を防ぐ。";
}

/** 一覧に適用する状態。 */
@commonStates
model ListStates {
  ...FormStates;
  empty: "対象がないことと、作成または検索条件を変える入口を示す。";
}

/** 複数の項目をまとめて処理する操作に適用する状態。 */
@commonStates
model BatchStates {
  partial: "成功と失敗を区別し、失敗した行と項目を示す。";
}

/** CSV の処理の結果。 */
model ImportStates {
  ...FormStates;
  ...BatchStates;
  preview: "取り込み前の内容と行ごとの問題を表示する。";
  confirm: "取り込みの適用対象と影響を確認するダイアログを表示する。";
}

/** URL を持たない表示と、システム外の到達先。 */
model Destinations {
  @destination(#{id: "external-idp", name: "外部 IdP", kind: "external", description: "フェデレーションの認証先。認証の結果を IdMagic のコールバックへ返す。"})
  idp: unknown;
  @destination(#{id: "client-application", name: "呼び出し元アプリケーション", kind: "external", description: "認可要求のリダイレクト先。認可結果と state をプロトコルに従って返す。"})
  client: unknown;
  @destination(#{id: "email", name: "通知メール", kind: "external", description: "パスワード再設定またはメール確認のリンクを届ける。リンクから該当するページへ戻る。"})
  email: unknown;
  @destination(#{id: "download", name: "ダウンロード", kind: "external", description: "エクスポートしたファイルまたは本人のデータをブラウザーへ渡す。"})
  download: unknown;
  @destination(#{id: "shared-error", name: "共通エラー表示", kind: "shared", description: "ルーターがページを表示できないときに出し、失敗の種類（未認証、権限の不足、見つからない、サーバーの失敗、接続の失敗）を区別して、再ログイン、ポータルへの戻り方、再読み込みのうち回復できる導線を示す（REQ-FRONTEND-008）。ページマーカーは error。"})
  error: unknown;
  @destination(#{id: "step-up", name: "再認証", kind: "shared", description: "元の操作の確認後、ポップアップで再認証する。成立後は一度だけ再試行し、開けなければページ全体で再認可する。"})
  stepUp: unknown;
}
