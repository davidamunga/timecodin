import { Search } from 'lucide-react'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { InputBase } from '@/components/base/input/input'
import { SectionHead } from '../../components/masthead'
import { type Segment, Segmented } from '../../components/ui/segmented'
import type { AdminUser, AdminView } from '../../lib/api'
import { UserRow } from './user-row'

const PAGE = 50

type Which = 'all' | 'admins' | 'suspended'
const WHICH: Record<Which, (u: AdminUser) => boolean> = {
  all: () => true,
  admins: (u) => u.admin,
  suspended: (u) => u.suspended,
}

export function Accounts({
  view: v,
  search,
  onSearch,
}: {
  view: AdminView
  search: string
  onSearch: (q: string) => void
}) {
  const [which, setWhich] = useState<Which>('all')
  const [shown, setShown] = useState(PAGE)
  const suspended = v.users.filter(WHICH.suspended).length
  const options: Segment<Which>[] = [
    { value: 'all', label: 'All' },
    { value: 'admins', label: 'Admins' },
    { value: 'suspended', label: suspended ? `Suspended (${suspended})` : 'Suspended' },
  ]
  const term = search.trim().toLowerCase()
  const found = v.users.filter((u) => WHICH[which](u) && u.username.includes(term))
  return (
    <section className="section">
      <SectionHead
        title="Accounts"
        aside={
          <span className="muted small">
            {v.admins_flag ? 'Admins set with -admin' : 'The first account is the admin'}
          </span>
        }
      />
      <div className="admin-find">
        <InputBase
          type="search"
          aria-label="Find an account"
          placeholder="Find an account…"
          leadingIcon={Search}
          maxLength={60}
          value={search}
          onChange={(e) => {
            setShown(PAGE)
            onSearch(e.currentTarget.value)
          }}
        />
        <Segmented
          label="Show"
          value={which}
          options={options}
          onChange={(next) => {
            setShown(PAGE)
            setWhich(next)
          }}
        />
      </div>
      <p className="sr-only" role="status">
        {found.length === 1 ? '1 account' : `${found.length} accounts`}
      </p>
      {found.length === 0 ? (
        <p className="empty-note">
          {term ? 'No account has that in its name.' : which === 'suspended' ? 'Nobody is suspended.' : 'No accounts.'}
        </p>
      ) : (
        <ul className="admin-users">
          {found.slice(0, shown).map((u) => (
            <UserRow key={u.id} user={u} />
          ))}
        </ul>
      )}
      {found.length > shown && (
        <Button variant="secondary" className="mt-4" onClick={() => setShown(shown + PAGE)}>
          Show more
        </Button>
      )}
    </section>
  )
}
