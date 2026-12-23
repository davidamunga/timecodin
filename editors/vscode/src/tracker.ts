// The parts of the extension that do not need VS Code, so they can be tested
// with plain Node.

// RESEND_MS is how often an unchanged file is reported while you keep
// working in it. The server joins heartbeats into time when they are less
// than its idle timeout apart, so this must stay well under that.
export const RESEND_MS = 2 * 60 * 1000

export interface Activity {
  file: string
  write: boolean
  now: number
}

// Tracker decides which editor events become heartbeats: a save always does,
// switching to another file does, and staying in one file does once every
// RESEND_MS. Everything else in between is the same time and is dropped.
export class Tracker {
  private lastFile = ''
  private lastSent = 0

  shouldSend(a: Activity): boolean {
    return a.write || a.file !== this.lastFile || a.now - this.lastSent >= RESEND_MS
  }

  sent(a: Activity): void {
    this.lastFile = a.file
    this.lastSent = a.now
  }
}

// editorSlug names the editor for the dashboard from vscode.env.appName.
export function editorSlug(appName: string): string {
  const n = appName.toLowerCase()
  for (const [needle, slug] of [
    ['cursor', 'cursor'],
    ['windsurf', 'windsurf'],
    ['vscodium', 'vscodium'],
    ['positron', 'positron'],
    ['trae', 'trae'],
    ['kiro', 'kiro'],
    ['insiders', 'vscode-insiders'],
  ] as const) {
    if (n.includes(needle)) return slug
  }
  return 'vscode'
}

// trackable says whether a document is a file on disk worth reporting, not
// an output panel, a diff view or an unsaved buffer.
export function trackable(scheme: string, fileName: string): boolean {
  return scheme === 'file' && fileName !== '' && !fileName.endsWith('.git')
}

export interface Today {
  text: string
  total_seconds: number
  pending?: number
  dashboard?: string
}

// statusText is the status bar label for today's total.
export function statusText(t: Today): string {
  const secs = Math.max(0, Math.floor(t.total_seconds))
  const h = Math.floor(secs / 3600)
  const m = Math.floor((secs % 3600) / 60)
  return h > 0 ? `${h} hr${h === 1 ? '' : 's'} ${m} min${m === 1 ? '' : 's'}` : `${m} min${m === 1 ? '' : 's'}`
}

// candidates are the places to look for the timecodin program when it is
// not set in the settings. Editors started from the Dock do not see the
// shell's PATH, so the usual install folders are tried too.
export function candidates(home: string, platform: string, pathEnv: string): string[] {
  const exe = platform === 'win32' ? 'timecodin.exe' : 'timecodin'
  const sep = platform === 'win32' ? ';' : ':'
  const join = (...p: string[]) => p.join(platform === 'win32' ? '\\' : '/')
  const dirs = pathEnv.split(sep).filter(Boolean)
  dirs.push(join(home, '.timecodin', 'bin'), join(home, 'go', 'bin'), join(home, '.local', 'bin'))
  if (platform !== 'win32') dirs.push('/opt/homebrew/bin', '/usr/local/bin', '/usr/bin')
  return [...new Set(dirs)].map((d) => join(d, exe))
}

/** The page and code that `timecodin login -browser` prints, once it has. */
export function signInLink(out: string): { url: string; code: string } | undefined {
  const m = /(https?:\/\/\S+\/device\?code=([A-Z]{4}-[A-Z]{4}))/.exec(out)
  return m ? { url: m[1], code: m[2] } : undefined
}

/** A program from before private projects only prints how to use it. */
export function privateError(message: string): string {
  return message.startsWith('usage:') && !message.includes('timecodin private')
    ? 'your timecodin program is too old for private projects. Install the newest one, then try again.'
    : message
}
