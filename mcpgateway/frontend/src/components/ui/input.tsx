import type { ComponentProps } from 'react'
import { cn } from '../../lib/utils'

const control =
  'w-full rounded-md border border-border bg-card px-3 py-2 outline-none transition-[border-color,box-shadow] placeholder:text-muted-foreground focus:border-ring focus:ring-3 focus:ring-ring/25 read-only:bg-muted'

export function Input({ className, ...props }: ComponentProps<'input'>) {
  return <input className={cn(control, 'h-11', className)} {...props} />
}

export function Textarea({ className, ...props }: ComponentProps<'textarea'>) {
  return (
    <textarea
      className={cn(control, 'min-h-40 font-mono text-[0.8125rem]', className)}
      {...props}
    />
  )
}
