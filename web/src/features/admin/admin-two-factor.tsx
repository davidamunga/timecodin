import { FormError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { SwitchField } from '../../components/ui/switch-field'
import { useAction } from '../../hooks/use-action'
import { type AdminView, api } from '../../lib/api'
import { adminQuery } from '../../lib/queries'

export function AdminTwoFactor({ view: v }: { view: AdminView }) {
  const save = useAction(api.setAdminTwoFactor, { refresh: [adminQuery.queryKey] })
  const on = save.pending ?? v.admin_two_factor
  return (
    <Setting
      title="Admins sign in with two steps"
      about="Someone who learns an admin’s password still can’t open this page. It stays closed to an admin until they turn on two-step sign-in or add a passkey."
    >
      <SwitchField label="Admins sign in with two steps" checked={on} disabled={save.busy} onChange={save.run}>
        {on ? 'Required' : 'Not required'}
      </SwitchField>
      <FormError>{save.error}</FormError>
    </Setting>
  )
}
