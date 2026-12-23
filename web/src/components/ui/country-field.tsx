import { useQuery } from '@tanstack/react-query'
import { Globe } from 'lucide-react'
import type { ReactNode } from 'react'
import { ComboBox, ComboBoxItem } from '@/components/base/combobox/combobox'
import { countries, countryMatches, countryName } from '../../lib/countries'
import { meQuery, profileQuery } from '../../lib/queries'
import { Flag } from '../country'

const NONE = 'none'
const byLabel = new Map(countries.map((c) => [c.label, c.value]))

/** The picked country's flag, in the place of the field's icon. The same
 * component each time, so that typing doesn't mount it anew. */
const flagIcons = new Map<string, () => ReactNode>()
function flagIcon(code: string) {
  const icon = flagIcons.get(code) ?? (() => <Flag code={code} />)
  flagIcons.set(code, icon)
  return icon
}

type Props = {
  label: ReactNode
  /** A country's code, or nothing. */
  value?: string
  onChange: (code: string | undefined) => void
  /** What picking no country is called: “Everywhere”, or “Rather not say”. */
  none: string
}

/** Every country, found by typing. The person's own comes first. */
export function CountryField({ label, value, onChange, none }: Props) {
  const { data: me } = useQuery(meQuery)
  const { data: profile } = useQuery({ ...profileQuery, enabled: !!me })
  const own = profile?.country
  const items = [
    { value: NONE, label: none },
    ...(own ? [{ value: own, label: countryName(own) }] : []),
    ...countries.filter((c) => c.value !== own),
  ]
  return (
    <ComboBox
      label={label}
      value={value || NONE}
      // Clearing the box to type isn't a choice: leaving it brings back what was picked.
      onChange={(key) => key !== null && onChange(key === NONE ? undefined : String(key))}
      defaultItems={items}
      menuTrigger="focus"
      onFocus={(e) => e.target.select()}
      defaultFilter={(text, typed) => {
        const code = byLabel.get(text)
        return code ? countryMatches(code, typed) : text.toLowerCase().includes(typed.trim().toLowerCase())
      }}
      leadingIcon={value ? flagIcon(value) : Globe}
      emptyMessage="No country by that name"
      className="country-field [&_input]:text-ellipsis"
    >
      {(c) => (
        <ComboBoxItem id={c.value} textValue={c.label}>
          {c.value === NONE ? <Globe className="size-4 text-text-secondary" aria-hidden /> : <Flag code={c.value} />}
          <span className="truncate">{c.label}</span>
        </ComboBoxItem>
      )}
    </ComboBox>
  )
}
