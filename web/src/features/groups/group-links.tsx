import { Link } from '@tanstack/react-router'
import { Chip } from '@/components/base/badges/chip'
import type { Group } from '../../lib/api'
import { plural } from '../../lib/format'

/** Groups, each a link to its page. */
export function GroupLinks({ org, groups, label }: { org: string; groups: Group[]; label: string }) {
  return (
    <ul className="rise-in" aria-label={label}>
      {groups.map((g) => (
        <li key={g.slug}>
          <Link to="/o/$org/groups/$group" params={{ org, group: g.slug }} className="row pick">
            <span className="min-w-0">
              <span className="row-title">
                <bdi>{g.name}</bdi>
                {g.private && (
                  <Chip variant="caption" color="neutral">
                    Private
                  </Chip>
                )}
              </span>
              {g.description && <span className="row-sub">{g.description}</span>}
            </span>
            <span className="muted small num">{plural(g.member_count, 'member')}</span>
          </Link>
        </li>
      ))}
    </ul>
  )
}
