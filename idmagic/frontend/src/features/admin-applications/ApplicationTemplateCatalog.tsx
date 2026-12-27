import type { ApplicationTemplate } from '../../types'
import { useEffect, useState } from 'react'
import { listApplicationTemplates, tenantURL } from '../../api'
import { Alert } from '../../components/ui/alert'
import { useDictionary, useLocale } from '../../lib/i18n'
import { ENTRA_ID_REGISTER_PATH } from '../admin-entra-federation/entraNavigation'
import { applicationTemplatesDictionary } from './ApplicationTemplates.i18n'

// dedicatedRegistrationPaths は、専用の登録を持つ項目の ID から登録の画面への対応である。
// カタログは項目の種類だけを返し、画面の経路は管理コンソールが持つ（REQ-APPLICATION-020）。
const dedicatedRegistrationPaths: Record<string, string> = {
  'microsoft-entra-id': ENTRA_ID_REGISTER_PATH,
}

export function templateCreateURL(templateID: string): string {
  return tenantURL(`/admin/applications/templates/${encodeURIComponent(templateID)}/new`)
}

function entranceURL(template: ApplicationTemplate): string | undefined {
  if (template.kind === 'template') return templateCreateURL(template.id)
  const path = dedicatedRegistrationPaths[template.id]
  return path ? tenantURL(path) : undefined
}

type CatalogState =
  | { status: 'loading' }
  | { status: 'error' }
  | { status: 'ready'; templates: ApplicationTemplate[] }

// ApplicationTemplateCatalog は作成の画面の上部に、統合テンプレートのカタログを入口として並べる。
// 読み込めないときも、下のテンプレートを使わない作成のフォームは使える。
export function ApplicationTemplateCatalog() {
  const t = useDictionary(applicationTemplatesDictionary)
  const { locale } = useLocale()
  const [state, setState] = useState<CatalogState>({ status: 'loading' })

  useEffect(() => {
    let active = true
    listApplicationTemplates()
      .then((templates) => {
        if (active) setState({ status: 'ready', templates })
      })
      .catch(() => {
        if (active) setState({ status: 'error' })
      })
    return () => {
      active = false
    }
  }, [])

  return (
    <section aria-labelledby="integration-templates" className="grid w-full gap-2">
      <h2 id="integration-templates" className="text-sm font-semibold text-slate-950">
        {t.catalogHeading}
      </h2>
      <p className="text-xs text-slate-600">{t.catalogDescription}</p>
      {state.status === 'loading' ? (
        <p className="text-xs text-slate-500" role="status">
          {t.catalogLoading}
        </p>
      ) : null}
      {state.status === 'error' ? <Alert variant="destructive">{t.catalogLoadFailed}</Alert> : null}
      {state.status === 'ready' ? (
        <ul className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
          {state.templates.map((template) => {
            const href = entranceURL(template)
            if (!href) return null
            return (
              <li key={template.id}>
                <a
                  href={href}
                  className="grid h-full gap-0.5 rounded-md border border-slate-200 bg-white p-3 hover:border-slate-300 hover:bg-slate-50"
                >
                  <span className="text-sm font-semibold text-slate-950">{template.name}</span>
                  <span className="text-xs text-slate-500">{template.publisher}</span>
                  <span className="text-xs text-slate-600">{template.description[locale]}</span>
                </a>
              </li>
            )
          })}
        </ul>
      ) : null}
    </section>
  )
}
