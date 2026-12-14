import { forwardRef, type CSSProperties, type ReactNode } from 'react'
import * as MenuPrimitive from '@radix-ui/react-dropdown-menu'
import * as SelectPrimitive from '@radix-ui/react-select'
import { Check, ChevronDown, ChevronRight } from 'lucide-react'
import { cn } from '../lib/utils'

/* 全局统一下拉系统：所有菜单与选择器都基于这两组无样式组件，
   视觉统一由 styles/index.css 中的 .dropdown-* 规则负责。 */

export const Dropdown = MenuPrimitive.Root
export const DropdownTrigger = MenuPrimitive.Trigger
export const DropdownRadioGroup = MenuPrimitive.RadioGroup
export const DropdownSub = MenuPrimitive.Sub

export const DropdownContent = forwardRef<
  React.ElementRef<typeof MenuPrimitive.Content>,
  React.ComponentPropsWithoutRef<typeof MenuPrimitive.Content>
>(({ className, sideOffset = 6, collisionPadding = 8, ...props }, ref) => (
  <MenuPrimitive.Portal>
    <MenuPrimitive.Content ref={ref} sideOffset={sideOffset} collisionPadding={collisionPadding} className={cn('dropdown-content', className)} {...props} />
  </MenuPrimitive.Portal>
))
DropdownContent.displayName = 'DropdownContent'

export const DropdownSubContent = forwardRef<
  React.ElementRef<typeof MenuPrimitive.SubContent>,
  React.ComponentPropsWithoutRef<typeof MenuPrimitive.SubContent>
>(({ className, sideOffset = 4, collisionPadding = 8, ...props }, ref) => (
  <MenuPrimitive.Portal>
    <MenuPrimitive.SubContent ref={ref} sideOffset={sideOffset} collisionPadding={collisionPadding} className={cn('dropdown-content dropdown-sub-content', className)} {...props} />
  </MenuPrimitive.Portal>
))
DropdownSubContent.displayName = 'DropdownSubContent'

type ItemProps = React.ComponentPropsWithoutRef<typeof MenuPrimitive.Item> & { icon?: ReactNode }
type RadioItemProps = React.ComponentPropsWithoutRef<typeof MenuPrimitive.RadioItem> & { icon?: ReactNode }
type SubTriggerProps = React.ComponentPropsWithoutRef<typeof MenuPrimitive.SubTrigger> & { icon?: ReactNode }

export const DropdownItem = forwardRef<React.ElementRef<typeof MenuPrimitive.Item>, ItemProps>(({ className, icon, children, ...props }, ref) => (
  <MenuPrimitive.Item ref={ref} className={cn('dropdown-item', className)} {...props}>
    {icon}
    <span className="dropdown-item-text">{children}</span>
  </MenuPrimitive.Item>
))
DropdownItem.displayName = 'DropdownItem'

export const DropdownRadioItem = forwardRef<React.ElementRef<typeof MenuPrimitive.RadioItem>, RadioItemProps>(({ className, icon, children, ...props }, ref) => (
  <MenuPrimitive.RadioItem ref={ref} className={cn('dropdown-item dropdown-radio-item', className)} {...props}>
    {icon}
    <span className="dropdown-item-text">{children}</span>
    <MenuPrimitive.ItemIndicator className="dropdown-item-indicator"><Check size={14} /></MenuPrimitive.ItemIndicator>
  </MenuPrimitive.RadioItem>
))
DropdownRadioItem.displayName = 'DropdownRadioItem'

export const DropdownSubTrigger = forwardRef<React.ElementRef<typeof MenuPrimitive.SubTrigger>, SubTriggerProps>(({ className, icon, children, ...props }, ref) => (
  <MenuPrimitive.SubTrigger ref={ref} className={cn('dropdown-item dropdown-sub-trigger', className)} {...props}>
    {icon}
    <span className="dropdown-item-text">{children}</span>
    <ChevronRight size={14} className="dropdown-item-trailing" />
  </MenuPrimitive.SubTrigger>
))
DropdownSubTrigger.displayName = 'DropdownSubTrigger'

export const DropdownSeparator = forwardRef<React.ElementRef<typeof MenuPrimitive.Separator>, React.ComponentPropsWithoutRef<typeof MenuPrimitive.Separator>>(({ className, ...props }, ref) => (
  <MenuPrimitive.Separator ref={ref} className={cn('dropdown-separator', className)} {...props} />
))
DropdownSeparator.displayName = 'DropdownSeparator'

export const DropdownLabel = forwardRef<React.ElementRef<typeof MenuPrimitive.Label>, React.ComponentPropsWithoutRef<typeof MenuPrimitive.Label>>(({ className, ...props }, ref) => (
  <MenuPrimitive.Label ref={ref} className={cn('dropdown-label', className)} {...props} />
))
DropdownLabel.displayName = 'DropdownLabel'

export type SelectOption = { value: string; label: ReactNode; disabled?: boolean }

export type SelectProps = {
  value: string
  onValueChange: (value: string) => void
  options: SelectOption[]
  placeholder?: string
  className?: string
  style?: CSSProperties
  disabled?: boolean
  id?: string
  name?: string
  'aria-label'?: string
}

/** 下拉选择器：外观与输入框一致，展开后使用统一的下拉浮层。 */
export function Select({ value, onValueChange, options, placeholder = '请选择', className, style, disabled, id, name, 'aria-label': ariaLabel }: SelectProps) {
  const current = options.find(option => option.value === value)
  return (
    <SelectPrimitive.Root value={value} onValueChange={onValueChange} disabled={disabled} name={name}>
      <SelectPrimitive.Trigger id={id} aria-label={ariaLabel} className={cn('input dropdown-trigger', className)} style={style}>
        <SelectPrimitive.Value placeholder={placeholder}>{current ? current.label : value || undefined}</SelectPrimitive.Value>
        <SelectPrimitive.Icon className="dropdown-trigger-icon"><ChevronDown size={15} aria-hidden="true" /></SelectPrimitive.Icon>
      </SelectPrimitive.Trigger>
      <SelectPrimitive.Portal>
        <SelectPrimitive.Content className="dropdown-content dropdown-select-content" position="popper" sideOffset={6} collisionPadding={8}>
          <SelectPrimitive.Viewport className="dropdown-viewport">
            {options.map(option => (
              <SelectPrimitive.Item key={option.value} value={option.value} disabled={option.disabled} className="dropdown-item dropdown-select-item">
                <SelectPrimitive.ItemText>{option.label}</SelectPrimitive.ItemText>
                <SelectPrimitive.ItemIndicator className="dropdown-item-indicator"><Check size={14} /></SelectPrimitive.ItemIndicator>
              </SelectPrimitive.Item>
            ))}
          </SelectPrimitive.Viewport>
        </SelectPrimitive.Content>
      </SelectPrimitive.Portal>
    </SelectPrimitive.Root>
  )
}
