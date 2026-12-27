import type { IPDataSource } from '../types'
import { useDictionary } from '../lib/i18n'
import { ipDataAttributionDictionary } from './IPDataAttribution.i18n'

// IPDataAttribution は、IP の国などを引いたデータの提供元を示す。データの利用条件が、結果を表示する
// ページでの提供元へのリンクを求める (REQ-AUTHENTICATION-058)。
export function IPDataAttribution({ sources }: { sources: IPDataSource[] }) {
  const t = useDictionary(ipDataAttributionDictionary)
  if (sources.length === 0) return null
  return (
    <p className="text-xs text-slate-500">
      {t.providedBy}
      {sources.map((source, index) => (
        <span key={source.name}>
          {index > 0 ? ', ' : null}
          <a className="underline" href={source.url} target="_blank" rel="noreferrer">
            {source.name}
          </a>
        </span>
      ))}
    </p>
  )
}
