import { Select as SelectPrimitive } from '@base-ui/react/select'
import { IconCheck, IconSelector } from '@tabler/icons-react'

export type SelectOption<Value extends string = string> = { value: Value; label: string }

// idmagic/frontend/src/components/ui/select.tsx を写し、一つを選ぶ使い方だけを残した。
export function Select<Value extends string>({
  options,
  value,
  onValueChange,
  ...trigger
}: {
  options: SelectOption<Value>[]
  value: Value
  onValueChange: (value: Value) => void
  id?: string
  disabled?: boolean
  'aria-describedby'?: string
}) {
  return (
    <SelectPrimitive.Root
      items={options}
      value={value}
      onValueChange={(next) => {
        if (next !== null) onValueChange(next)
      }}
    >
      <SelectPrimitive.Trigger
        className="flex h-11 w-full cursor-pointer items-center justify-between gap-2 rounded-md border border-border bg-card px-3 text-left outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/25 disabled:cursor-default disabled:bg-muted disabled:opacity-60"
        {...trigger}
      >
        <SelectPrimitive.Value />
        <SelectPrimitive.Icon
          render={<IconSelector className="size-4 shrink-0 text-muted-foreground" />}
        />
      </SelectPrimitive.Trigger>
      <SelectPrimitive.Portal>
        <SelectPrimitive.Positioner
          alignItemWithTrigger={false}
          sideOffset={4}
          className="z-50 outline-none"
        >
          <SelectPrimitive.Popup className="max-h-(--available-height) w-(--anchor-width) overflow-y-auto rounded-md border border-border bg-card p-1 shadow-lg">
            {options.map((option) => (
              <SelectPrimitive.Item
                key={option.value}
                value={option.value}
                className="flex cursor-pointer items-center justify-between gap-2 rounded-sm px-2 py-1.5 outline-none select-none data-highlighted:bg-accent data-highlighted:text-accent-foreground"
              >
                <SelectPrimitive.ItemText>{option.label}</SelectPrimitive.ItemText>
                <SelectPrimitive.ItemIndicator render={<IconCheck className="size-4" />} />
              </SelectPrimitive.Item>
            ))}
          </SelectPrimitive.Popup>
        </SelectPrimitive.Positioner>
      </SelectPrimitive.Portal>
    </SelectPrimitive.Root>
  )
}
