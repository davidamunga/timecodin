import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { InputBase } from '@/components/base/input/input'
import { LinesSkeleton } from '../../components/loading'
import { Entry, EntryList } from '../../components/ui/entry-list'
import { FormError, LoadError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'
import { at } from '../../lib/format'
import { createPasskey, passkeyMessage, passkeysWork, thisDevice } from '../../lib/passkey'
import { configQuery, meQuery, passkeysQuery } from '../../lib/queries'

export function Passkeys() {
  const config = useQuery(configQuery).data
  const q = useQuery(passkeysQuery)
  const remove = useAction(api.deletePasskey, { refresh: [passkeysQuery.queryKey, meQuery.queryKey] })
  return (
    <Setting
      title="Passkeys"
      about="Sign in with your fingerprint, face or device PIN instead of a password. A passkey only works on this site, so a lookalike page can’t take it, and it counts as two steps on its own."
    >
      {q.isPending && <LinesSkeleton />}
      {q.isError && <LoadError what="your passkeys" error={q.error} onRetry={q.refetch} />}
      {!!q.data?.length && (
        <EntryList label="Passkeys">
          {q.data.map((p) => (
            <Entry
              key={p.id}
              title={p.name}
              detail={`${p.last_used ? `used ${at.ago(p.last_used)}` : 'not used yet'} · added ${at.ago(p.created)}`}
            >
              <Button
                variant="ghost"
                aria-label={`Remove ${p.name}`}
                disabled={remove.busy}
                onClick={() => remove.run(p.id)}
              >
                Remove
              </Button>
            </Entry>
          ))}
        </EntryList>
      )}
      <FormError>{remove.error}</FormError>
      {config?.passkeys && passkeysWork() ? (
        <AddPasskey />
      ) : (
        config && (
          <p>
            {config.passkeys
              ? 'This browser can’t make passkeys.'
              : 'Passkeys need this server on https with -public-url set, or opened at localhost.'}
          </p>
        )
      )}
    </Setting>
  )
}

function AddPasskey() {
  const [name, setName] = useState('')
  const add = useAction(
    async () => {
      const { ceremony, options } = await api.beginPasskey()
      const credential = await createPasskey(options)
      return api.addPasskey(ceremony, name.trim() || thisDevice(), credential)
    },
    { onSuccess: () => setName(''), refresh: [passkeysQuery.queryKey, meQuery.queryKey], describe: passkeyMessage },
  )
  return (
    <form
      className="inline-form"
      onSubmit={(e) => {
        e.preventDefault()
        add.run()
      }}
    >
      <InputBase
        value={name}
        onChange={(e) => setName(e.currentTarget.value)}
        placeholder={`Name, like ${thisDevice()}`}
        aria-label="Passkey name"
        maxLength={60}
      />
      <Button type="submit" variant="secondary" disabled={add.busy}>
        Add a passkey
      </Button>
      <FormError>{add.error}</FormError>
    </form>
  )
}
