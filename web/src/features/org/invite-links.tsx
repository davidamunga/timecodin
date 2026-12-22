import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { InputBase } from '@/components/base/input/input'
import { SectionHead } from '../../components/masthead'
import { CopyButton } from '../../components/ui/copy-button'
import { Entry, EntryList } from '../../components/ui/entry-list'
import { FormError, LoadError } from '../../components/ui/feedback'
import { CheckField } from '../../components/ui/fields'
import { Segmented } from '../../components/ui/segmented'
import { useAction } from '../../hooks/use-action'
import { api, type Role } from '../../lib/api'
import { at } from '../../lib/format'
import { configQuery, invitesQuery } from '../../lib/queries'

type Made = { link: string } | { sentTo: string }

/** Links that let people join without an admin knowing their username. */
export function InviteLinks({ slug, viewerRole }: { slug: string; viewerRole: Role }) {
  const [role, setRole] = useState<Role>('member')
  const [single, setSingle] = useState(false)
  const [made, setMade] = useState<Made | null>(null)
  const { data: config } = useQuery(configQuery)
  const create = useAction(() => api.createInvite(slug, { role, days: 7, max_uses: single ? 1 : 0 }), {
    onSuccess: (r) => setMade({ link: `${window.location.origin}/join/${r.token}` }),
    refresh: [invitesQuery(slug).queryKey],
  })

  return (
    <section className="invites">
      <SectionHead title="Invite link" aside={<span className="muted small">lasts 7 days</span>} />
      <div className="invite-make">
        {viewerRole === 'owner' && (
          <Segmented
            label="Role for people who join"
            value={role}
            onChange={setRole}
            options={[
              { value: 'member', label: 'Member' },
              { value: 'admin', label: 'Admin' },
            ]}
          />
        )}
        <CheckField checked={single} onChange={setSingle}>
          One person only
        </CheckField>
        <Button variant="secondary" disabled={create.busy} onClick={() => create.run()}>
          Make link
        </Button>
      </div>
      <FormError>{create.error}</FormError>
      {config?.email && <EmailInvite slug={slug} role={role} onSent={(sentTo) => setMade({ sentTo })} />}
      {made && <NewInvite made={made} />}
      <ActiveInvites slug={slug} />
    </section>
  )
}

function EmailInvite({ slug, role, onSent }: { slug: string; role: Role; onSent: (to: string) => void }) {
  const [to, setTo] = useState('')
  const send = useAction((email: string) => api.createInvite(slug, { role, days: 7, max_uses: 1, email }), {
    onSuccess: (_, email) => {
      onSent(email)
      setTo('')
    },
    refresh: [invitesQuery(slug).queryKey],
  })
  return (
    <form
      className="invite-make"
      onSubmit={(e) => {
        e.preventDefault()
        send.run(to.trim())
      }}
    >
      <InputBase
        type="email"
        aria-label="Email to send an invite to"
        placeholder="Or email it: name@example.com"
        value={to}
        onChange={(e) => setTo(e.currentTarget.value)}
        fieldClassName="w-auto grow basis-56"
      />
      <Button type="submit" variant="secondary" disabled={send.busy || !to.includes('@')}>
        {send.busy ? 'Sending…' : 'Send invite'}
      </Button>
      <FormError>{send.error}</FormError>
    </form>
  )
}

function NewInvite({ made }: { made: Made }) {
  if ('sentTo' in made)
    return (
      <p className="role-note" role="status">
        Sent to <b>{made.sentTo}</b>. The link in it works once, for 7 days.
      </p>
    )
  return (
    <>
      <div className="invite-link">
        <code>{made.link}</code>
        <CopyButton key={made.link} text={made.link} />
      </div>
      <p className="role-note">Send it to the people you want. It is shown only now; make another if you lose it.</p>
    </>
  )
}

function ActiveInvites({ slug }: { slug: string }) {
  const q = useQuery(invitesQuery(slug))
  const revoke = useAction((id: number) => api.deleteInvite(slug, id), { refresh: [invitesQuery(slug).queryKey] })
  if (q.isError) return <LoadError what="the invite links" error={q.error} onRetry={q.refetch} />
  if (!q.data?.length) return null
  return (
    <>
      <EntryList label="Active invite links">
        {q.data.map((inv) => (
          <Entry
            key={inv.id}
            title={`${inv.role === 'admin' ? 'Admin' : 'Member'} link by ${inv.created_by || 'someone'}`}
            detail={`${inv.max_uses ? `${inv.uses} of ${inv.max_uses} used` : `${inv.uses} joined`} · until ${at.monthDay(inv.expires_at)}`}
          >
            <Button variant="ghost" disabled={revoke.busy} onClick={() => revoke.run(inv.id)}>
              Revoke
            </Button>
          </Entry>
        ))}
      </EntryList>
      <FormError>{revoke.error}</FormError>
    </>
  )
}
