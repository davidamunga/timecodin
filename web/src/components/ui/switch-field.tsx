import type { ReactNode } from 'react'
import { Switch } from '@/components/base/switch/switch'

/** A switch named by the setting it belongs to, with its state in words. */
export function SwitchField({
  label,
  checked,
  disabled,
  onChange,
  children,
}: {
  label: string
  checked: boolean
  disabled?: boolean
  onChange: (on: boolean) => void
  children: ReactNode
}) {
  return (
    <Switch
      aria-label={label}
      className="min-h-9 justify-self-start"
      isSelected={checked}
      isDisabled={disabled}
      onChange={onChange}
    >
      {children}
    </Switch>
  )
}
