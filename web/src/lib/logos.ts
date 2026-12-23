/** What a name stands for: the same word can be a language and an editor. */
export type LogoKind = 'language' | 'editor' | 'system' | 'agent'

/** Files in src/logos whose name isn't the lower-case name itself. */
const LANGUAGES: Record<string, string> = {
  'c++': 'cplusplus',
  'c#': 'csharp',
  'common lisp': 'commonlisp',
  css: 'css3',
  dockerfile: 'docker',
  'emacs lisp': 'emacs',
  'f#': 'fsharp',
  fish: 'fishshell',
  gdscript: 'godot',
  'git config': 'git',
  glsl: 'opengl',
  hcl: 'terraform',
  html: 'html5',
  'html (erb)': 'ruby',
  'jupyter notebook': 'jupyter',
  jsx: 'react',
  makefile: 'make',
  nix: 'nixos',
  'objective-c': 'objectivec',
  'objective-c++': 'objectivec',
  pascal: 'delphi',
  scss: 'sass',
  sh: 'bash',
  shell: 'bash',
  'shell script': 'bash',
  sql: 'database',
  tex: 'latex',
  tsx: 'react',
  viml: 'vim',
  'vim script': 'vim',
  'visual basic': 'visualbasic',
  'visual basic .net': 'visualbasic',
  vue: 'vuejs',
  'vue.js': 'vuejs',
}

/** Editors call themselves by a short word: its file, and its real name. */
const EDITORS: Record<string, [logo: string, name: string]> = {
  androidstudio: ['androidstudio', 'Android Studio'],
  clion: ['clion', 'CLion'],
  cursor: ['cursor', 'Cursor'],
  datagrip: ['datagrip', 'DataGrip'],
  eclipse: ['eclipse', 'Eclipse'],
  emacs: ['emacs', 'Emacs'],
  goland: ['goland', 'GoLand'],
  helix: ['helix', 'Helix'],
  idea: ['intellij', 'IntelliJ IDEA'],
  intellij: ['intellij', 'IntelliJ IDEA'],
  intellijidea: ['intellij', 'IntelliJ IDEA'],
  jetbrains: ['jetbrains', 'JetBrains'],
  jupyter: ['jupyter', 'Jupyter'],
  kiro: ['window', 'Kiro'],
  neovim: ['neovim', 'Neovim'],
  netbeans: ['netbeans', 'NetBeans'],
  notepadplusplus: ['notepadplusplus', 'Notepad++'],
  phpstorm: ['phpstorm', 'PhpStorm'],
  positron: ['window', 'Positron'],
  pycharm: ['pycharm', 'PyCharm'],
  rider: ['rider', 'Rider'],
  rstudio: ['rstudio', 'RStudio'],
  rubymine: ['rubymine', 'RubyMine'],
  rustrover: ['jetbrains', 'RustRover'],
  spyder: ['spyder', 'Spyder'],
  sublime: ['sublimetext', 'Sublime Text'],
  sublimetext: ['sublimetext', 'Sublime Text'],
  trae: ['trae', 'Trae'],
  vim: ['vim', 'Vim'],
  visualstudio: ['visualstudio', 'Visual Studio'],
  vscode: ['vscode', 'VS Code'],
  vscodeinsiders: ['vscode', 'VS Code Insiders'],
  vscodium: ['vscodium', 'VSCodium'],
  webstorm: ['webstorm', 'WebStorm'],
  windsurf: ['windsurf', 'Windsurf'],
  xcode: ['xcode', 'Xcode'],
  zed: ['zedindustries', 'Zed'],
}

const SYSTEMS: Record<string, string> = {
  mac: 'apple',
  darwin: 'apple',
  macos: 'apple',
  linux: 'linux',
  wsl: 'linux',
  windows: 'windows11',
}

/** An agent or a model, by a word in its name. */
const AGENTS: [word: string, logo: string][] = [
  ['claude', 'claude'],
  ['gemini', 'googlegemini'],
  ['copilot', 'githubcopilot'],
  ['cursor', 'cursor'],
  ['windsurf', 'windsurf'],
  ['opencode', 'opencode'],
]

const FALLBACK: Record<LogoKind, string> = { language: 'file', editor: 'window', system: 'laptop', agent: 'window' }

const editor = (name: string) => {
  const key = name.toLowerCase().replace(/[^a-z0-9]/g, '')
  return Object.hasOwn(EDITORS, key) ? EDITORS[key] : undefined
}

/** The names of the logo files to try, best first. */
export function logoNames(kind: LogoKind, name: string): string[] {
  const key = name.toLowerCase()
  const own = (map: Record<string, string>) => (Object.hasOwn(map, key) ? map[key] : key)
  const found = {
    language: () => own(LANGUAGES),
    editor: () => editor(name)?.[0],
    system: () => own(SYSTEMS),
    agent: () => AGENTS.find(([word]) => key.includes(word))?.[1],
  }[kind]()
  return found ? [found, FALLBACK[kind]] : [FALLBACK[kind]]
}

/** "vscode" -> "VS Code". A name we don't know stays as it is. */
export const editorName = (name: string) => editor(name)?.[1] ?? name
