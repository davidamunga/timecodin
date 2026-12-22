import { Button } from '@/components/base/buttons/button'
import { useCopy } from '../../hooks/use-copy'

export function CopyButton({
  text,
  label = 'Copy',
  onCopied,
}: {
  text: string
  label?: string
  onCopied?: () => void
}) {
  const { copy, copied, failed } = useCopy()
  return (
    <>
      <Button variant="secondary" size="small" onClick={async () => (await copy(text)) && onCopied?.()}>
        {copied ? 'Copied' : label}
      </Button>
      <span role="status" className={failed ? 'field-error' : 'sr-only'}>
        {failed ? 'Couldn’t copy. Select it and copy it yourself.' : copied ? 'Copied' : ''}
      </span>
    </>
  )
}
