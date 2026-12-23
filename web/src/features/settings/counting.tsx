import { useAsyncDebouncedCallback } from '@tanstack/react-pacer'
import { useRef, useState } from 'react'
import { SectionHead } from '../../components/masthead'
import { FormError } from '../../components/ui/feedback'
import { TextField } from '../../components/ui/fields'
import { Segmented } from '../../components/ui/segmented'
import { Setting } from '../../components/ui/setting'
import { SwitchField } from '../../components/ui/switch-field'
import { useAction } from '../../hooks/use-action'
import { useStoreOrg } from '../../hooks/use-org'
import { api, type OrgListItem, type OrgSettings } from '../../lib/api'
import { keys } from '../../lib/queries'

const validTimeout = (m: number) => m >= 1 && m <= 120

/** These settings save themselves: edits are debounced and sent once the
 * user pauses, so dragging a number does not fire a request per step. */
export function Counting({ org, disabled }: { org: OrgListItem; disabled: boolean }) {
  const store = useStoreOrg(org.slug)
  const [s, setS] = useState<OrgSettings>(org.settings)
  // Saves send every setting, so each must carry the newest of all of them.
  const latest = useRef(s)
  const edit = (patch: Partial<OrgSettings>) => {
    latest.current = { ...latest.current, ...patch }
    setS(latest.current)
  }

  const options = {
    onSuccess: (r: Awaited<ReturnType<typeof api.updateOrg>>) => void store({ settings: r.org.settings }),
    refresh: [keys.summaries(org.slug)],
  }
  const save = useAction((settings: OrgSettings) => api.updateOrg(org.slug, { settings }), options)
  const saveSoon = useAsyncDebouncedCallback(async () => save.attempt(latest.current), {
    wait: 600,
    // Leaving the page mid-pause still saves the change.
    onUnmount: (waiting) => void waiting.flush(),
  })
  const change = (patch: Partial<OrgSettings>) => {
    edit(patch)
    if (validTimeout(latest.current.timeout_minutes)) saveSoon()
  }

  // Saved at once, not debounced: it can be refused, and may ask to confirm.
  const twoStep = useAction((settings: OrgSettings) => api.updateOrg(org.slug, { settings }), options)
  const kept = useRef(!!s.admins_need_2fa)
  const setTwoStep = async (on: boolean) => {
    edit({ admins_need_2fa: on })
    if (await twoStep.attempt(latest.current)) kept.current = on
    else if (latest.current.admins_need_2fa === on) edit({ admins_need_2fa: kept.current })
  }

  return (
    <section className="section">
      <SectionHead
        title="Counting time"
        aside={
          <span className={save.error ? 'field-error' : 'saved'} role="status">
            {save.busy ? 'Saving…' : save.error ? `Not saved. ${save.error}` : save.done ? 'Saved' : ''}
          </span>
        }
      />
      <Setting
        title="Idle cut-off"
        about="A gap between heartbeats longer than this counts as a break. WakaTime uses 15 minutes."
      >
        <TextField
          label="Minutes"
          type="number"
          min={1}
          max={120}
          inputMode="numeric"
          className="max-w-32!"
          disabled={disabled}
          value={Number.isNaN(s.timeout_minutes) ? '' : String(s.timeout_minutes)}
          onChange={(v) => change({ timeout_minutes: v === '' ? NaN : Number(v) })}
          error={!validTimeout(s.timeout_minutes) && 'Between 1 and 120 minutes.'}
        />
      </Setting>
      <Setting
        title="Hide file names"
        about="Keep file paths out of anything this organization stores or shows. Project and language still count."
      >
        <SwitchField
          label="Hide file names"
          checked={s.hide_file_names}
          disabled={disabled}
          onChange={(v) => change({ hide_file_names: v })}
        >
          {s.hide_file_names ? 'Hidden' : 'Shown'}
        </SwitchField>
      </Setting>
      {!org.personal && (
        <>
          <Setting
            title="Who sees the leaderboard"
            about="Everyone can see their own time. This decides whether members also see each other’s totals."
          >
            <Segmented
              label="Who sees member totals"
              value={s.member_stats}
              disabled={disabled}
              onChange={(v) => change({ member_stats: v })}
              options={[
                { value: 'everyone', label: 'Everyone' },
                { value: 'admins', label: 'Admins only' },
              ]}
            />
          </Setting>
          <Setting
            title="Admins sign in with two steps"
            about="Admins and owners can’t change members, teams or settings until they turn on two-step sign-in or add a passkey. Members aren’t affected."
          >
            <SwitchField
              label="Admins sign in with two steps"
              checked={!!s.admins_need_2fa}
              disabled={disabled}
              onChange={setTwoStep}
            >
              {s.admins_need_2fa ? 'Required' : 'Not required'}
            </SwitchField>
            <FormError>{twoStep.error}</FormError>
          </Setting>
        </>
      )}
    </section>
  )
}
