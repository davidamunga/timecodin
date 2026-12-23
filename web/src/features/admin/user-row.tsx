import { useState } from 'react'
import { Chip } from '@/components/base/badges/chip'
import { Button } from '@/components/base/buttons/button'
import { LinkButton } from '@/components/base/buttons/link-button'
import { InputBase } from '@/components/base/input/input'
import { CopyButton } from '../../components/ui/copy-button'
import { FormError } from '../../components/ui/feedback'
import { useAction } from '../../hooks/use-action'
import { type AdminUser, api } from '../../lib/api'
import { ask } from '../../lib/ask'
import { at } from '../../lib/format'
import { adminQuery, keys } from '../../lib/queries'

export function UserRow({ user: u }: { user: AdminUser }) {
  const [open, setOpen] = useState(false)
  const others = !u.you && !u.demo
  return (
    <li>
      <div className="admin-user-head">
        <span>
          <b>{u.username}</b>
          {u.you && (
            <Chip variant="caption" color="neutral">
              You
            </Chip>
          )}
          {u.admin && (
            <Chip variant="caption" color="neutral">
              Admin
            </Chip>
          )}
          {u.demo && (
            <Chip variant="caption" color="neutral">
              Demo
            </Chip>
          )}
          {u.suspended && (
            <Chip variant="caption" color="neutral">
              Suspended
            </Chip>
          )}
          {u.off_leaderboard && (
            <Chip variant="caption" color="neutral">
              Off leaderboard
            </Chip>
          )}
          {u.two_factor && (
            <Chip variant="caption" color="neutral">
              2FA
            </Chip>
          )}
        </span>
        <span className="muted small">
          {u.heartbeats.toLocaleString()} heartbeats · last seen {u.last_seen ? at.daysAgo(u.last_seen) : 'never'}
          {u.first_seen ? ` · since ${at.monthYear(u.first_seen)}` : ''}
        </span>
      </div>
      {others && (
        <LinkButton
          variant="secondary"
          size="small"
          aria-label={`Manage ${u.username}`}
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {open ? 'Close' : 'Manage'}
        </LinkButton>
      )}
      {others && open && <UserActions user={u} />}
    </li>
  )
}

type Step =
  { at: 'choose' } | { at: 'password' } | { at: 'made'; password: string } | { at: 'suspend' } | { at: 'delete' }

function UserActions({ user: u }: { user: AdminUser }) {
  const [step, setStep] = useState<Step>({ at: 'choose' })
  const back = () => setStep({ at: 'choose' })
  return (
    <div className="admin-user-actions">
      {step.at === 'choose' && <Choices user={u} onStep={setStep} />}
      {step.at === 'password' && (
        <ResetPassword user={u} onMade={(password) => setStep({ at: 'made', password })} onCancel={back} />
      )}
      {step.at === 'made' && <MadePassword username={u.username} password={step.password} onDone={back} />}
      {step.at === 'suspend' && <Suspend user={u} onDone={back} />}
      {step.at === 'delete' && <DeleteUser user={u} onCancel={back} />}
    </div>
  )
}

function Choices({ user: u, onStep }: { user: AdminUser; onStep: (s: Step) => void }) {
  const reset = useAction(() => api.adminResetTwoFactor(u.id), { refresh: [adminQuery.queryKey] })
  const restore = useAction(() => api.adminSuspend(u.id, false), { refresh: [adminQuery.queryKey, keys.leaderboard] })
  const board = useAction(() => api.adminLeaderboard(u.id, !u.off_leaderboard), {
    refresh: [adminQuery.queryKey, keys.leaderboard],
  })
  const turnOff = async () => {
    const sure = await ask({
      title: `Turn off two-factor sign-in for ${u.username}?`,
      about: 'Do this only if they lost their phone and recovery codes.',
      yes: 'Turn off',
      danger: true,
    })
    if (sure) reset.run()
  }
  return (
    <>
      <div className="inline-form">
        <LinkButton
          variant="secondary"
          size="small"
          aria-label={`${u.off_leaderboard ? 'Allow' : 'Keep'} ${u.username} ${u.off_leaderboard ? 'on' : 'off'} the leaderboard`}
          disabled={board.busy}
          onClick={() => board.run()}
        >
          {u.off_leaderboard ? 'Allow on leaderboard' : 'Keep off leaderboard'}
        </LinkButton>
        <LinkButton
          variant="secondary"
          size="small"
          aria-label={`Reset password for ${u.username}`}
          onClick={() => onStep({ at: 'password' })}
        >
          Reset password
        </LinkButton>
        {u.two_factor && (
          <LinkButton
            variant="secondary"
            size="small"
            aria-label={`Turn off 2FA for ${u.username}`}
            disabled={reset.busy}
            onClick={turnOff}
          >
            Turn off 2FA
          </LinkButton>
        )}
        <LinkButton
          variant="secondary"
          size="small"
          aria-label={u.suspended ? `Let ${u.username} back in` : `Suspend ${u.username}`}
          disabled={restore.busy}
          onClick={() => (u.suspended ? restore.run() : onStep({ at: 'suspend' }))}
        >
          {u.suspended ? 'Let back in' : 'Suspend'}
        </LinkButton>
        <LinkButton
          variant="secondary"
          size="small"
          className="text-text-error-primary"
          aria-label={`Delete ${u.username}`}
          onClick={() => onStep({ at: 'delete' })}
        >
          Delete
        </LinkButton>
      </div>
      <FormError>{reset.error ?? board.error ?? restore.error}</FormError>
    </>
  )
}

