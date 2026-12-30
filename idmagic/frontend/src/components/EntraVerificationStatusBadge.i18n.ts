import { defineDictionary } from '../lib/i18n'

export const entraVerificationStatusDictionary = defineDictionary(
  {
    statusUnverified: '未確認',
    statusMatched: '設定は一致',
    statusMismatched: '設定に差分あり',
    statusStale: '再確認が必要',
  },
  {
    statusUnverified: 'Unverified',
    statusMatched: 'Settings match',
    statusMismatched: 'Settings differ',
    statusStale: 'Needs re-verification',
  },
)
