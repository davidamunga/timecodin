import { useState } from 'react'
import { Avatar, type AvatarProps } from '@/components/base/avatar/avatar'
import { patternUrl } from '../lib/pattern'

/** Someone's picture: the one from their sign-in when there is a version of
 * it to show and it loads, otherwise one drawn from their username. It always stands beside
 * their name, so it says nothing to a screen reader. */
export function PersonAvatar({
  username,
  version,
  ...rest
}: { username: string; version?: number } & Pick<AvatarProps, 'size' | 'className'>) {
  const [failed, setFailed] = useState<string>()
  const own = version && `/api/public/users/${encodeURIComponent(username)}/avatar?v=${version}`
  const src = own && own !== failed ? own : patternUrl(username)
  // The picture's own error doesn't bubble, so it is caught on the way down.
  return <Avatar src={src} alt="" onErrorCapture={() => own && setFailed(own)} {...rest} />
}
