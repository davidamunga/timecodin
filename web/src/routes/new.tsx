import { useState } from 'react'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { useForm } from '@tanstack/react-form'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { api, ApiError } from '../lib/api'
import { requireUser } from '../lib/session'
import { ui } from '../lib/store'

export const Route = createFileRoute('/new')({
  beforeLoad: () => requireUser(),
  component: NewOrg,
})

const slugify = (s: string) =>
  s
    .toLowerCase()
    .normalize('NFKD')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 39)

function NewOrg() {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [slugTouched, setSlugTouched] = useState(false)

  const [serverError, setServerError] = useState<string | null>(null)
  const form = useForm({
    defaultValues: { name: '', slug: '' },
    onSubmit: async ({ value }) => {
      setServerError(null)
      try {
        const r = await api.createOrg({ name: value.name.trim(), slug: value.slug || slugify(value.name) })
        await qc.invalidateQueries({ queryKey: ['orgs'] })
        await navigate({ to: '/o/$org/members', params: { org: r.org.slug } })
      } catch (err) {
        return setServerError(err instanceof ApiError && err.status === 409 ? 'That address is taken. Try another.' : (err as Error).message)
      }
    },
  })

  return (
    <main className="stage" style={{ maxWidth: '44rem', margin: '0 auto' }}>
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
          <p>
            A shared workspace for a team. You’ll be the owner and can invite people by username.
          </p>
        </header>

        <form
          style={{ display: 'grid', gap: '1.4rem' }}
          onSubmit={(e) => {
            e.preventDefault()
            form.handleSubmit()
          }}
        >
          <form.Field
            name="name"
            validators={{ onSubmit: ({ value }) => (!value.trim() ? 'What is it called?' : undefined) }}
            listeners={{
              onChange: ({ value }) => {
                if (!slugTouched) form.setFieldValue('slug', slugify(value))
              },
            }}
          >
            {(field) => (
              <Field invalid={field.state.meta.errors.length > 0 || undefined}>
                <FieldLabel>Name</FieldLabel>
                <Input autoFocus placeholder="Acme Studio" value={field.state.value} onChange={(e) => field.handleChange(e.currentTarget.value)} />
                {field.state.meta.errors[0] && <span className="field-error">{field.state.meta.errors[0]}</span>}
              </Field>
            )}
          </form.Field>
          <form.Field
            name="slug"
            validators={{
              onChange: ({ value }) =>
                value && !/^[a-z0-9][a-z0-9-]{1,37}[a-z0-9]$/.test(value) ? '3–39 lowercase letters, digits or dashes.' : undefined,
            }}
          >
            {(field) => (
              <Field invalid={field.state.meta.errors.length > 0 || undefined}>
                <FieldLabel>Address</FieldLabel>
                <Input
                  spellCheck={false}
                  value={field.state.value}
                  onChange={(e) => {
                    setSlugTouched(true)
                    field.handleChange(e.currentTarget.value.toLowerCase())
                  }}
                />
                {field.state.meta.errors[0] ? (
                  <span className="field-error">{field.state.meta.errors[0]}</span>
                ) : (
                  <span className="field-hint">
                    {typeof window !== 'undefined' && window.location.host}/o/<b>{field.state.value || 'acme-studio'}</b> · shares a
                    namespace with usernames
                  </span>
                )}
              </Field>
            )}
          </form.Field>
          <form.Subscribe selector={(s) => [s.isSubmitting, s.canSubmit, serverError] as const}>
            {([busy, ok, err]) => (
              <div style={{ display: 'flex', gap: '1rem', alignItems: 'center', flexWrap: 'wrap' }}>
                <button type="submit" className="btn btn-primary" disabled={busy || !ok}>
                  {busy ? 'Founding…' : 'Create organization →'}
                </button>
                {err && (
                  <span role="alert" className="field-error">
                    {String(err)}
                  </span>
                )}
              </div>
            )}
          </form.Subscribe>
        </form>
      </div>
    </main>
  )
}
