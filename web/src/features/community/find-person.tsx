import { useDebouncedCallback } from '@tanstack/react-pacer'
import { Search } from 'lucide-react'
import { useState } from 'react'
import { InputBase } from '@/components/base/input/input'

/** Finds people on a leaderboard by name. Tells of a search once the typing
 * pauses, since every one asks the server. */
export function FindPerson({ value, onChange }: { value: string; onChange: (q: string) => void }) {
  const [typed, setTyped] = useState(value)
  // The address lost its search in another way, such as the Leaderboard link.
  const [known, setKnown] = useState(value)
  if (value !== known) {
    setKnown(value)
    if (!value) setTyped('')
  }
  const tell = useDebouncedCallback((q: string) => onChange(q), { wait: 300 })
  return (
    <InputBase
      type="search"
      aria-label="Find someone on the leaderboard"
      placeholder="Find someone…"
      leadingIcon={Search}
      maxLength={60}
      value={typed}
      onChange={(e) => {
        const v = e.currentTarget.value
        setTyped(v)
        tell(v.trim())
      }}
      fieldClassName="mb-4"
    />
  )
}
