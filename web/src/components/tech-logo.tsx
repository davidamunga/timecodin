import { type LogoKind, logoNames } from '../lib/logos'
import { WithIcon } from './with-icon'

const files = (all: Record<string, string>) =>
  new Map(Object.entries(all).map(([path, url]) => [path.slice(path.lastIndexOf('/') + 1, -'.svg'.length), url]))

// Files of their own, so that a page fetches only the logos it shows.
const COLOR = files(
  import.meta.glob('../logos/color/*.svg', { eager: true, query: '?url&no-inline', import: 'default' }),
)
const MONO = files(import.meta.glob('../logos/mono/*.svg', { eager: true, query: '?url&no-inline', import: 'default' }))

/** A small logo beside a name that already says what it is. */
export function TechLogo({ kind, name }: { kind: LogoKind; name: string }) {
  for (const file of logoNames(kind, name)) {
    const color = COLOR.get(file)
    if (color) return <img className="tech-logo" src={color} alt="" width={16} height={16} />
    const mono = MONO.get(file)
    if (mono) return <span className="tech-logo tech-logo-mono" style={{ maskImage: `url("${mono}")` }} aria-hidden />
  }
  return null
}

/** A language as it is shown everywhere: its logo, then its name. */
export const Language = ({ name }: { name: string }) => (
  <span className="with-logo">
    <WithIcon icon={<TechLogo kind="language" name={name} />} name={name} />
  </span>
)

/** A coding agent or its model: the maker's logo, then its name. */
export const Agent = ({ name }: { name: string }) => (
  <span className="with-logo">
    <TechLogo kind="agent" name={name} />
    {name}
  </span>
)
