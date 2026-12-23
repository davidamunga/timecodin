import { FormError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { SwitchField } from '../../components/ui/switch-field'
import { useAction } from '../../hooks/use-action'
import { type AdminView, api } from '../../lib/api'
import { adminQuery, configQuery } from '../../lib/queries'

export function FrontPageSetting({ view: v }: { view: AdminView }) {
  const save = useAction(api.setFrontPage, { refresh: [adminQuery.queryKey, configQuery.queryKey] })
  const on = save.pending ?? v.front_page
  return (
    <Setting
      title="Front page"
      about="What visitors see first: a page that says what TimeCodin is, or the sign-in form. The page suits a server that anyone may join."
    >
      <SwitchField label="Show visitors the front page" checked={on} onChange={save.run}>
        {on ? 'Shown to visitors' : 'Sign-in form only'}
      </SwitchField>
      <FormError>{save.error}</FormError>
    </Setting>
  )
}
