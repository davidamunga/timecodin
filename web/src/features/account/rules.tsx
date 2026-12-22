import { useQuery } from '@tanstack/react-query'
import { useId, useMemo, useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { LinkButton } from '@/components/base/buttons/link-button'
import { InputBase } from '@/components/base/input/input'
import { Radio, RadioGroup } from '@/components/base/radio/radio'
import { LinesSkeleton } from '../../components/loading'
import { FormError, LoadError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api, type Rule, type RuleKind } from '../../lib/api'
import { plural } from '../../lib/format'
import { rulesQuery, timeKeys } from '../../lib/queries'

/** The same matching the server does for project names, for a live preview. */
function projectMatcher(pattern: string) {
  const body = pattern
    .trim()
    .split('')
    .map((c) => (c === '*' ? '.*' : c === '?' ? '.' : c.replace(/[.+^${}()|[\]\\]/g, '\\$&')))
    .join('')
  return new RegExp(`^${body}$`, 'i')
}

const KINDS: { kind: RuleKind; label: string; hint: string }[] = [
  {
    kind: 'rename',
    label: 'Rename or merge',
    hint: 'Show a project under another name. Point several at one name to merge them.',
  },
  {
    kind: 'ignore_project',
    label: 'Hide a project',
    hint: 'Its time stops counting anywhere: charts, goals, leaderboards.',
  },
  {
    kind: 'ignore_path',
    label: 'Hide files',
    hint: 'Time on matching files stops counting. Use * within a folder and ** across folders.',
  },
]

/** Rename, merge and hide rules. They change how time is shown, never the
 * stored data, so removing a rule brings everything back. */
export function ProjectRules() {
  const q = useQuery(rulesQuery)
  if (q.isError) return <LoadError what="your rules" error={q.error} onRetry={q.refetch} />
  if (!q.data) return <LinesSkeleton />
  const { rules, projects } = q.data
  const hidden = projects.filter((p) => p.hidden).length
  const renamed = projects.filter((p) => !p.hidden && p.shown !== p.name).length
  return (
    <>
      <AddRule projects={projects.map((p) => p.name)} />
      <Setting
        title="Your rules"
        about={
          hidden + renamed > 0
            ? `${plural(renamed, 'project name')} changed, ${hidden} hidden.`
            : rules.length > 0
              ? 'No tracked project matches yet.'
              : 'None yet. Names come straight from your editor.'
        }
      >
        {rules.length > 0 && <RuleList rules={rules} />}
      </Setting>
    </>
  )
}

function AddRule({ projects }: { projects: string[] }) {
  const projectsId = useId()
  const [kind, setKind] = useState<RuleKind>('rename')
  const [match, setMatch] = useState('')
  const [target, setTarget] = useState('')
  const files = kind === 'ignore_path'
  const rename = kind === 'rename'
  const add = useAction(() => api.addRule({ kind, match: match.trim(), target: rename ? target.trim() : undefined }), {
    onSuccess: () => {
      setMatch('')
      setTarget('')
    },
    refresh: timeKeys,
  })
  return (
    <Setting
      title="Add a rule"
      about={`${KINDS.find((k) => k.kind === kind)?.hint} Rules apply to all your history and never change the stored data.`}
    >
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          add.run()
        }}
      >
        <RadioGroup
          aria-label="Rule type"
          value={kind}
          onChange={(k) => setKind(k as RuleKind)}
          className="flex-row flex-wrap gap-x-5"
        >
          {KINDS.map((k) => (
            <Radio key={k.kind} value={k.kind}>
              {k.label}
            </Radio>
          ))}
        </RadioGroup>
        <InputBase
          value={match}
          onChange={(e) => setMatch(e.currentTarget.value)}
          placeholder={files ? 'node_modules/  or  **/*.lock' : 'timecodin-*'}
          aria-label={files ? 'File pattern' : 'Project name or pattern'}
          list={files ? undefined : projectsId}
        />
        <datalist id={projectsId}>
          {projects.map((p) => (
            <option key={p} value={p} />
          ))}
        </datalist>
        {rename && (
          <InputBase
            value={target}
            onChange={(e) => setTarget(e.currentTarget.value)}
            placeholder="Show as"
            aria-label="New project name"
          />
        )}
        {!files && match.trim() && <Matches projects={projects} pattern={match} />}
        <div className="actions">
          <Button type="submit" variant="secondary" disabled={add.busy || !match.trim() || (rename && !target.trim())}>
            Add rule
          </Button>
          <FormError>{add.error}</FormError>
        </div>
      </form>
    </Setting>
  )
}

/** Which of your projects a pattern would catch, as you type it. */
function Matches({ projects, pattern }: { projects: string[]; pattern: string }) {
  const hits = useMemo(() => {
    const re = projectMatcher(pattern)
    return projects.filter((p) => re.test(p))
  }, [projects, pattern])
  const more = hits.length - 6
  return (
    <p aria-live="polite">
      {hits.length === 0
        ? 'Matches none of your projects yet.'
        : `Matches ${hits.slice(0, 6).join(', ')}${more > 0 ? ` and ${more} more` : ''}.`}
    </p>
  )
}

function RuleList({ rules }: { rules: Rule[] }) {
  const remove = useAction(api.deleteRule, { refresh: timeKeys })
  return (
    <>
      <ul className="goal-list rule-list">
        {rules.map((r) => (
          <li key={r.id}>
            <span>
              <RuleText rule={r} />
            </span>
            <LinkButton
              variant="secondary"
              size="small"
              aria-label={`Remove the rule for ${r.match}`}
              disabled={remove.busy}
              onClick={() => remove.run(r.id)}
            >
              Remove
            </LinkButton>
          </li>
        ))}
      </ul>
      <FormError>{remove.error}</FormError>
    </>
  )
}

function RuleText({ rule: r }: { rule: Rule }) {
  if (r.kind === 'rename')
    return (
      <>
        <code>{r.match}</code> shows as <b>{r.target}</b>
      </>
    )
  return (
    <>
      {r.kind === 'ignore_project' ? 'Hide project' : 'Hide files'} <code>{r.match}</code>
    </>
  )
}
