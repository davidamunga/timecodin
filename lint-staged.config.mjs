// What the pre-commit hook does to the files in a commit: format them, and
// refuse what can't be fixed. Tests and types are left to `pnpm check`.
const biome = 'node_modules/.bin/biome check --write --error-on-warnings --no-errors-on-unmatched'
const code = '*.{ts,tsx,js,mjs,json,css}'

export default {
  '*.go': 'gofmt -w',
  [`{web,scripts}/**/${code}`]: `web/${biome}`,
  [`editors/vscode/**/${code}`]: `editors/vscode/${biome}`,
}
