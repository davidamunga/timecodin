import { useState } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query'
import { useForm } from '@tanstack/react-form'
import { useAsyncDebouncedCallback } from '@tanstack/react-pacer'
import { createStore, useSelector } from '@tanstack/react-store'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/react/segmented-control'
import { Masthead, SectionHead } from '../components/Masthead'
import { api, ApiError, type AuditEntry, type OrgListItem, type OrgSettings } from '../lib/api'
import { dropOrgCollections } from '../lib/collections'
import { setTheme, ui, type ThemePref } from '../lib/store'
import { useOrg } from './o.$org'

export const Route = createFileRoute('/o/$org/settings')({ component: Settings })

function Settings() {
  const org = useOrg()
  const isAdmin = org.role !== 'member'

  return (
    <div className="page">
      <Masthead crumbs={[{ label: org.name, to: '/o/$org', params: { org: org.slug } }, { label: 'Settings' }]} title="Settings">
        {org.personal
          ? 'Your personal workspace. Create an organization to share time with others.'
          : isAdmin
            ? `How ${org.name} counts and shares time.`
            : `How ${org.name} counts and shares time. Only admins can change these.`}
      </Masthead>

      <section>
        <SectionHead title="Identity" />
        <Identity org={org} disabled={!isAdmin} />
      </section>

      <section className="section">
        <SectionHead title="Counting time" aside={<SaveState />} />
        <Counting org={org} disabled={!isAdmin} />
      </section>

      {!org.personal && (
        <section className="section">
          <SectionHead title="You in this organization" />
          <Visibility slug={org.slug} />
        </section>
      )}

      <section className="section">
        <SectionHead title="Appearance" />
        <Appearance />
      </section>

      {isAdmin && !org.personal && (
        <section className="section">
          <SectionHead title="Activity" />
          <AuditLog org={org.slug} />
        </section>
      )}

      {org.role === 'owner' && !org.personal && <DeleteOrg org={org} />}
    </div>
  )
}

/** Write a changed org into the cached org list, so the rail updates at once. */
function useOrgCache() {
  const qc = useQueryClient()
  return (next: Partial<OrgListItem> & { slug: string }, previousSlug: string) =>
    qc.setQueryData<OrgListItem[]>(['orgs'], (list) => list?.map((o) => (o.slug === previousSlug ? { ...o, ...next } : o)))
}

function Identity({ org, disabled }: { org: OrgListItem; disabled: boolean }) {
  const write = useOrgCache()
  const [serverError, setServerError] = useState<string | null>(null)
  const form = useForm({
    defaultValues: { name: org.name },
    onSubmit: async ({ value }) => {
      setServerError(null)
      try {
        const r = await api.updateOrg(org.slug, { name: value.name.trim() })
        write({ name: r.org.name, slug: r.org.slug }, org.slug)
      } catch (err) {
        return setServerError(err instanceof ApiError ? err.message : 'Could not save')
      }
    },
  })
  return (
    <form
      className="setting"
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
    >
      <div>
        <h3>Name</h3>
        <p>
          Shown in the switcher and on the leaderboard. The address <code>/o/{org.slug}</code> stays the same.
        </p>
      </div>
      <div className="setting-control">
        <form.Field
          name="name"
          validators={{ onChange: ({ value }) => (!value.trim() ? 'A name is required' : value.length > 80 ? 'Too long' : undefined) }}
        >
          {(field) => (
            <Field invalid={field.state.meta.errors.length > 0 || undefined} disabled={disabled}>
              <FieldLabel>Organization name</FieldLabel>
              <Input value={field.state.value} onChange={(e) => field.handleChange(e.currentTarget.value)} onBlur={field.handleBlur} />
              {field.state.meta.errors[0] && <span className="field-error">{field.state.meta.errors[0]}</span>}
            </Field>
          )}
        </form.Field>
        {!disabled && (
          <form.Subscribe selector={(s) => [s.isDirty, s.canSubmit, s.isSubmitting, serverError] as const}>
            {([dirty, ok, busy, err]) => (
              <div style={{ display: 'flex', gap: '1rem', alignItems: 'center' }}>
                <button type="submit" className="btn" disabled={!dirty || !ok || busy}>
                  {busy ? 'Saving…' : 'Rename'}
                </button>
                {err && <span className="field-error">{String(err)}</span>}
              </div>
            )}
          </form.Subscribe>
        )}
      </div>
    </form>
  )
}

