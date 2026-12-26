import { type FormEvent, type ReactNode, useId, useState } from 'react'
import { useConsole, useOperation } from '../console'
import { cn } from '../lib/utils'
import { ErrorArea } from './alert'
import { ButtonLink } from './link'
import { Heading, Mono, Muted } from './page'
import { Button } from './ui/button'
import { Input } from './ui/input'

const hintStyle = 'text-[0.8125rem] text-muted-foreground'

/** Form は、保存の失敗を示しながら入力を残す。 */
export function Form({
  submit,
  submitLabel,
  cancel,
  children,
}: {
  submit: () => Promise<void>
  submitLabel: string
  /** cancel は、取り消したときに開く経路である。 */
  cancel: string
  children: ReactNode
}) {
  const { t } = useConsole()
  const { run } = useOperation()
  const [failure, setFailure] = useState<string>()
  const onSubmit = (event: FormEvent) => {
    event.preventDefault()
    void run(submit, setFailure)
  }
  return (
    <div className="flex flex-col gap-4">
      <ErrorArea message={failure} />
      <form
        onSubmit={onSubmit}
        className="max-w-[1120px] divide-y divide-border rounded-lg border border-border bg-card"
      >
        {children}
        <div className="flex justify-end gap-2 px-6 py-4">
          <ButtonLink to={cancel}>{t('Cancel', 'キャンセル')}</ButtonLink>
          <Button type="submit" variant="default">
            {submitLabel}
          </Button>
        </div>
      </form>
    </div>
  )
}

export function FormSection({
  title,
  description,
  children,
}: {
  title: string
  description?: string
  children: ReactNode
}) {
  return (
    <section className="flex flex-col gap-5 p-6">
      <div className="flex flex-col gap-1">
        <Heading>{title}</Heading>
        {description && <Muted>{description}</Muted>}
      </div>
      {children}
    </section>
  )
}

type Control = { id: string; 'aria-describedby': string | undefined }

/** Field は、ラベルと説明を入力に結び付ける。children は渡された属性を入力に付ける。 */
export function Field({
  label,
  hint,
  children,
}: {
  label: string
  hint?: ReactNode
  children: (control: Control) => ReactNode
}) {
  const id = useId()
  const hintID = `${id}-hint`
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="font-medium">
        {label}
      </label>
      {children({ id, 'aria-describedby': hint ? hintID : undefined })}
      {hint && (
        <div id={hintID} className={hintStyle}>
          {hint}
        </div>
      )}
    </div>
  )
}

const scopeInput = { spellCheck: false, autoCapitalize: 'none' } as const

/** ScopesInput は、空白で区切ったスコープの入力である。 */
export function ScopesInput(props: React.ComponentProps<typeof Input>) {
  return <Input {...scopeInput} {...props} />
}

export function Check({
  label,
  checked,
  onChange,
  disabled,
}: {
  label: ReactNode
  checked: boolean
  onChange: (checked: boolean) => void
  disabled?: boolean
}) {
  return (
    <label className="flex cursor-pointer items-start gap-2.5">
      <input
        type="checkbox"
        checked={checked}
        disabled={disabled}
        onChange={(event) => onChange(event.target.checked)}
        className="mt-1 size-4 shrink-0 accent-accent-foreground"
      />
      <span className="min-w-0">{label}</span>
    </label>
  )
}

export type Choice<T extends string> = { value: T; label: string; hint?: string }

/** Choices は、説明を持つ選択肢を枠で並べる。 */
export function Choices<T extends string>({
  legend,
  options,
  value,
  onChange,
}: {
  legend: string
  options: Choice<T>[]
  value: T
  onChange: (value: T) => void
}) {
  const name = useId()
  return (
    <fieldset className="min-w-0">
      <legend className="mb-1.5 font-medium">{legend}</legend>
      <div className={choiceGrid}>
        {options.map((option) => (
          <label
            key={option.value}
            className="flex cursor-pointer items-start gap-2.5 rounded-md border border-border px-4 py-3.5 has-checked:border-accent-foreground has-checked:bg-accent"
          >
            <input
              type="radio"
              name={name}
              checked={option.value === value}
              onChange={() => onChange(option.value)}
              className="mt-1 size-4 shrink-0 accent-accent-foreground"
            />
            <span>
              <strong className="block font-semibold">{option.label}</strong>
              {option.hint && <span className={cn('block', hintStyle)}>{option.hint}</span>}
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}

export const choiceGrid = 'grid grid-cols-[repeat(auto-fit,minmax(15rem,1fr))] gap-3'

/** Item は、行を足したり消したりできる一覧の一行である。 */
export const Item = ({ className, children }: { className?: string; children: ReactNode }) => (
  <div
    data-item=""
    className={cn('flex flex-col gap-3 rounded-md border border-border p-4', className)}
  >
    {children}
  </div>
)

export function Details({
  summary,
  open = false,
  children,
}: {
  summary: string
  /** open は最初の状態だけを決める。 */
  open?: boolean
  children: ReactNode
}) {
  const [initial] = useState(open)
  return (
    <details open={initial}>
      <summary className="cursor-pointer font-medium text-accent-foreground">{summary}</summary>
      <div className="mt-4 flex flex-col gap-4">{children}</div>
    </details>
  )
}

/** NameField は名前（公開パス）の入力で、できあがる MCP サーバーの URL を入力に合わせて示す。 */
export function NameField({
  value,
  onChange,
}: {
  value: string
  onChange: (value: string) => void
}) {
  const { t, session } = useConsole()
  return (
    <Field
      label={t('Name', '名前')}
      hint={
        <>
          <p>
            {t(
              'Becomes the end of the URL that clients connect to. Lowercase letters, digits and hyphens.',
              'クライアントが接続する URL の末尾になります。英小文字、数字、ハイフンを使います。',
            )}
          </p>
          <p>
            {t('MCP server URL: ', 'MCP サーバーの URL：')}
            <Mono>{session.mcp_base_url + (value.trim() || '…')}</Mono>
          </p>
        </>
      }
    >
      {(control) => (
        <Input
          {...control}
          required
          pattern="[a-z0-9]([a-z0-9\-]{0,61}[a-z0-9])?"
          title={t('Lowercase letters, digits and hyphens', '英小文字、数字、ハイフン')}
          placeholder="docs"
          value={value}
          onChange={(event) => onChange(event.target.value)}
        />
      )}
    </Field>
  )
}