function Suspend({ user: u, onDone }: { user: AdminUser; onDone: () => void }) {
  const suspend = useAction(() => api.adminSuspend(u.id, true), {
    onSuccess: onDone,
    refresh: [adminQuery.queryKey, keys.leaderboard],
  })
  return (
    <>
      <p className="small">
        This signs {u.username} out and keeps them out. Their editors’ time isn’t taken, and their public page and place
        on the leaderboard are hidden. Nothing is deleted, and you can let them back in.
      </p>
      <div className="inline-form">
        <Button variant="secondary" disabled={suspend.busy} onClick={() => suspend.run()}>
          Suspend {u.username}
        </Button>
        <LinkButton variant="secondary" size="small" onClick={onDone}>
          Cancel
        </LinkButton>
      </div>
      <FormError>{suspend.error}</FormError>
    </>
  )
}

function ResetPassword({
  user: u,
  onMade,
  onCancel,
}: {
  user: AdminUser
  onMade: (password: string) => void
  onCancel: () => void
}) {
  const reset = useAction(() => api.adminResetPassword(u.id), {
    onSuccess: (r) => onMade(r.password),
    refresh: [adminQuery.queryKey],
  })
  return (
    <>
      <div className="inline-form">
        <span className="small">Give {u.username} a new password and sign them out?</span>
        <Button variant="secondary" disabled={reset.busy} onClick={() => reset.run()}>
          Reset password
        </Button>
        <LinkButton variant="secondary" size="small" onClick={onCancel}>
          Cancel
        </LinkButton>
      </div>
      <FormError>{reset.error}</FormError>
    </>
  )
}

function MadePassword({ username, password, onDone }: { username: string; password: string; onDone: () => void }) {
  return (
    <div className="token-fresh">
      <p className="small">
        New password for <b>{username}</b>. Pass it on privately; it won’t be shown again. They’re signed out
        everywhere.
      </p>
      <div className="inline-form">
        <code className="token-value">{password}</code>
        <CopyButton text={password} />
        <LinkButton variant="secondary" size="small" onClick={onDone}>
          Done
        </LinkButton>
      </div>
    </div>
  )
}

function DeleteUser({ user: u, onCancel }: { user: AdminUser; onCancel: () => void }) {
  const [typed, setTyped] = useState('')
  const remove = useAction(() => api.adminDeleteUser(u.id, typed), { refresh: [adminQuery.queryKey] })
  return (
    <form
      className="inline-form"
      onSubmit={(e) => {
        e.preventDefault()
        remove.run()
      }}
    >
      <InputBase
        autoFocus
        value={typed}
        onChange={(e) => setTyped(e.currentTarget.value)}
        placeholder={`Type ${u.username}`}
        aria-label={`Type ${u.username} to confirm`}
        fieldClassName="w-44"
      />
      <Button type="submit" variant="danger" disabled={remove.busy || typed !== u.username}>
        Delete account and time
      </Button>
      <LinkButton variant="secondary" size="small" onClick={onCancel}>
        Cancel
      </LinkButton>
      <FormError>{remove.error}</FormError>
    </form>
  )
}
