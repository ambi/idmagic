import type { ComponentProps, MouseEvent } from 'react'
import type { VariantProps } from 'class-variance-authority'
import { useConsole } from '../console'
import { cn } from '../lib/utils'
import { buttonVariants } from './ui/button'

/** Link は、base より後ろの経路の画面へ、読み込み直さずに移る。別のタブで開く操作はブラウザーに任せる。 */
export function Link({
  to,
  className,
  ...props
}: Omit<ComponentProps<'a'>, 'href' | 'onClick'> & { to: string }) {
  const { base, navigate } = useConsole()
  const onClick = (event: MouseEvent) => {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)
      return
    event.preventDefault()
    void navigate(to)
  }
  return (
    <a
      href={to ? `${base}/${to}` : base}
      onClick={onClick}
      className={cn('text-accent-foreground underline underline-offset-3', className)}
      {...props}
    />
  )
}

export function ButtonLink({
  variant,
  className,
  ...props
}: ComponentProps<typeof Link> & VariantProps<typeof buttonVariants>) {
  return <Link className={cn('no-underline', buttonVariants({ variant }), className)} {...props} />
}
