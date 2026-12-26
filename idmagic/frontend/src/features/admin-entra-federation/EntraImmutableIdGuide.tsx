import { useDictionary } from '../../lib/i18n'
import { adminEntraFederationDictionary } from './AdminEntraFederationPage.i18n'

// EntraImmutableIdGuide は、ユーザー識別子の確認手順を枠付きの折り畳みで示す。手順は長く、
// 設定のたびには読まないので、開いた範囲を枠とインデントで区切って周りの設定と分ける。
export function EntraImmutableIdGuide({ className = '' }: { className?: string }) {
  const t = useDictionary(adminEntraFederationDictionary)
  return (
    <details className={`rounded-md border border-slate-200 px-3 py-2 ${className}`}>
      <summary className="cursor-pointer text-sm font-medium">{t.identityGuide}</summary>
      <section className="mt-2 grid gap-2 border-l-2 border-slate-200 pl-3 text-sm">
        <h2 className="font-semibold">{t.immutableIdHeading}</h2>
        <p>{t.immutableIdHint}</p>
        <ol className="list-decimal space-y-2 pl-5 text-xs text-slate-600">
          <li>{t.immutableIdConnectStep}</li>
          <li>{t.immutableIdMappingStep}</li>
          <li>{t.immutableIdResyncStep}</li>
          <li>{t.immutableIdCompareStep}</li>
        </ol>
        <p className="text-xs text-slate-600">{t.immutableIdEncodingHint}</p>
        <a
          className="text-xs text-accent-foreground underline"
          href="https://learn.microsoft.com/en-us/entra/identity/hybrid/connect/plan-connect-design-concepts#sourceanchor"
        >
          {t.immutableIdConnectReference}
        </a>
      </section>
    </details>
  )
}
