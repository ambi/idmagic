import { IconHelpCircle, IconLock } from '@tabler/icons-react'
import type { ReactNode } from 'react'
import { tenantBrandStyle, useTenantBranding } from '../lib/useTenantBranding'
import { useDictionary } from '../lib/i18n'
import { Brand } from './Brand'
import { LanguageSwitcher } from './LanguageSwitcher'
import { shellDictionary } from './shell.i18n'

type AuthShellProps = {
  children: ReactNode
  asideTitle?: string
  asideText?: string
  // aside=false で左のプロモ枠を出さない (認証済み self-service 画面向け)。
  aside?: boolean
  useSignInAside?: boolean
}

export function AuthShell({
  children,
  asideTitle,
  asideText,
  aside = true,
  useSignInAside = false,
}: AuthShellProps) {
  const t = useDictionary(shellDictionary)
  const branding = useTenantBranding()
  const signInAside = useSignInAside ? branding.sign_in_aside : undefined
  const showAside = aside && signInAside?.mode !== 'hidden'
  const asideCopy = signInAside?.mode === 'custom' ? signInAside : undefined
  const footerLinks = [branding.footer_link_1, branding.footer_link_2].filter(
    (link): link is { label: string; url: string } => Boolean(link?.label && link.url),
  )

  return (
    <div className="auth-background" style={tenantBrandStyle(branding)}>
      <div className="auth-container">
        <div className={showAside ? 'auth-frame' : 'auth-frame auth-frame--solo'}>
          {showAside ? (
            <aside className="auth-aside">
              <Brand inverse productName={branding.product_name} logoURL={branding.logo_url} />

              <div className="auth-aside-copy">
                <h2 className="aside-title">
                  {asideCopy?.title ?? asideTitle ?? t.defaultAuthAsideTitle}
                </h2>
                <p className="aside-text whitespace-pre-line">
                  {asideCopy?.text ?? asideText ?? t.defaultAuthAsideText}
                </p>
              </div>
            </aside>
          ) : null}

          <main className="auth-main">
            <div className="auth-main-body">
              <div className="mobile-brand text-slate-950">
                <Brand productName={branding.product_name} logoURL={branding.logo_url} />
              </div>
              <div className="mb-7 flex items-center justify-between">
                <span className="flex items-center gap-2 text-xs font-medium text-slate-500">
                  <IconLock size={14} aria-hidden="true" />
                  {t.secureAuthentication}
                </span>
                <LanguageSwitcher />
              </div>

              {children}

              <footer className="mt-9 flex flex-wrap items-center justify-center gap-x-3 gap-y-2 border-t border-slate-100 pt-5 text-xs text-slate-500">
                <span className="flex items-center gap-1.5">
                  <IconHelpCircle size={14} aria-hidden="true" />
                  {t.contactAdministrator}
                </span>
                {footerLinks.map((link) => (
                  <a
                    key={`${link.label}:${link.url}`}
                    href={link.url}
                    target="_blank"
                    rel="noreferrer noopener"
                    className="font-medium text-accent-foreground hover:underline"
                  >
                    {link.label}
                  </a>
                ))}
                {branding.footer_text ? <span>{branding.footer_text}</span> : null}
              </footer>
            </div>
          </main>
        </div>
      </div>
    </div>
  )
}
