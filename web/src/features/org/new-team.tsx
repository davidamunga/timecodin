import { useForm } from '@tanstack/react-form'
import { Button } from '@/components/base/buttons/button'
import { FormError } from '../../components/ui/feedback'
import { TextField } from '../../components/ui/fields'
import { useOptimistic } from '../../hooks/use-optimistic'
import { teamsCollection } from '../../lib/collections'

export function NewTeam({ slug }: { slug: string }) {
  const { track, error } = useOptimistic()
  const form = useForm({
    defaultValues: { name: '', description: '' },
    onSubmit: ({ value, formApi }) => {
      void track(
        teamsCollection(slug).insert({
          id: -Date.now(),
          slug: `pending-${Date.now()}`, // the server picks the real slug
          name: value.name.trim(),
          description: value.description.trim(),
          visibility: 'org',
          member_count: 0,
          created_at: Math.floor(Date.now() / 1000),
        }),
      )
      formApi.reset()
    },
  })
  return (
    <form
      className="inline-form"
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
    >
      <form.Field name="name" validators={{ onSubmit: ({ value }) => (!value.trim() ? 'Name the team' : undefined) }}>
        {(field) => (
          <TextField
            label="New team"
            placeholder="Platform"
            value={field.state.value}
            onChange={field.handleChange}
            onBlur={field.handleBlur}
            error={field.state.meta.errors[0]}
          />
        )}
      </form.Field>
      <form.Field name="description">
        {(field) => (
          <TextField
            label="What it does"
            placeholder="Keeps the lights on"
            value={field.state.value}
            onChange={field.handleChange}
          />
        )}
      </form.Field>
      <Button type="submit">Create team</Button>
      <FormError>{error}</FormError>
    </form>
  )
}
