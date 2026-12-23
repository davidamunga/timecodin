import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, ButtonLink } from '@/components/base/buttons/button'
import { LinkButton } from '@/components/base/buttons/link-button'
import { InputBase } from '@/components/base/input/input'
import { CopyButton } from '../../components/ui/copy-button'
import { FormError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'
import { plural } from '../../lib/format'
import { meQuery, twoFactorQuery } from '../../lib/queries'

type Setup = { secret: string; url: string; qr_svg: string }
type Stage =
  | { at: 'idle' }
  | { at: 'password' }
  | { at: 'scan'; setup: Setup }
  | { at: 'saving'; codes: string[] }
  | { at: 'prove'; to: 'off' | 'codes' }

/** Two-factor sign-in with an authenticator app. */
export function TwoFactor({ hasPassword }: { hasPassword: boolean }) {
  const qc = useQueryClient()
  const { data } = useQuery(twoFactorQuery)
  const [stage, setStage] = useState<Stage>({ at: 'idle' })
  const idle = () => setStage({ at: 'idle' })
  const begin = useAction(api.setupTwoFactor, { onSuccess: (setup) => setStage({ at: 'scan', setup }) })
  if (!data) return null

  return (
    <Setting
      title="Two-factor sign-in"
      about={
        data.enabled
          ? `On. Signing in asks for a code from your authenticator app. ${plural(data.recovery_left, 'recovery code')} left.`
          : 'Ask for a code from an authenticator app (1Password, Google Authenticator, Authy) after your password or outside sign-in. Editor plugins keep using your API key.'
      }
    >
      {stage.at === 'idle' &&
        (data.enabled ? (
          <div className="actions">
            <Button variant="secondary" onClick={() => setStage({ at: 'prove', to: 'codes' })}>
              New recovery codes
            </Button>
            <LinkButton variant="secondary" size="small" onClick={() => setStage({ at: 'prove', to: 'off' })}>
              Turn off
            </LinkButton>
          </div>
        ) : (
          <Button
            variant="secondary"
            className="self-start"
            disabled={begin.busy}
            onClick={() => (hasPassword ? setStage({ at: 'password' }) : begin.run(''))}
          >
            Set up
          </Button>
        ))}
      {stage.at === 'password' && <PasswordStep busy={begin.busy} onNext={begin.run} />}
      {stage.at === 'scan' && (
        <ScanStep setup={stage.setup} onCodes={(codes) => setStage({ at: 'saving', codes })} onCancel={idle} />
      )}
      {stage.at === 'prove' && (
        <ProveStep to={stage.to} onCodes={(codes) => setStage({ at: 'saving', codes })} onDone={idle} />
      )}
      {stage.at === 'saving' && (
        <RecoveryCodes
          codes={stage.codes}
          onDone={() => {
            idle()
            qc.invalidateQueries({ queryKey: twoFactorQuery.queryKey })
            qc.invalidateQueries({ queryKey: meQuery.queryKey })
          }}
        />
      )}
      <FormError>{begin.error}</FormError>
    </Setting>
  )
}

function PasswordStep({ busy, onNext }: { busy: boolean; onNext: (password: string) => void }) {
  const [password, setPassword] = useState('')
  return (
    <form
      className="inline-form"
      onSubmit={(e) => {
        e.preventDefault()
        onNext(password)
      }}
    >
      <InputBase
        type="password"
        autoFocus
        value={password}
        onChange={(e) => setPassword(e.currentTarget.value)}
        autoComplete="current-password"
        placeholder="Current password"
        aria-label="Current password"
      />
      <Button type="submit" variant="secondary" disabled={busy || !password}>
        Continue
      </Button>
    </form>
  )
}

function ScanStep({
  setup,
  onCodes,
  onCancel,
}: {
  setup: Setup
  onCodes: (codes: string[]) => void
  onCancel: () => void
}) {
  const [code, setCode] = useState('')
  const enable = useAction(() => api.enableTwoFactor(code), { onSuccess: (r) => onCodes(r.recovery_codes) })
  return (
    <form
      className="twofa-setup"
      onSubmit={(e) => {
        e.preventDefault()
        enable.run()
      }}
    >
      <p>Scan this with your authenticator app, then enter the code it shows.</p>
      {/* Server-made SVG: a white square and one path, no script. */}
      <a
        href={setup.url}
        className="twofa-qr"
        aria-label="Open in an authenticator app"
        // biome-ignore lint/security/noDangerouslySetInnerHtml: an SVG our own server draws; nothing typed by anyone is in it
        dangerouslySetInnerHTML={{ __html: setup.qr_svg }}
      />
      <p>
        Can’t scan? Enter this key: <code className="twofa-key">{setup.secret.match(/.{1,4}/g)?.join(' ')}</code>
      </p>
      <div className="inline-form">
        <InputBase
          autoFocus
          value={code}
          onChange={(e) => setCode(e.currentTarget.value)}
          inputMode="numeric"
          autoComplete="one-time-code"
          placeholder="123456"
          aria-label="Code from the app"
          className="code-input"
          fieldClassName="w-36"
        />
        <Button type="submit" variant="secondary" disabled={enable.busy || code.trim().length < 6}>
          Turn on
        </Button>
        <LinkButton variant="secondary" size="small" onClick={onCancel}>
          Cancel
        </LinkButton>
      </div>
      <FormError>{enable.error}</FormError>
    </form>
  )
}

/** Turning it off, or making new recovery codes, takes a code first. */
function ProveStep({
  to,
  onCodes,
  onDone,
}: {
  to: 'off' | 'codes'
  onCodes: (codes: string[]) => void
  onDone: () => void
}) {
  const [code, setCode] = useState('')
  const off = useAction(() => api.disableTwoFactor(code), {
    onSuccess: onDone,
    refresh: [twoFactorQuery.queryKey, meQuery.queryKey],
  })
  const renew = useAction(() => api.newRecoveryCodes(code), { onSuccess: (r) => onCodes(r.recovery_codes) })
  const action = to === 'off' ? off : renew
  return (
    <form
      className="inline-form"
      onSubmit={(e) => {
        e.preventDefault()
        action.run()
      }}
    >
      <InputBase
        autoFocus
        value={code}
        onChange={(e) => setCode(e.currentTarget.value)}
        autoComplete="one-time-code"
        placeholder="Code or recovery code"
        aria-label="Code or recovery code"
        fieldClassName="w-48"
      />
      <Button
        type="submit"
        variant={to === 'off' ? 'danger' : 'secondary'}
        disabled={action.busy || code.trim().length < 6}
      >
        {to === 'off' ? 'Turn off' : 'Make new codes'}
      </Button>
      <LinkButton variant="secondary" size="small" onClick={onDone}>
        Cancel
      </LinkButton>
      <FormError>{action.error}</FormError>
    </form>
  )
}

/** Shown once: the codes that get you in without your phone. */
function RecoveryCodes({ codes, onDone }: { codes: string[]; onDone: () => void }) {
  const [saved, setSaved] = useState(false)
  const text = `TimeCodin recovery codes\n\n${codes.join('\n')}\n\nEach code works once.\n`
  return (
    <div className="twofa-setup">
      <p>Save these somewhere safe. Each gets you in once if you lose your phone. They won’t be shown again.</p>
      <ol className="recovery-codes">
        {codes.map((c) => (
          <li key={c}>
            <code>{c}</code>
          </li>
        ))}
      </ol>
      <div className="inline-form">
        <CopyButton text={text} onCopied={() => setSaved(true)} />
        <ButtonLink
          variant="secondary"
          href={`data:text/plain;charset=utf-8,${encodeURIComponent(text)}`}
          download="timecodin-recovery-codes.txt"
          onClick={() => setSaved(true)}
        >
          Download
        </ButtonLink>
        <Button disabled={!saved} onClick={onDone}>
          I’ve saved them
        </Button>
      </div>
    </div>
  )
}