// One save indicator for the autosaving section, shared through a store.
type Save = 'idle' | 'saving' | 'saved' | 'error'
const saveStore = createStore<Save>('idle')
const setSave = (v: Save) => saveStore.setState(() => v)
function SaveState() {
  const v = useSelector(saveStore)
  return (
    <span className={v === 'error' ? 'field-error' : 'saved'} aria-live="polite">
      {v === 'saving' ? 'Saving…' : v === 'saved' ? 'Saved' : v === 'error' ? 'Not saved' : ''}
    </span>
  )
}

/** These settings save themselves: edits are debounced and sent once the
 * user pauses, so dragging a number does not fire a request per step. */
function Counting({ org, disabled }: { org: OrgListItem; disabled: boolean }) {
  const write = useOrgCache()
  const qc = useQueryClient()
  const [s, setS] = useState<OrgSettings>(org.settings)

  const persist = useAsyncDebouncedCallback(
    async (next: OrgSettings) => {
      setSave('saving')
      try {
        const r = await api.updateOrg(org.slug, { settings: next })
        write({ settings: r.org.settings, slug: org.slug }, org.slug)
        qc.invalidateQueries({ queryKey: ['summaries', org.slug] })
        setSave('saved')
      } catch {
        setSave('error')
      }
    },
    { wait: 600 },
  )

  function change(patch: Partial<OrgSettings>) {
    const next = { ...s, ...patch }
    setS(next)
    if (next.timeout_minutes >= 1 && next.timeout_minutes <= 120) persist(next)
  }

  const badTimeout = !(s.timeout_minutes >= 1 && s.timeout_minutes <= 120)

  // Saved at once, not debounced: it can be refused, and may ask to confirm.
  const [twoStepError, setTwoStepError] = useState<string | null>(null)
  async function setTwoStep(on: boolean) {
    setTwoStepError(null)
    const next = { ...s, admins_need_2fa: on }
    setS(next)
    try {
      const r = await api.updateOrg(org.slug, { settings: next })
      write({ settings: r.org.settings, slug: org.slug }, org.slug)
    } catch (err) {
      setS({ ...next, admins_need_2fa: !on })
      setTwoStepError(err instanceof Error ? err.message : 'Could not save')
    }
  }

  return (
    <>
      <div className="setting">
        <div>
          <h3>Idle cut-off</h3>
          <p>
            A gap between heartbeats longer than this counts as a break. WakaTime uses 15 minutes.
          </p>
        </div>
        <div className="setting-control">
          <Field invalid={badTimeout || undefined} disabled={disabled}>
            <FieldLabel>Minutes</FieldLabel>
            <Input
              type="number"
              min={1}
              max={120}
              inputMode="numeric"
              style={{ maxWidth: '8rem' }}
              value={Number.isNaN(s.timeout_minutes) ? '' : String(s.timeout_minutes)}
              onChange={(e) => change({ timeout_minutes: e.currentTarget.valueAsNumber })}
            />
            {badTimeout && <span className="field-error">Between 1 and 120 minutes.</span>}
          </Field>
        </div>
      </div>
      <div className="setting">
        <div>
          <h3>Hide file names</h3>
          <p>Keep file paths out of anything this organization stores or shows. Project and language still count.</p>
        </div>
        <div className="setting-control">
          <label className="switch-line">
            <Switch checked={s.hide_file_names} disabled={disabled} onCheckedChange={(v) => change({ hide_file_names: v })}>
              <SwitchThumb />
            </Switch>
            {s.hide_file_names ? 'Hidden' : 'Shown'}
          </label>
        </div>
      </div>
      {!org.personal && (
        <div className="setting">
          <div>
            <h3>Who sees the leaderboard</h3>
            <p>Everyone can see their own time. This decides whether members also see each other’s totals.</p>
          </div>
          <div className="setting-control">
            <SegmentedControl
              aria-label="Who sees member totals"
              className="segmented"
              value={s.member_stats}
              disabled={disabled}
              onValueChange={(v) => v && change({ member_stats: v as OrgSettings['member_stats'] })}
            >
              <SegmentedControlIndicator />
              <SegmentedControlItem value="everyone">Everyone</SegmentedControlItem>
              <SegmentedControlItem value="admins">Admins only</SegmentedControlItem>
            </SegmentedControl>
          </div>
        </div>
      )}
      {!org.personal && (
        <div className="setting">
          <div>
            <h3>Admins sign in with two steps</h3>
            <p>
              Admins and owners can’t change members, teams or settings until they turn on two-step sign-in or add a
              passkey. Members aren’t affected.
            </p>
          </div>
          <div className="setting-control" style={{ display: 'grid', gap: '0.5rem' }}>
            <label className="switch-line">
              <Switch checked={!!s.admins_need_2fa} disabled={disabled} onCheckedChange={setTwoStep}>
                <SwitchThumb />
              </Switch>
              {s.admins_need_2fa ? 'Required' : 'Not required'}
            </label>
            {twoStepError && (
              <span role="alert" className="field-error">
                {twoStepError}
              </span>
            )}
          </div>
        </div>
      )}
    </>
  )
}

