import type { ComponentProps } from 'react'
import { cn } from '@/lib/utils'

// 一覧の行を選んで詳細を表示するボタン。行のクリックでも選べる表で、キーボードと支援技術から
// 同じ選択を行えるように、行を識別するセルの中へ置く。
export function RowSelectButton({
  selected,
  onSelect,
  className,
  ...props
}: Omit<ComponentProps<'button'>, 'type' | 'onClick' | 'aria-pressed' | 'onSelect'> & {
  selected: boolean
  onSelect: () => void
}) {
  return (
    <button
      {...props}
      type="button"
      aria-pressed={selected}
      className={cn('min-w-0 max-w-full rounded-sm text-left', className)}
      onClick={(event) => {
        // 行のクリックも同じ選択を呼ぶので、二重に呼ばせない。
        event.stopPropagation()
        onSelect()
      }}
    />
  )
}
