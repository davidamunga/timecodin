import { useQuery } from '@tanstack/react-query'
import { LinkButton } from '@/components/base/buttons/link-button'
import { FormError, FormNote } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api, confirmFirst } from '../../lib/api'
import { at } from '../../lib/format'
import { identitiesQuery, meQuery, profileQuery } from '../../lib/queries'

/** A new way to sign in is a way back into the account, so the server wants
 * a recent confirmation before the browser leaves for the provider. */
async function connect(provider: string) {
  const s = await api.confirmStatus().catch(() => null)
  if (s && !s.fresh && !(await confirmFirst())) return
  window.location.href = `/api/auth/oauth/${encodeURIComponent(provider)}?link=1`
}

/** GitHub, Google or SSO sign-ins connected to this account. Shown only
 * when the server offers at least one. */
export function SignInMethods({ linked, failed }: { linked?: string; failed?: string }) {
  const { data } = useQuery(identitiesQuery)
  const disconnect = useAction(api.unlinkIdentity, {
    refresh: [identitiesQuery.queryKey, meQuery.queryKey, profileQuery.queryKey],
  })
  if (!data?.providers.length) return null
  const name = (id: string) => data.providers.find((p) => p.id === id)?.name ?? id

  return (
    <Setting
      title="Sign-in methods"
      about={
        <>
          <p>Connect an outside account to sign in without a password. Your API key and password keep working.</p>
          <FormNote>{linked && `${name(linked)} is connected.`}</FormNote>
          <FormError>
            {failed &&
              (failed === 'confirm'
                ? 'Confirm it’s you first, then connect again.'
                : `That ${name(failed)} account is already connected to someone, or you already have one.`)}
          </FormError>
        </>
      }
    >
      <ul className="goal-list rule-list">
        {data.providers.map((p) => {
          const id = data.data.find((i) => i.provider === p.id)
          return (
            <li key={p.id}>
              <span>
                {p.name}
                <span className="row-sub block">
                  {id ? `${id.login || id.email || 'Connected'} · since ${at.date(id.created_at)}` : 'Not connected'}
                </span>
              </span>
              {id ? (
                <LinkButton
                  variant="secondary"
                  size="small"
                  aria-label={`Disconnect ${p.name}`}
                  disabled={disconnect.busy}
                  onClick={() => disconnect.run(p.id)}
                >
                  Disconnect
                </LinkButton>
              ) : (
                <LinkButton
                  variant="secondary"
                  size="small"
                  aria-label={`Connect ${p.name}`}
                  onClick={() => connect(p.id)}
                >
                  Connect
                </LinkButton>
              )}
            </li>
          )
        })}
      </ul>
      <FormError>{disconnect.error}</FormError>
    </Setting>
  )
}
