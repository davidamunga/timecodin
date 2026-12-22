import { useForm } from '@tanstack/react-form'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { FormError } from '../components/ui/feedback'
import { TextField } from '../components/ui/fields'
import { useAction } from '../hooks/use-action'
import { ApiError, api } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { orgsQuery } from '../lib/queries'
import { queryClient } from '../lib/query'
import { requireUser } from '../lib/session'
import { ui } from '../lib/store'

export const Route = createFileRoute('/new')({
  beforeLoad: () => requireUser(),
  component: NewOrg,
})

const ADDRESS = /^[a-z0-9][a-z0-9-]{1,37}[a-z0-9]$/
const slugify = (s: string) =>
  s
    .toLowerCase()
    .normalize('NFKD')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 39)

function NewOrg() {
  return (
    <main className="stage">
      <div className="page">
        <header className="masthead">
          <nav className="crumbs eyebrow" aria-label="Breadcrumb">
            {ui.state.lastOrg ? (
              <Link to="/o/$org" params={{ org: ui.state.lastOrg }}>
                ← Back
              </Link>
            ) : (
              <Link to="/">← Back</Link>
            )}
          </nav>
          <h1>New organization</h1>
          <p>A shared workspace for a team. You’ll be the owner and can invite people by username.</p>
        </header>
        <NewOrgForm />
      </div>
    </main>
  )
}

function NewOrgForm() {
  const navigate = useNavigate()
  // The address follows the name until the person writes their own.
  const [ownSlug, setOwnSlug] = useState(false)
  const create = useAction(api.createOrg, {
    onSuccess: async (r) => {
      await queryClient.invalidateQueries({ queryKey: orgsQuery.queryKey })
      await navigate({ to: '/o/$org/members', params: { org: r.org.slug } })
    },
    describe: (err) =>
      err instanceof ApiError && err.status === 409 ? 'That address is taken. Try another.' : errorMessage(err),
  })
  const form = useForm({
    defaultValues: { name: '', slug: '' },
    onSubmit: ({ value }) => create.attempt({ name: value.name.trim(), slug: value.slug || slugify(value.name) }),
  })
  return (
    <form
      className="auth-fields"
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
    >
      <form.Field
        name="name"
        validators={{ onSubmit: ({ value }) => (!value.trim() ? 'What is it called?' : undefined) }}
        listeners={{ onChange: ({ value }) => void (!ownSlug && form.setFieldValue('slug', slugify(value))) }}
      >
        {(field) => (
          <TextField
            autoFocus
            label="Name"
            placeholder="Acme Studio"
            value={field.state.value}
            onChange={field.handleChange}
            error={field.state.meta.errors[0]}
          />
        )}
      </form.Field>
      <form.Field
        name="slug"
        validators={{
          onChange: ({ value }) =>
            value && !ADDRESS.test(value) ? '3–39 lowercase letters, digits or dashes.' : undefined,
        }}
      >
        {(field) => (
          <TextField
            label="Address"
            spellCheck={false}
            value={field.state.value}
            onChange={(v) => {
              setOwnSlug(true)
              field.handleChange(v.toLowerCase())
            }}
            error={field.state.meta.errors[0]}
            hint={
              <>
                {typeof window !== 'undefined' && window.location.host}/o/<b>{field.state.value || 'acme-studio'}</b> ·
                shares a namespace with usernames
              </>
            }
          />
        )}
      </form.Field>
      <div className="actions">
        <form.Subscribe selector={(s) => s.canSubmit}>
          {(ok) => (
            <Button type="submit" disabled={!ok || create.busy}>
              {create.busy ? 'Creating…' : 'Create organization →'}
            </Button>
          )}
        </form.Subscribe>
        <FormError>{create.error}</FormError>
      </div>
    </form>
  )
}
