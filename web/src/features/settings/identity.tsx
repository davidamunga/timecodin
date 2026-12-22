import { useForm } from '@tanstack/react-form'
import { Button } from '@/components/base/buttons/button'
import { FormError } from '../../components/ui/feedback'
import { TextField } from '../../components/ui/fields'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { useStoreOrg } from '../../hooks/use-org'
import { api, type OrgListItem } from '../../lib/api'

export function Identity({ org, disabled }: { org: OrgListItem; disabled: boolean }) {
  const store = useStoreOrg(org.slug)
  const rename = useAction((name: string) => api.updateOrg(org.slug, { name }), {
    onSuccess: (r) => store({ name: r.org.name }),
  })
  const form = useForm({
    defaultValues: { name: org.name },
    onSubmit: ({ value }) => rename.attempt(value.name.trim()),
  })
  return (
    <Setting
      title="Name"
      about={
        <p>
          Shown in the switcher and on the leaderboard. The address <code>/o/{org.slug}</code> stays the same.
        </p>
      }
    >
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          form.handleSubmit()
        }}
      >
        <form.Field
          name="name"
          validators={{
            onChange: ({ value }) =>
              !value.trim() ? 'A name is required' : value.length > 80 ? 'Too long' : undefined,
          }}
        >
          {(field) => (
            <TextField
              label="Organization name"
              disabled={disabled}
              value={field.state.value}
              onChange={field.handleChange}
              onBlur={field.handleBlur}
              error={field.state.meta.errors[0]}
            />
          )}
        </form.Field>
        {!disabled && (
          <div className="actions">
            <form.Subscribe selector={(s) => s.isDirty && s.canSubmit && !s.isSubmitting}>
              {(ready) => (
                <Button type="submit" variant="secondary" disabled={!ready}>
                  {rename.busy ? 'Saving…' : 'Rename'}
                </Button>
              )}
            </form.Subscribe>
            <FormError>{rename.error}</FormError>
          </div>
        )}
      </form>
    </Setting>
  )
}
