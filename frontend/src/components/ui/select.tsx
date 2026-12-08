'use client'

import type * as React from 'react'
import { Select as SelectPrimitive } from '@base-ui/react/select'

import { cn, type StringClassNameProps } from '@/lib/utils'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import { useDictionary } from '../../lib/i18n'
import { useAdminThemeProps } from '../AdminTheme'
import { IconSelector, IconCheck, IconChevronUp, IconChevronDown } from '@tabler/icons-react'

const SelectRoot = SelectPrimitive.Root

function SelectGroup({ className, ...props }: StringClassNameProps<SelectPrimitive.Group.Props>) {
  return (
    <SelectPrimitive.Group
      data-slot="select-group"
      className={cn('scroll-my-1 p-1', className)}
      {...props}
    />
  )
}

function SelectValue({ className, ...props }: StringClassNameProps<SelectPrimitive.Value.Props>) {
  return (
    <SelectPrimitive.Value
      data-slot="select-value"
      className={cn('flex flex-1 text-left', className)}
      {...props}
    />
  )
}

function SelectTrigger({
  className,
  size = 'default',
  children,
  ...props
}: StringClassNameProps<SelectPrimitive.Trigger.Props> & {
  size?: 'sm' | 'default'
}) {
  return (
    <SelectPrimitive.Trigger
      data-slot="select-trigger"
      data-size={size}
      className={cn(
        "flex w-fit items-center justify-between gap-1.5 rounded-md border border-input bg-transparent py-2 pr-2 pl-2.5 text-sm whitespace-nowrap shadow-xs transition-[color,box-shadow] outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20 data-placeholder:text-muted-foreground data-[size=default]:h-9 data-[size=sm]:h-8 *:data-[slot=select-value]:line-clamp-1 *:data-[slot=select-value]:flex *:data-[slot=select-value]:items-center *:data-[slot=select-value]:gap-1.5 dark:bg-input/30 dark:hover:bg-input/50 dark:aria-invalid:border-destructive/50 dark:aria-invalid:ring-destructive/40 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
        className,
      )}
      {...props}
    >
      {children}
      <SelectPrimitive.Icon
        render={<IconSelector className="pointer-events-none size-4 text-muted-foreground" />}
      />
    </SelectPrimitive.Trigger>
  )
}

function SelectContent({
  className,
  children,
  side = 'bottom',
  sideOffset = 4,
  align = 'center',
  alignOffset = 0,
  alignItemWithTrigger = true,
  ...props
}: StringClassNameProps<SelectPrimitive.Popup.Props> &
  Pick<
    SelectPrimitive.Positioner.Props,
    'align' | 'alignOffset' | 'side' | 'sideOffset' | 'alignItemWithTrigger'
  >) {
  const theme = useAdminThemeProps()
  return (
    <SelectPrimitive.Portal {...theme}>
      <SelectPrimitive.Positioner
        side={side}
        sideOffset={sideOffset}
        align={align}
        alignOffset={alignOffset}
        alignItemWithTrigger={alignItemWithTrigger}
        className="isolate z-50"
      >
        <SelectPrimitive.Popup
          data-slot="select-content"
          data-align-trigger={alignItemWithTrigger}
          className={cn(
            'relative isolate z-50 max-h-(--available-height) w-(--anchor-width) min-w-36 overflow-x-hidden overflow-y-auto rounded-md bg-popover text-popover-foreground shadow-sm ring-1 ring-foreground/10',
            className,
          )}
          {...props}
        >
          <SelectScrollUpButton />
          <SelectPrimitive.List>{children}</SelectPrimitive.List>
          <SelectScrollDownButton />
        </SelectPrimitive.Popup>
      </SelectPrimitive.Positioner>
    </SelectPrimitive.Portal>
  )
}

function SelectLabel({
  className,
  ...props
}: StringClassNameProps<SelectPrimitive.GroupLabel.Props>) {
  return (
    <SelectPrimitive.GroupLabel
      data-slot="select-label"
      className={cn('px-2 py-1.5 text-xs text-muted-foreground', className)}
      {...props}
    />
  )
}

function SelectItem({
  className,
  children,
  ...props
}: StringClassNameProps<SelectPrimitive.Item.Props>) {
  return (
    <SelectPrimitive.Item
      data-slot="select-item"
      className={cn(
        "relative flex w-full cursor-default items-center gap-2 rounded-sm py-1.5 pr-8 pl-2 text-sm outline-hidden select-none focus:bg-accent focus:text-accent-foreground not-data-[variant=destructive]:focus:**:text-accent-foreground data-disabled:pointer-events-none data-disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4 *:[span]:last:flex *:[span]:last:items-center *:[span]:last:gap-2",
        className,
      )}
      {...props}
    >
      <SelectPrimitive.ItemText className="flex flex-1 shrink-0 gap-2 whitespace-nowrap">
        {children}
      </SelectPrimitive.ItemText>
      <SelectPrimitive.ItemIndicator
        render={
          <span className="pointer-events-none absolute right-2 flex size-4 items-center justify-center" />
        }
      >
        <IconCheck className="pointer-events-none" />
      </SelectPrimitive.ItemIndicator>
    </SelectPrimitive.Item>
  )
}

