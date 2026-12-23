import { useDebouncedValue } from '@tanstack/react-pacer'
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useId, useMemo, useState } from 'react'
import { Chip } from '@/components/base/badges/chip'
import { Button } from '@/components/base/buttons/button'
import { InputBase } from '@/components/base/input/input'
import { Select, SelectItem } from '@/components/base/select/select'
import { RowsSkeleton } from '../../components/loading'
import { PersonAvatar } from '../../components/person-avatar'
import { FormError, LoadError } from '../../components/ui/feedback'
import { VirtualList } from '../../components/ui/virtual-list'
import { useAction } from '../../hooks/use-action'
import { api, type Member, type OrgListItem, type Role } from '../../lib/api'
import { ask } from '../../lib/ask'
import { at } from '../../lib/format'
import { membersQuery, meQuery, orgsQuery } from '../../lib/queries'

/** Everyone in the organization, with what the viewer may change. */
export function Roster({ org }: { org: OrgListItem }) {
  const titleId = useId()
  const navigate = useNavigate()
  const me = useQuery(meQuery).data?.username
  const q = useQuery(membersQuery(org.slug))
  const [search, setSearch] = useState('')
  const [term] = useDebouncedValue(search, { wait: 150 })
  const list = useMemo(() => {
    const t = term.trim().toLowerCase()
    return (q.data ?? []).filter((m) => m.username.includes(t))
  }, [q.data, term])

  const refresh = [membersQuery(org.slug).queryKey, orgsQuery.queryKey]
  const setRole = useAction((v: { username: string; role: Role }) => api.setMemberRole(org.slug, v.username, v.role), {
    refresh,
  })
  const remove = useAction((username: string) => api.removeMember(org.slug, username), {
    // Leave first: after that this page has no organization to draw.
    onSuccess: (_, username) => (username === me ? navigate({ to: '/' }) : undefined),
    refresh,
  })
  const askRemove = async (username: string) => {
    const leaving = username === me
    const sure = await ask({
      title: leaving ? `Leave ${org.name}?` : `Remove ${username} from ${org.name}?`,
      yes: leaving ? 'Leave' : 'Remove',
      danger: true,
    })
    if (sure) remove.run(username)
  }

  return (
    <section aria-labelledby={titleId}>
      <h2 id={titleId} className="pane-title">
        <span>Roster</span>
        <span className="num">{list.length}</span>
      </h2>
      <FormError>{setRole.error ?? remove.error}</FormError>
      {(q.data?.length ?? 0) > 8 && (
        <InputBase
          type="search"
          aria-label="Filter members"
          placeholder="Find someone…"
          value={search}
          onChange={(e) => setSearch(e.currentTarget.value)}
        />
      )}
      {q.isPending ? (
        <RowsSkeleton rows={4} label="Loading members" />
      ) : q.isError ? (
        <LoadError what="the members" error={q.error} onRetry={q.refetch} />
      ) : list.length === 0 ? (
        <p className="empty-note">Nobody here by that name.</p>
      ) : (
        <VirtualList items={list} rowHeight={64} getKey={(m) => m.username} label="Members">
          {(m) => (
            <MemberLine
              m={m}
              self={m.username === me}
              viewerRole={org.role}
              busy={setRole.busy || remove.busy}
              onRole={(role) => setRole.run({ username: m.username, role })}
              onRemove={() => askRemove(m.username)}
            />
          )}
        </VirtualList>
      )}
    </section>
  )
}

function MemberLine({
  m,
  self,
  viewerRole,
  busy,
  onRole,
  onRemove,
}: {
  m: Member
  self: boolean
  viewerRole: Role
  busy: boolean
  onRole: (r: Role) => void
  onRemove: () => void
}) {
  const canEdit = viewerRole !== 'member' && !(m.role === 'owner' && viewerRole !== 'owner')
  return (
    <div className="row h-full">
      <span className="person">
        <PersonAvatar username={m.username} version={m.avatar} />
        <span>
          <span className="row-title">
            {m.username}
            {self && <span className="muted small">(you)</span>}
          </span>
          <span className="row-sub">Joined {at.monthYear(m.joined_at)}</span>
        </span>
      </span>
      <span className="row-actions">
        {canEdit ? (
          <Select
            size="sm"
            aria-label={`Role for ${m.username}`}
            value={m.role}
            isDisabled={busy}
            onChange={(key) => onRole(key as Role)}
          >
            <SelectItem id="member">Member</SelectItem>
            {(viewerRole === 'owner' || m.role === 'admin') && <SelectItem id="admin">Admin</SelectItem>}
            {viewerRole === 'owner' && <SelectItem id="owner">Owner</SelectItem>}
          </Select>
        ) : (
          <Chip variant="caption" color={m.role === 'owner' ? 'blue' : 'neutral'} className="capitalize">
            {m.role}
          </Chip>
        )}
        {(self || canEdit) && (
          <Button
            variant="ghost"
            size="small"
            aria-label={self ? undefined : `Remove ${m.username}`}
            onClick={onRemove}
            disabled={busy}
          >
            {self ? 'Leave' : 'Remove'}
          </Button>
        )}
      </span>
    </div>
  )
}
