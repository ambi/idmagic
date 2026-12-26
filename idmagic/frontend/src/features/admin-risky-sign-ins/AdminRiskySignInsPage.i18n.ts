import { defineDictionary } from '../../lib/i18n'

export const adminRiskySignInsDictionary = defineDictionary(
  {
    pageDescription:
      '普段と違う端末やネットワーク、失敗の続いた後のサインインを確認し、安全か侵害かを記録します。記録はサインインから 90 日で消えます。',
    stateFilterLabel: '確認の状態',
    anyState: '（すべて）',
    stateUnreviewed: '未確認',
    stateConfirmedSafe: '安全を確認済み',
    stateConfirmedCompromised: '侵害を確認済み',
    headerUser: 'ユーザー',
    headerRisk: 'リスク',
    headerSource: '送信元',
    headerDetectedAt: '日時',
    headerState: '確認の状態',
    headerActions: '操作',
    levelLow: '低',
    levelMedium: '中',
    levelHigh: '高',
    signalUnfamiliarDevice: '見慣れない端末',
    signalUnfamiliarNetwork: '見慣れないネットワーク',
    signalAccountFailureBurst: 'アカウントへの失敗の集中',
    signalIPFailureBurst: '送信元からの失敗の集中',
    deletedUser: '削除されたユーザー',
    empty: 'リスクのあるサインインはありません。',
    confirmSafe: '安全を確認',
    confirmCompromised: '侵害を確認',
    confirmSafeDescription:
      '本人のサインインであると確認できたときだけ実行してください。このサインインの端末とネットワークを見慣れたものとして扱い、次からはこれらを理由にリスクとしません。後から侵害の確認へ変えられます。',
    confirmCompromisedDescription:
      'ユーザーのすべてのセッション、それに結び付いたトークン、信頼済みデバイスを失効させ、このサインインの端末とネットワークを見慣れたものから外します。終了したセッションは元に戻せません。ユーザーのリスクを高にし、サインインポリシーの規則に従って次のサインインを制限します。パスワードは変わらないので、確認した後に変更が必要です。',
    safeConfirmed: 'サインインの安全を確認しました。',
    compromisedConfirmed:
      'サインインの侵害を確認し、ユーザーのセッションを終了しました。パスワードは変わっていません。ユーザーの資格情報を確認し、パスワードを変更してください。',
    openUser: 'ユーザーを開く',
    confirmFailed: 'サインインを確認できませんでした。',
  },
  {
    pageDescription:
      'Review sign-ins from an unusual device or network, or after repeated failures, and record whether each one is safe or compromised. Records are deleted 90 days after the sign-in.',
    stateFilterLabel: 'Review state',
    anyState: '(Any)',
    stateUnreviewed: 'Not reviewed',
    stateConfirmedSafe: 'Confirmed safe',
    stateConfirmedCompromised: 'Confirmed compromised',
    headerUser: 'User',
    headerRisk: 'Risk',
    headerSource: 'Source',
    headerDetectedAt: 'Time',
    headerState: 'Review state',
    headerActions: 'Actions',
    levelLow: 'Low',
    levelMedium: 'Medium',
    levelHigh: 'High',
    signalUnfamiliarDevice: 'Unfamiliar device',
    signalUnfamiliarNetwork: 'Unfamiliar network',
    signalAccountFailureBurst: 'Repeated failures for the account',
    signalIPFailureBurst: 'Repeated failures from the source',
    deletedUser: 'Deleted user',
    empty: 'There are no risky sign-ins.',
    confirmSafe: 'Confirm safe',
    confirmCompromised: 'Confirm compromised',
    confirmSafeDescription:
      'Do this only when you have verified that the user made this sign-in. Its device and network become familiar and no longer count as a risk. You can change the result to compromised later.',
    confirmCompromisedDescription:
      "This revokes all of the user's sessions, the tokens bound to them, and their trusted devices, and stops treating this device and network as familiar. Ended sessions cannot be restored. The user becomes high risk, and the sign-in policy rules then restrict the next sign-ins. The password does not change, so change it afterwards.",
    safeConfirmed: 'The sign-in has been confirmed safe.',
    compromisedConfirmed:
      "The sign-in has been confirmed compromised and the user's sessions have ended. The password has not changed. Review the user's credentials and change the password.",
    openUser: 'Open user',
    confirmFailed: "Couldn't confirm the sign-in.",
  },
)
