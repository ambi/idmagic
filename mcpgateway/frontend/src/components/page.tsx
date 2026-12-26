import { Fragment, type ReactNode, useEffect } from 'react'
import { useConsole } from '../console'
import { useLocale } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Link } from './link'
import { Button } from './ui/button'

/** Crumb は、文言と、base より後ろの経路である。 */
export type Crumb = [text: string, path: string]

export function Page({
  trail = [],
  title,
  description,
  actions,
  children,
}: {
  trail?: Crumb[]
  title: string
  description?: string
  actions?: ReactNode
  children: ReactNode
}) {
  const { t } = useLocale()
  useEffect(() => {
    document.title = `${title} — MCP Gateway`
  }, [title])
  return (
    <div className="mx-auto flex max-w-[1500px] flex-col gap-7">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          {trail.length > 0 && (
            <nav
              aria-label={t('Breadcrumb', 'パンくず')}
              className="mb-2 flex flex-wrap gap-2 text-xs font-semibold text-muted-foreground"
            >
              {trail.map(([text, path]) => (
                <Fragment key={path}>
                  <Link to={path} className="text-inherit no-underline hover:underline">
                    {text}
                  </Link>
                  <span aria-hidden="true">/</span>
                </Fragment>
              ))}
              <span aria-current="page">{title}</span>
            </nav>
          )}
          <h1 className="text-[1.375rem] leading-tight font-semibold wrap-anywhere">{title}</h1>
          {description && <p className="mt-2 max-w-[70ch] text-muted-foreground">{description}</p>}
        </div>
        <div className="flex flex-wrap gap-2">{actions}</div>
      </div>
      {children}
    </div>
  )
}

export function Card({ className, children }: { className?: string; children: ReactNode }) {
  return (
    <section
      className={cn(
        'flex min-w-0 flex-col gap-4 rounded-lg border border-border bg-card p-6',
        className,
      )}
    >
      {children}
    </section>
  )
}

export function Empty({ children }: { children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1 rounded-lg border border-border bg-card px-6 py-12 text-center text-muted-foreground">
      {children}
    </div>
  )
}

export const Heading = ({ children }: { children: ReactNode }) => (
  <h2 className="text-base font-semibold wrap-anywhere">{children}</h2>
)

export const Muted = ({ children }: { children: ReactNode }) => (
  <p className="text-[0.8125rem] text-muted-foreground">{children}</p>
)

export const Mono = ({ children }: { children: ReactNode }) => (
  <span className="font-mono text-[0.8125rem] wrap-anywhere">{children}</span>
)

export function Badge({
  tone = 'neutral',
  children,
}: {
  tone?: 'neutral' | 'good' | 'bad'
  children: ReactNode
}) {
  const tones = {
    neutral: 'border-border text-muted-foreground',
    good: 'border-transparent bg-accent text-accent-foreground',
    bad: 'border-transparent bg-destructive-soft text-destructive',
  }
  return (
    <span
      className={cn(
        'inline-block rounded-full border px-2 text-xs/5 font-medium whitespace-nowrap',
        tones[tone],
      )}
    >
      {children}
    </span>
  )
}

/** Definitions は、名前と値を並べる。false の行を省き、空の値は「—」にする。 */
export function Definitions({
  rows,
  wide = false,
}: {
  rows: (readonly [term: string, value: ReactNode] | false)[]
  wide?: boolean
}) {
  return (
    <dl className="flex flex-col gap-3">
      {rows
        .filter((row) => row !== false)
        .map(([term, value]) => (
          <div
            key={term}
            className={cn(
              wide &&
                'grid gap-0.5 border-b border-border pb-3 last:border-0 last:pb-0 md:grid-cols-[12rem_minmax(0,1fr)] md:gap-4',
            )}
          >
            <dt className="font-medium">{term}</dt>
            <dd className="wrap-anywhere">{value || '—'}</dd>
          </div>
        ))}
    </dl>
  )
}

export function Copyable({ value }: { value: string }) {
  const { t, notify } = useConsole()
  const copy = async () => {
    await navigator.clipboard.writeText(value)
    notify(t('Copied.', 'コピーしました。'))
  }
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
      <Mono>{value}</Mono>
      <Button size="sm" onClick={copy}>
        {t('Copy', 'コピー')}
      </Button>
    </div>
  )
}

const cell = 'px-4 py-3 text-left align-top'

export function Table({ columns, children }: { columns: string[]; children: ReactNode }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse">
        <thead>
          <tr className="bg-muted text-xs whitespace-nowrap text-muted-foreground">
            {columns.map((column) => (
              <th key={column} scope="col" className={cn(cell, 'font-semibold')}>
                {column}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
    </div>
  )
}

export const Cell = ({ className, children }: { className?: string; children: ReactNode }) => (
  <td className={cn(cell, 'border-t border-border wrap-anywhere', className)}>{children}</td>
)

export function NotFound({ section }: { section: Crumb }) {
  const { t } = useLocale()
  return (
    <Page trail={[section]} title={t('Not found', '見つかりません')}>
      <Empty>
        <p>
          {t(
            'It may have been deleted or renamed.',
            '削除されたか、名前が変わった可能性があります。',
          )}
        </p>
        <Link to={section[1]}>{t('Back to the list', '一覧に戻る')}</Link>
      </Empty>
    </Page>
  )
}
