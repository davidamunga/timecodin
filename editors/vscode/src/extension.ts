import { execFile, spawn } from 'node:child_process'
import { accessSync, constants } from 'node:fs'
import { homedir } from 'node:os'
import { dirname } from 'node:path'
import * as vscode from 'vscode'
import {
  candidates,
  editorSlug,
  privateError,
  signInLink,
  statusText,
  type Today,
  Tracker,
  trackable,
} from './tracker.ts'

const STATUS_EVERY_MS = 2 * 60 * 1000
const INSTALL_URL = 'https://github.com/davidamunga/timecodin#connect-your-editor'

let log: vscode.OutputChannel
let status: vscode.StatusBarItem
let binary: string | undefined
let paused = false
let dashboard = ''
let plugin = ''
let warnedMissing = false
const tracker = new Tracker()

export function activate(ctx: vscode.ExtensionContext): void {
  log = vscode.window.createOutputChannel('TimeCodin')
  status = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 1)
  status.command = 'timecodin.openDashboard'
  status.name = 'TimeCodin'
  const version = String(ctx.extension.packageJSON.version ?? '0.0.0')
  plugin = `${editorSlug(vscode.env.appName)}/${vscode.version} timecodin-vscode/${version}`
  paused = ctx.globalState.get<boolean>('paused', false)

  ctx.subscriptions.push(
    log,
    status,
    vscode.commands.registerCommand('timecodin.login', () => login()),
    vscode.commands.registerCommand('timecodin.openDashboard', () => openDashboard()),
    vscode.commands.registerCommand('timecodin.showLog', () => log.show()),
    vscode.commands.registerCommand('timecodin.makePrivate', () => setPrivate('on')),
    vscode.commands.registerCommand('timecodin.makePublic', () => setPrivate('off')),
    vscode.commands.registerCommand('timecodin.toggle', async () => {
      paused = !paused
      await ctx.globalState.update('paused', paused)
      vscode.window.showInformationMessage(paused ? 'TimeCodin is paused.' : 'TimeCodin is tracking again.')
      refreshStatus()
    }),
    vscode.workspace.onDidChangeConfiguration((e) => {
      if (e.affectsConfiguration('timecodin')) {
        binary = undefined
        warnedMissing = false
        refreshStatus()
      }
    }),
    vscode.workspace.onDidChangeTextDocument((e) => {
      if (e.contentChanges.length > 0 && e.document === vscode.window.activeTextEditor?.document) {
        activity(e.document, false)
      }
    }),
    vscode.workspace.onDidSaveTextDocument((doc) => activity(doc, true)),
    vscode.window.onDidChangeActiveTextEditor((ed) => ed && activity(ed.document, false)),
    vscode.window.onDidChangeTextEditorSelection((e) => {
      if (e.kind !== undefined) activity(e.textEditor.document, false) // a click or key press, not a programmatic move
    }),
  )

  const timer = setInterval(refreshStatus, STATUS_EVERY_MS)
  ctx.subscriptions.push({ dispose: () => clearInterval(timer) })
  run(['heartbeat', '-sync']).catch(() => {}) // send what queued up while the editor was closed
  refreshStatus()
}

export function deactivate(): void {}

function activity(doc: vscode.TextDocument, write: boolean): void {
  if (paused || !trackable(doc.uri.scheme, doc.fileName)) return
  const a = { file: doc.fileName, write, now: Date.now() }
  if (!tracker.shouldSend(a)) return
  tracker.sent(a)

  const args = ['heartbeat', '-entity', doc.fileName, '-plugin', plugin]
  if (write) args.push('-write')
  if (vscode.workspace.getConfiguration('timecodin').get<boolean>('hideFileNames', false)) args.push('-hide-file-names')
  const editor = vscode.window.activeTextEditor
  if (editor?.document === doc) {
    const pos = editor.selection.active
    args.push('-lineno', String(pos.line + 1), '-cursorpos', String(pos.character + 1))
  }
  args.push('-lines', String(doc.lineCount))
  if (vscode.debug.activeDebugSession) args.push('-category', 'debugging')
  const lang = languageName(doc.languageId)
  if (lang) args.push('-language', lang)

  run(args).catch((err: Error) => log.appendLine(`heartbeat: ${err.message}`))
}