/** Each member's own choice, whatever their role. */
function Visibility({ slug }: { slug: string }) {
  const qc = useQueryClient()
  const key = ['membership', slug]
  const q = useQuery({ queryKey: key, queryFn: () => api.membership(slug) })
  const on = q.data?.on_leaderboard ?? true
  const [error, setError] = useState<string | null>(null)
  return (
    <div className="setting">
      <div>
        <h3>Show me on the leaderboard</h3>
        <p>When off, other people don’t see your name or time in the standings. Your time still counts toward the organization’s total.</p>
      </div>
      <div className="setting-control">
        <label className="switch-line">
          <Switch
            checked={on}
            disabled={q.isPending}
            onCheckedChange={async (v) => {
              setError(null)
              qc.setQueryData(key, { ...q.data, on_leaderboard: v })
              try {
                qc.setQueryData(key, await api.setMembership(slug, v))
                qc.invalidateQueries({ queryKey: ['summaries', slug] })
              } catch (err) {
                qc.setQueryData(key, { ...q.data, on_leaderboard: !v })
                setError(err instanceof ApiError ? err.message : 'Something went wrong')
              }
            }}
          >
            <SwitchThumb />
          </Switch>
          {on ? 'Shown' : 'Hidden'}
        </label>
        {error && <span className="field-error">{error}</span>}
      </div>
    </div>
  )
}

function Appearance() {
  const theme = useSelector(ui, (s) => s.theme)
  return (
    <div className="setting">
      <div>
        <h3>Theme</h3>
        <p>Light, dark, or follow the system. Saved on this device.</p>
      </div>
      <div className="setting-control">
        <SegmentedControl aria-label="Theme" className="segmented" value={theme} onValueChange={(v) => v && setTheme(v as ThemePref)}>
          <SegmentedControlIndicator />
          <SegmentedControlItem value="system">Auto</SegmentedControlItem>
          <SegmentedControlItem value="light">Light</SegmentedControlItem>
          <SegmentedControlItem value="dark">Dark</SegmentedControlItem>
        </SegmentedControl>
      </div>
    </div>
  )
}

