import { useDebouncedValue } from '@tanstack/react-pacer'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useState } from 'react'
import { InputBase } from '@/components/base/input/input'
import { RowsSkeleton } from '../components/loading'
import { Masthead } from '../components/masthead'
import { LoadError } from '../components/ui/feedback'
import { GroupLinks } from '../features/groups/group-links'
import { GroupsWelcome } from '../features/groups/groups-welcome'
import { NewGroup } from '../features/groups/new-group'
import { groupsQuery } from '../lib/queries'

export const Route = createFileRoute('/_open/groups/')({
  validateSearch: (s: Record<string, unknown>): { q?: string } => ({
    q: typeof s.q === 'string' && s.q ? s.q : undefined,
  }),
  component: GroupsPage,
})

function GroupsPage() {
  return Route.useRouteContext().org ? <Groups /> : <GroupsWelcome />
}

function Groups() {
  const { q: search = '' } = Route.useSearch()
  const navigate = Route.useNavigate()
  const [typed, setTyped] = useState(search)
  // The address lost its search in another way, such as the Groups link.
  const [known, setKnown] = useState(search)
  if (search !== known) {
    setKnown(search)
    if (!search) setTyped('')
  }
  const [term] = useDebouncedValue(typed.trim(), { wait: 250 })
  const q = useQuery(groupsQuery(term))
  const mine = q.data?.mine ?? []
  // Yours are listed above already.
  const others = (q.data?.public ?? []).filter((g) => !mine.some((m) => m.slug === g.slug))

  return (
    <div className="page">
      <Masthead crumbs={[{ label: 'Groups' }]} title="Groups">
        Compare coding time with friends, classmates or a community. Members see each other’s name, picture, country,
        coding time and top languages, never projects.
      </Masthead>
      <NewGroup />

      {q.isError ? (
        <LoadError what="the groups" error={q.error} onRetry={q.refetch} />
      ) : !q.data ? (
        <RowsSkeleton rows={4} label="Loading groups" />
      ) : (
        <>
          <h2 className="pane-title">
            <span>Your groups</span>
            <span className="num">{mine.length}</span>
          </h2>
          {mine.length === 0 ? (
            <p className="empty-note">You’re in no groups yet. Create one above, or join a public one below.</p>
          ) : (
            <GroupLinks groups={mine} label="Your groups" />
          )}
          <h2 className="pane-title mt-12">
            <span>Public groups</span>
          </h2>
          <InputBase
            type="search"
            aria-label="Search public groups"
            placeholder="Find a group…"
            value={typed}
            onChange={(e) => {
              const v = e.currentTarget.value
              setTyped(v)
              navigate({ search: { q: v.trim() || undefined }, replace: true, resetScroll: false })
            }}
          />
          {others.length === 0 ? (
            <p className="empty-note">
              {term ? `No other public group matches “${term}”.` : 'No other public groups yet.'}
            </p>
          ) : (
            <GroupLinks groups={others} label="Public groups" />
          )}
        </>
      )}
    </div>
  )
}