// languageName keeps the editor's language where the file name would guess
// wrong, and leaves the rest to timecodin, which names them by extension.
function languageName(id: string): string {
  const known: Record<string, string> = {
    typescriptreact: 'TSX',
    javascriptreact: 'JavaScript',
    dockerfile: 'Docker',
    shellscript: 'Bash',
    jsonc: 'JSON',
    plaintext: '',
  }
  return known[id] ?? ''
}

async function refreshStatus(): Promise<void> {
  const show = vscode.workspace.getConfiguration('timecodin').get<boolean>('statusBar', true)
  if (!show) {
    status.hide()
    return
  }
  if (paused) {
    status.text = '$(debug-pause) TimeCodin paused'
    status.tooltip = 'Tracking is paused. Run "TimeCodin: Pause or Resume Tracking" to resume.'
    status.show()
    return
  }
  try {
    const t = JSON.parse(await run(['today', '-json'])) as Today
    dashboard = t.dashboard ?? dashboard
    status.text = `$(clock) ${statusText(t)}`
    status.tooltip = t.pending
      ? `TimeCodin: today's coding time. ${t.pending} heartbeats waiting to be sent.`
      : "TimeCodin: today's coding time. Click to open the dashboard."
  } catch (err) {
    const msg = (err as Error).message
    status.text = '$(clock) TimeCodin'
    status.tooltip =
      msg.includes('timecodin login') || msg.includes('refused')
        ? 'Not signed in. Click to sign in.'
        : `TimeCodin: ${msg}`
    if (msg.includes('timecodin login') || msg.includes('refused')) status.command = 'timecodin.login'
    log.appendLine(`today: ${msg}`)
  }
  status.show()
}

async function login(): Promise<void> {
  const server = await vscode.window.showInputBox({
    title: 'TimeCodin: server address',
    prompt: 'Where your TimeCodin server runs',
    value: dashboard || 'http://localhost:8080',
    ignoreFocusOut: true,
  })
  if (!server) return
  const how = await vscode.window.showQuickPick(
    [
      {
        label: 'Sign in with the browser',
        description: 'recommended',
        detail: 'Allow this computer on the TimeCodin site. It gets a key of its own.',
        browser: true,
      },
      { label: 'Paste an API key', detail: 'For servers that don’t offer browser sign-in.', browser: false },
    ],
    { title: 'TimeCodin: sign in', ignoreFocusOut: true },
  )
  if (!how) return
  try {
    let out: string
    if (how.browser) {
      out = await browserLogin(server)
    } else {
      const key = await vscode.window.showInputBox({
        title: 'TimeCodin: API key',
        prompt: 'From your account page in the TimeCodin dashboard',
        password: true,
        ignoreFocusOut: true,
      })
      if (!key) return
      // The key goes in on standard input, not as an argument, so other
      // programs listing processes never see it.
      out = await run(['login', '-server', server, '-paste'], `${key}\n`)
    }
    log.appendLine(out.trim())
    status.command = 'timecodin.openDashboard'
    vscode.window.showInformationMessage('TimeCodin is connected. Your coding time will show in the status bar.')
    refreshStatus()
  } catch (err) {
    if ((err as Error).message !== 'cancelled') vscode.window.showErrorMessage(`TimeCodin: ${(err as Error).message}`)
  }
}