function DeleteOrg({ org }: { org: OrgListItem }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [serverError, setServerError] = useState<string | null>(null)
  const form = useForm({
    defaultValues: { confirm: '' },
    onSubmit: async () => {
      setServerError(null)
      try {
        await api.deleteOrg(org.slug)
      } catch (err) {
        return setServerError((err as Error).message)
      }
      dropOrgCollections(org.slug)
      await qc.invalidateQueries({ queryKey: ['orgs'] })
      navigate({ to: '/' })
    },
  })
  return (
    <form
      className="danger-zone"
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
    >
      <h3>Delete {org.name}</h3>
      <p className="small">
        Removes the organization, its teams and folders. Members keep their own time in their personal workspaces. This cannot be undone.
      </p>
      <form.Field name="confirm">
        {(field) => (
          <Field>
            <FieldLabel>
              Type <code>{org.slug}</code> to confirm
            </FieldLabel>
            <Input autoComplete="off" value={field.state.value} onChange={(e) => field.handleChange(e.currentTarget.value)} style={{ maxWidth: '20rem' }} />
          </Field>
        )}
      </form.Field>
      <form.Subscribe selector={(s) => [s.values.confirm === org.slug, s.isSubmitting, serverError] as const}>
        {([match, busy, err]) => (
          <div style={{ display: 'flex', gap: '1rem', alignItems: 'center' }}>
            <button type="submit" className="btn btn-danger" disabled={!match || busy}>
              Delete organization
            </button>
            {err && <span className="field-error">{String(err)}</span>}
          </div>
        )}
      </form.Subscribe>
    </form>
  )
}

const VERBS: Record<string, string> = {
  'member.add': 'added',
  'member.ask': 'invited',
  'member.unask': 'took back the invitation to',
  'member.join': 'joined',
  'member.leave': 'left',
  'member.remove': 'removed',
  'member.role': 'changed the role of',
  'org.rename': 'renamed the organization',
  'org.settings': 'changed settings',
  'invite.create': 'made an invite link',
  'invite.revoke': 'revoked an invite link',
  'team.create': 'made the team',
  'team.delete': 'deleted the team',
}

function auditLine(e: AuditEntry) {
  const verb = VERBS[e.action] ?? e.action
  const detail =
    e.action === 'member.add' || e.action === 'member.ask' || e.action === 'member.join'
      ? `as ${e.detail}`
      : e.action === 'member.remove' || e.action === 'member.leave'
        ? ''
        : e.detail
  return { verb, detail }
}

/** Who changed what: roles, removals, invites and settings. */
function AuditLog({ org }: { org: string }) {
  const q = useInfiniteQuery({
    queryKey: ['audit', org],
    queryFn: ({ pageParam }) => api.audit(org, pageParam),
    initialPageParam: 0,
    getNextPageParam: (last) => (last.more ? last.data[last.data.length - 1]?.id : undefined),
  })
  const entries = q.data?.pages.flatMap((p) => p.data) ?? []
  if (q.isPending) return null
  if (entries.length === 0) return <p className="muted small">Role changes, removals, invites and settings changes will show up here.</p>
  return (
    <>
      <ol className="audit-log">
        {entries.map((e) => {
          const { verb, detail } = auditLine(e)
          const at = new Date(e.created_at * 1000)
          return (
            <li key={e.id}>
              <time dateTime={at.toISOString()} title={at.toLocaleString()}>
                {at.toLocaleDateString(undefined, { day: 'numeric', month: 'short' })}
              </time>
              <span>
                <b>{e.actor}</b> {verb}
                {e.target && (
                  <>
                    {' '}
                    <b>{e.target}</b>
                  </>
                )}
                {detail && <span className="muted">{` · ${detail}`}</span>}
              </span>
            </li>
          )
        })}
      </ol>
      {q.hasNextPage && (
        <button type="button" className="btn btn-sm" disabled={q.isFetchingNextPage} onClick={() => q.fetchNextPage()}>
          {q.isFetchingNextPage ? 'Loading…' : 'Older'}
        </button>
      )}
    </>
  )
}
