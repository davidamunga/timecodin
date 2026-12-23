import { Check } from 'lucide-react'
import type { ReactNode } from 'react'
import { AuthPage } from '../../components/ui/auth-page'

export type StepNo = 1 | 2 | 3
const STEPS = ['You', 'Connect', 'Code'] as const

type Props = {
  step: StepNo
  /** The step that was finished while they watched: its tick draws itself. */
  fresh?: StepNo
  done: boolean[]
  title: ReactNode
  intro: ReactNode
  children?: ReactNode
}

/** One step of the setup wizard, under a line that shows how far it is. */
export function StepPage({ step, fresh, done, title, intro, children }: Props) {
  return (
    <AuthPage
      wide
      focusTitle
      title={title}
      intro={intro}
      above={
        <ol className="wizard-steps" aria-label="Setup">
          {STEPS.map((name, i) => (
            <li
              key={name}
              aria-current={i + 1 === step ? 'step' : undefined}
              data-done={done[i] || undefined}
              data-fresh={i + 1 === fresh || undefined}
            >
              {name}
              {done[i] && <Check size={13} strokeWidth={2.5} role="img" aria-label="done" />}
            </li>
          ))}
        </ol>
      }
    >
      {children}
    </AuthPage>
  )
}
