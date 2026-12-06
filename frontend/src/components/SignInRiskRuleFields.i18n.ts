import { defineDictionary } from '../lib/i18n'

export const signInRiskRuleDictionary = defineDictionary(
  {
    actionLabel: 'リスクの高いサインインへの対応',
    actionOff: '何もしない',
    actionMfa: '第二要素を求める',
    actionBlock: 'ブロックする',
    minimumLabel: '対象にするリスク',
    levelLow: '低以上',
    levelMedium: '中以上',
    levelHigh: '高のみ',
    help: '見慣れない端末やネットワーク、直前のパスワードの失敗の多発からリスクを判定します。第二要素を求める場合、信頼済みデバイスでは代えられず、第二要素を登録していないユーザーは拒否されます。',
    summaryMfa: 'リスク{level}: 第二要素を求める',
    summaryBlock: 'リスク{level}: ブロック',
  },
  {
    actionLabel: 'Response to risky sign-ins',
    actionOff: 'Do nothing',
    actionMfa: 'Require a second factor',
    actionBlock: 'Block',
    minimumLabel: 'Risk to act on',
    levelLow: 'Low and above',
    levelMedium: 'Medium and above',
    levelHigh: 'High only',
    help: 'Risk is judged from unfamiliar devices and networks and from bursts of recent password failures. When a second factor is required, a trusted device does not count, and users without a second factor are refused.',
    summaryMfa: 'Risk {level}: require a second factor',
    summaryBlock: 'Risk {level}: block',
  },
)

export type SignInRiskRuleDictionary = (typeof signInRiskRuleDictionary)['ja']
