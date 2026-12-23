import { Eye, EyeOff } from 'lucide-react'
import { type ReactNode, useId, useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { Checkbox } from '@/components/base/checkbox/checkbox'
import { HintText, hintTextClassName } from '@/components/base/input/hint-text'
import { TextField as BaseTextField, InputBase, type InputBaseProps } from '@/components/base/input/input'
import { Label } from '@/components/base/input/label'
import { Select, SelectItem } from '@/components/base/select/select'

type Shared = {
  label: ReactNode
  value: string
  onChange: (value: string) => void
  error?: ReactNode
  hint?: ReactNode
}

/** A labelled text box whose error or hint is read out with it. */
export function TextField({
  label,
  value,
  onChange,
  error,
  hint,
  disabled,
  ...input
}: Shared & Omit<InputBaseProps, 'value' | 'onChange'>) {
  return (
    // "aria" leaves the server and our own checks to say what is wrong; the
    // default would stop the form from being sent again.
    <BaseTextField
      value={value}
      onChange={onChange}
      isDisabled={disabled}
      isInvalid={!!error}
      validationBehavior="aria"
      className="grow basis-52"
    >
      <Label>{label}</Label>
      {/* A name or code that isn't words: a phone must not capitalize or correct it. */}
      <InputBase {...(input.spellCheck === false && { autoCapitalize: 'none', autoCorrect: 'off' })} {...input} />
      {error ? (
        <HintText isInvalid role="alert">
          {error}
        </HintText>
      ) : (
        hint && <HintText>{hint}</HintText>
      )}
    </BaseTextField>
  )
}

/** A password or key, hidden until the person asks to see it. */
export function SecretField({
  autoComplete = 'current-password',
  ...field
}: Shared & { autoComplete?: string; autoFocus?: boolean }) {
  const [shown, setShown] = useState(false)
  return (
    <TextField
      {...field}
      type={shown ? 'text' : 'password'}
      autoComplete={autoComplete}
      trailingAddon={
        <Button
          variant="ghost"
          size="xs"
          iconOnly
          leadingIcon={shown ? EyeOff : Eye}
          aria-label={shown ? 'Hide password' : 'Show password'}
          className="-my-1"
          onClick={() => setShown(!shown)}
        />
      }
    />
  )
}

export function SelectField<T extends string>({
  label,
  value,
  onChange,
  error,
  options,
}: {
  label: ReactNode
  value: T
  onChange: (value: T) => void
  error?: ReactNode
  options: { value: T; label: string; icon?: ReactNode }[]
}) {
  const id = useId()
  return (
    <div className="grid content-start gap-1">
      <Select
        label={label}
        value={value}
        onChange={(key) => onChange(key as T)}
        isInvalid={!!error}
        aria-describedby={error ? id : undefined}
        className="min-w-36"
        // Filled like the text boxes it sits beside.
        triggerClassName="h-9 border-transparent bg-background-tertiary-default shadow-none hover:bg-background-tertiary-hover"
      >
        {options.map((o) => (
          <SelectItem key={o.value} id={o.value} textValue={o.label}>
            <span className="min-w-0 truncate">
              {o.icon}
              {o.label}
            </span>
          </SelectItem>
        ))}
      </Select>
      {error && (
        <span id={id} role="alert" className={hintTextClassName(true)}>
          {error}
        </span>
      )}
    </div>
  )
}

export function CheckField({
  checked,
  disabled,
  onChange,
  children,
}: {
  checked: boolean
  disabled?: boolean
  onChange: (on: boolean) => void
  children: ReactNode
}) {
  return (
    <Checkbox isSelected={checked} isDisabled={disabled} onChange={onChange}>
      {children}
    </Checkbox>
  )
}
