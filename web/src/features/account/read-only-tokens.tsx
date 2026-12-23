import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { LinkButton } from '@/components/base/buttons/link-button'
import { InputBase } from '@/components/base/input/input'
import { CopyButton } from '../../components/ui/copy-button'
import { FormError, LoadError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { type ApiToken, api } from '../../lib/api'
import { ask } from '../../lib/ask'
import { at } from '../../lib/format'
import { tokensQuery } from '../../lib/queries'

/** Named tokens that can read your time but change nothing: for
 * dashboards, scripts and status bars you don't fully trust. */
export function ReadOnlyTokens() {
  const q = useQuery(tokensQuery)
  const [fresh, setFresh] = useState<{ name: string; token: string } | null>(null)
  return (
    <Setting
      title="Read-only tokens"
      about={
        <p>
          For dashboards and scripts. A token can read your stats and export your data, but can’t send time, change
          settings or sign in. Use it like the API key: <code>Authorization: Bearer tcr_…</code>
        </p>
      }
    >
      {fresh && (
        <div className="token-fresh">
          <p>
            Copy the token for <b>{fresh.name}</b> now. It won’t be shown again.
          </p>
          <div className="inline-form">
            <code className="token-value">{fresh.token}</code>
            <CopyButton key={fresh.token} text={fresh.token} />
            <LinkButton variant="secondary" size="small" onClick={() => setFresh(null)}>
              Done
            </LinkButton>
          </div>
        </div>
      )}
      {q.isError && <LoadError what="your tokens" error={q.error} onRetry={q.refetch} />}
      {!!q.data?.length && <TokenList tokens={q.data} />}
      <NewToken onMade={setFresh} />
    </Setting>
  )
}

function TokenList({ tokens }: { tokens: ApiToken[] }) {
  const revoke = useAction(api.deleteToken, { refresh: [tokensQuery.queryKey] })
  return (
    <>
      <ul className="token-list">
        {tokens.map((t) => (
          <li key={t.id}>
            <span>
              <b>{t.name}</b> <span className="muted small">…{t.hint}</span>
            </span>
            <span className="muted small">
              Made {at.daysAgo(t.created)} · {t.last_used ? `used ${at.daysAgo(t.last_used)}` : 'never used'}
            </span>
            <LinkButton
              variant="secondary"
              size="small"
              aria-label={`Revoke ${t.name}`}
              disabled={revoke.busy}
              onClick={async () => {
                if (
                  await ask({
                    title: `Revoke “${t.name}”?`,
                    about: 'Anything using it stops working.',
                    yes: 'Revoke',
                    danger: true,
                  })
                )
                  revoke.run(t.id)
              }}
            >
              Revoke
            </LinkButton>
          </li>
        ))}
      </ul>
      <FormError>{revoke.error}</FormError>
    </>
  )
}

function NewToken({ onMade }: { onMade: (t: { name: string; token: string }) => void }) {
  const [name, setName] = useState('')
  const make = useAction(() => api.createToken(name.trim()), {
    onSuccess: (r) => {
      onMade({ name: r.data.name, token: r.token })
      setName('')
    },
    refresh: [tokensQuery.queryKey],
  })
  return (
    <form
      className="inline-form"
      onSubmit={(e) => {
        e.preventDefault()
        make.run()
      }}
    >
      <InputBase
        value={name}
        onChange={(e) => setName(e.currentTarget.value)}
        placeholder="Name, like Grafana"
        aria-label="Token name"
        maxLength={60}
      />
      <Button type="submit" variant="secondary" disabled={make.busy || !name.trim()}>
        Make token
      </Button>
      <FormError>{make.error}</FormError>
    </form>
  )
}
