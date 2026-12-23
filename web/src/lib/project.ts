/** Where TimeCodin itself lives, whoever runs this server. */
export const REPO = 'https://github.com/davidamunga/timecodin'

type Contributor = { name: string; url: string; did: string }

/** Everyone who helped make TimeCodin, for the About page. If a change of
 * yours was merged, add yourself at the end. */
export const CONTRIBUTORS: Contributor[] = [
  {
    name: 'David Amunga',
    url: 'https://davidamunga.com',
    did: 'Built TimeCodin, maintains it, and runs timecodin.com',
  },
]
