import { Avatar, type AvatarProps } from '@/components/base/avatar/avatar'
import { patternUrl } from '../lib/pattern'

/** Someone's picture: the one from their sign-in when there is a version of
 * it to show, otherwise one drawn from their username. It always stands beside
 * their name, so it says nothing to a screen reader. */
export function PersonAvatar({
  username,
  version,
  ...rest
}: { username: string; version?: number } & Pick<AvatarProps, 'size' | 'className'>) {
  const src = version ? `/api/public/users/${encodeURIComponent(username)}/avatar?v=${version}` : patternUrl(username)
  return <Avatar src={src} alt="" {...rest} />
}
