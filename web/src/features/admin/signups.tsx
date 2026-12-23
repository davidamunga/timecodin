import { SectionHead } from '../../components/masthead'
import { FormError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { SwitchField } from '../../components/ui/switch-field'
import { useAction } from '../../hooks/use-action'
import { type AdminView, api } from '../../lib/api'
import { adminQuery } from '../../lib/queries'
import { AdminTwoFactor } from './admin-two-factor'

export function Signups({ view: v }: { view: AdminView }) {
  const save = useAction(api.setSignup, { refresh: [adminQuery.queryKey] })
  const open = save.pending ?? v.signup
  return (
    <section className="section">
      <SectionHead title="Who gets in" />
      <Setting
        title="Let anyone make an account"
        about={
          <p>
            {open
              ? 'Anyone who can reach this server can sign up, with a password or an outside sign-in.'
              : 'Only existing accounts can sign in. Invite people to an organization to bring them in.'}{' '}
            Started {v.signup_flag ? 'with' : 'without'} <code>-signup</code>; this switch wins.
          </p>
        }
      >
        <SwitchField label="Let anyone make an account" checked={open} disabled={save.busy} onChange={save.run}>
          {open ? 'Open' : 'Closed'}
        </SwitchField>
        <FormError>{save.error}</FormError>
      </Setting>
      <AdminTwoFactor view={v} />
    </section>
  )
}
