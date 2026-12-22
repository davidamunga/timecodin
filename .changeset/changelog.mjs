// How a changeset reads in CHANGELOG.md: its own words, with no commit hash.
// People see these notes in the dashboard when a new version is out.
export default {
  getReleaseLine: async (changeset) => {
    const [first, ...rest] = changeset.summary.trim().split('\n')
    if (/^[-*] /.test(first)) return [first, ...rest].join('\n') // already a list
    return [`- ${first}`, ...rest.map((l) => (l ? `  ${l}` : ''))].join('\n')
  },
  getDependencyReleaseLine: async () => '',
}