function SelectSeparator({
  className,
  ...props
}: StringClassNameProps<SelectPrimitive.Separator.Props>) {
  return (
    <SelectPrimitive.Separator
      data-slot="select-separator"
      className={cn('pointer-events-none -mx-1 my-1 h-px bg-border', className)}
      {...props}
    />
  )
}

function SelectScrollUpButton({
  className,
  ...props
}: StringClassNameProps<React.ComponentProps<typeof SelectPrimitive.ScrollUpArrow>>) {
  return (
    <SelectPrimitive.ScrollUpArrow
      data-slot="select-scroll-up-button"
      className={cn(
        "top-0 z-10 flex w-full cursor-default items-center justify-center bg-popover py-1 [&_svg:not([class*='size-'])]:size-4",
        className,
      )}
      {...props}
    >
      <IconChevronUp />
    </SelectPrimitive.ScrollUpArrow>
  )
}

function SelectScrollDownButton({
  className,
  ...props
}: StringClassNameProps<React.ComponentProps<typeof SelectPrimitive.ScrollDownArrow>>) {
  return (
    <SelectPrimitive.ScrollDownArrow
      data-slot="select-scroll-down-button"
      className={cn(
        "bottom-0 z-10 flex w-full cursor-default items-center justify-center bg-popover py-1 [&_svg:not([class*='size-'])]:size-4",
        className,
      )}
      {...props}
    >
      <IconChevronDown />
    </SelectPrimitive.ScrollDownArrow>
  )
}

export type SelectOption = { value: string; label: string }

type SelectOptionGroup = { label: string; options: SelectOption[] }

type IdMagicSelectProps = {
  options: (SelectOption | SelectOptionGroup)[]
  placeholder?: string
  name?: string
  required?: boolean
  disabled?: boolean
} & Pick<
  React.ComponentProps<typeof SelectTrigger>,
  'id' | 'className' | 'aria-label' | 'aria-invalid' | 'aria-describedby' | 'onBlur'
> &
  (
    | { multiple?: false; value: string; onValueChange?: (value: string) => void }
    | { multiple: true; value: string[]; onValueChange: (values: string[]) => void }
  )

function optionElement(option: SelectOption) {
  return (
    <SelectItem key={option.value} value={option.value} data-value={option.value}>
      {option.label}
    </SelectItem>
  )
}

function Select({
  options,
  placeholder,
  name,
  required,
  disabled,
  'aria-label': ariaLabel,
  id,
  className,
  'aria-invalid': invalid,
  'aria-describedby': describedBy,
  onBlur,
  ...selection
}: IdMagicSelectProps) {
  const t = useDictionary(commonDictionary)
  const resolvedPlaceholder = placeholder ?? t.selectPlaceholder
  const items = options.flatMap((option) => ('options' in option ? option.options : [option]))
  const current = items.find((option) => option.value === selection.value)
  const content = (
    <>
      <SelectTrigger
        id={id}
        aria-label={ariaLabel ?? (id ? undefined : (current?.label ?? resolvedPlaceholder))}
        aria-invalid={invalid}
        aria-describedby={describedBy}
        onBlur={onBlur}
        className={cn('w-full', className)}
      >
        <SelectValue placeholder={resolvedPlaceholder} />
      </SelectTrigger>
      <SelectContent>
        {options.map((option) =>
          'options' in option ? (
            <SelectGroup key={option.label}>
              <SelectLabel>{option.label}</SelectLabel>
              {option.options.map(optionElement)}
            </SelectGroup>
          ) : (
            optionElement(option)
          ),
        )}
      </SelectContent>
    </>
  )
  return selection.multiple ? (
    <SelectRoot<string, true>
      multiple
      items={items}
      value={selection.value}
      onValueChange={selection.onValueChange}
      disabled={disabled}
      required={required}
      name={name}
    >
      {content}
    </SelectRoot>
  ) : (
    <SelectRoot<string>
      items={items}
      value={selection.value}
      onValueChange={(next) => selection.onValueChange?.(next ?? '')}
      disabled={disabled}
      required={required}
      name={name}
    >
      {content}
    </SelectRoot>
  )
}

export {
  Select,
  SelectRoot,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectScrollDownButton,
  SelectScrollUpButton,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
}
