import { useEffect, useRef, useState } from 'react'
import { AlertDialog } from '@/components/base/modal/modal'
import { type Question, setAskHandler } from '../lib/ask'

/** The one "are you sure?" dialog, opened with ask(). Mounted once, at the root. */
export function AskDialog() {
  const [open, setOpen] = useState(false)
  // Kept after an answer, so the words stay while the dialog fades out.
  const [question, setQuestion] = useState<Question>()
  const answer = useRef<((yes: boolean) => void) | null>(null)

  const settle = (yes: boolean) => {
    answer.current?.(yes)
    answer.current = null
  }

  useEffect(() => {
    setAskHandler((q) => {
      answer.current?.(false)
      setQuestion(q)
      setOpen(true)
      return new Promise((resolve) => (answer.current = resolve))
    })
    return () => setAskHandler(null)
  }, [])

  return (
    <AlertDialog
      isOpen={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (!next) settle(false)
      }}
      title={question?.title}
      description={question?.about}
      variant={question?.danger ? 'danger' : 'default'}
      icon={false}
      confirmLabel={question?.yes}
      onConfirm={() => settle(true)}
    />
  )
}
