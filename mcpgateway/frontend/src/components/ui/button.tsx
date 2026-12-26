import { Button as ButtonPrimitive } from '@base-ui/react/button'
import { cva, type VariantProps } from 'class-variance-authority'
import { useOperation } from '../../console'
import { cn } from '../../lib/utils'

// idmagic/frontend/src/components/ui/button.tsx を写し、使う種類だけを残した。
export const buttonVariants = cva(
  'inline-flex shrink-0 cursor-pointer items-center justify-center rounded-md border border-transparent text-sm font-medium whitespace-nowrap transition-colors outline-none select-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50',
  {
    variants: {
      variant: {
        default: 'bg-primary text-primary-foreground hover:bg-primary/85',
        outline: 'border-border bg-card text-foreground hover:bg-muted',
        destructive:
          'border-destructive-border bg-card text-destructive hover:bg-destructive-soft focus-visible:ring-destructive/30',
      },
      size: { default: 'min-h-9 px-3 py-1', sm: 'min-h-7.5 px-2.5 text-[0.8125rem]' },
    },
    defaultVariants: { variant: 'outline', size: 'default' },
  },
)

type ButtonProps = Omit<ButtonPrimitive.Props, 'className'> &
  VariantProps<typeof buttonVariants> & { className?: string }

/** Button は、ほかの操作が終わるまで押せない。 */
export function Button({ className, variant, size, disabled, ...props }: ButtonProps) {
  const { busy } = useOperation()
  return (
    <ButtonPrimitive
      disabled={disabled || busy}
      className={cn(buttonVariants({ variant, size }), className)}
      {...props}
    />
  )
}
