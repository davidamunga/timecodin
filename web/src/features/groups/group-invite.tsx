import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { CopyButton } from '../../components/ui/copy-button'
import { FormError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api, type Group } from '../../lib/api'
import { ask } from '../../lib/ask'

/** How others get in: a public group's address, or a private one's link. */
export function GroupInvite({ group }: { group: Group }) {
  const [link, setLink] = useState<string>()
  const make = useAction(() => api.newGroupLink(group.slug), {
    onSuccess: (r) => setLink(`${window.location.origin}/groups/join/${r.token}`),
  })
  if (!group.private) {
    const address = `${window.location.origin}/groups/${group.slug}`
    return (
      <Setting title="Invite people" about="Anyone with an account here can open this address and join.">
        <LinkText text={address} />
      </Setting>
    )
  }
  return (
    <Setting
      title="Invite link"
      about="Whoever has it can join, until you make a new one. It is shown once, so copy it now or make another later."
    >
      {link && <LinkText text={link} />}
      <Button
        variant="secondary"
        disabled={make.busy}
        onClick={async () => {
          if (
            await ask({
              title: 'Make a new link?',
              about: 'Any link you made before stops working.',
              yes: 'Make a new link',
            })
          )
            make.run()
        }}
      >
        Make a new link
      </Button>
      <FormError>{make.error}</FormError>
    </Setting>
  )
}

function LinkText({ text }: { text: string }) {
  return (
    <div className="invite-link">
      <code>{text}</code>
      <CopyButton key={text} text={text} />
    </div>
  )
}
