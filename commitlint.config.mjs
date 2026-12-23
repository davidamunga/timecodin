// The rules for commit messages and pull request titles. CONTRIBUTING.md
// explains them, so change both together.
const types = ['feat', 'fix', 'perf', 'refactor', 'docs', 'test', 'build', 'ci', 'chore', 'revert']
const scopes = ['server', 'web', 'cli', 'vscode', 'deploy', 'deps', 'release']

export default {
  extends: ['@commitlint/config-conventional'],
  rules: {
    'type-enum': [2, 'always', types],
    'scope-enum': [2, 'always', scopes],
    'header-max-length': [2, 'always', 72],
    // Links and error messages don't always fit on a line.
    'body-max-line-length': [0],
    'footer-max-line-length': [0],
  },
  // GitHub makes these itself, from release.yml.
  ignores: [(message) => /^Release v\d+\.\d+\.\d+( \(#\d+\))?\s*$/.test(message.split('\n')[0])],
  helpUrl: 'https://github.com/davidamunga/timecodin/blob/main/CONTRIBUTING.md#commit-messages',
}