// browserLogin runs `timecodin login -browser`, opens the page it names, and
// waits while the person allows this computer there.
function browserLogin(server: string): Promise<string> {
  const exe = findBinary()
  if (!exe) return run([]) // shows the "not found" warning
  return Promise.resolve(
    vscode.window.withProgress(
      { location: vscode.ProgressLocation.Notification, title: 'TimeCodin', cancellable: true },
      (progress, cancel) =>
        new Promise<string>((resolve, reject) => {
          progress.report({ message: 'Starting sign-in…' })
          const child = spawn(exe, ['login', '-server', server, '-browser'], { windowsHide: true })
          let out = ''
          let errOut = ''
          let opened = false
          child.stdout.on('data', (b: Buffer) => {
            out += b.toString()
            const link = signInLink(out)
            if (link && !opened) {
              opened = true
              progress.report({ message: `Allow this computer in your browser. It shows the code ${link.code}.` })
              vscode.env.openExternal(vscode.Uri.parse(link.url))
            }
          })
          child.stderr.on('data', (b: Buffer) => (errOut += b.toString()))
          cancel.onCancellationRequested(() => {
            child.kill()
            reject(new Error('cancelled'))
          })
          child.on('error', reject)
          child.on('close', (code) => {
            if (code === 0) resolve(out)
            else reject(new Error(errOut.replace(/^error:\s*/, '').trim() || `timecodin login stopped (${code})`))
          })
        }),
    ),
  )
}

// setPrivate keeps the open file's project, or else the first open folder's,
// from being named to the server, or allows it again.
async function setPrivate(to: 'on' | 'off'): Promise<void> {
  const doc = vscode.window.activeTextEditor?.document
  const folder =
    doc && trackable(doc.uri.scheme, doc.fileName)
      ? dirname(doc.fileName)
      : vscode.workspace.workspaceFolders?.find((f) => f.uri.scheme === 'file')?.uri.fsPath
  if (!folder) {
    vscode.window.showErrorMessage('TimeCodin: open a file or folder of the project first.')
    return
  }
  try {
    const out = (await run(['private', to, folder])).trim().replace(/\s*\n/g, ' ')
    log.appendLine(out)
    vscode.window.showInformationMessage(`TimeCodin: ${out}`)
  } catch (err) {
    vscode.window.showErrorMessage(`TimeCodin: ${privateError((err as Error).message)}`)
  }
}

async function openDashboard(): Promise<void> {
  if (!dashboard) await refreshStatus()
  if (dashboard) vscode.env.openExternal(vscode.Uri.parse(dashboard))
  else login()
}

// run calls the timecodin program and returns what it printed. Its error
// output becomes the error message. input, if given, is its standard input.
function run(args: string[], input?: string): Promise<string> {
  const exe = findBinary()
  if (!exe) {
    if (!warnedMissing) {
      warnedMissing = true
      vscode.window
        .showWarningMessage(
          'TimeCodin needs the timecodin program, which was not found.',
          'How to install',
          'Set the path',
        )
        .then((pick) => {
          if (pick === 'How to install') vscode.env.openExternal(vscode.Uri.parse(INSTALL_URL))
          if (pick === 'Set the path')
            vscode.commands.executeCommand('workbench.action.openSettings', 'timecodin.binaryPath')
        })
    }
    return Promise.reject(new Error('the timecodin program was not found'))
  }
  return new Promise((resolve, reject) => {
    // So that today begins at this computer's midnight.
    const env = { ...process.env, TIMECODIN_TIMEZONE: Intl.DateTimeFormat().resolvedOptions().timeZone }
    const child = execFile(exe, args, { timeout: 15_000, windowsHide: true, env }, (err, stdout, stderr) => {
      if (err) reject(new Error(stderr.replace(/^error:\s*/, '').trim() || err.message))
      else resolve(stdout)
    })
    child.stdin?.end(input ?? '')
  })
}

function findBinary(): string | undefined {
  if (binary) return binary
  const set = vscode.workspace.getConfiguration('timecodin').get<string>('binaryPath', '').trim()
  const list = set ? [set] : candidates(homedir(), process.platform, process.env.PATH ?? '')
  for (const p of list) {
    try {
      accessSync(p, constants.X_OK)
      binary = p
      log.appendLine(`using ${p}`)
      return p
    } catch {
      // try the next place
    }
  }
  return undefined
}
