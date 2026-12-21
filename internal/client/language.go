package client

import (
	"path/filepath"
	"strings"
)

// byName and byExt name a file's language the way the dashboard shows it.
// Editors usually know better, so a plugin's --language wins over this.
var byName = map[string]string{
	"dockerfile": "Docker", "containerfile": "Docker", "makefile": "Makefile",
	"gnumakefile": "Makefile", "justfile": "Just", "cmakelists.txt": "CMake",
	"gemfile": "Ruby", "rakefile": "Ruby", "podfile": "Ruby", "vagrantfile": "Ruby",
	"go.mod": "Go", "go.sum": "Go", "cargo.toml": "TOML", "package.json": "JSON",
	".gitignore": "Git Config", ".gitattributes": "Git Config", ".env": "Shell",
	".bashrc": "Bash", ".zshrc": "Zsh", "build.gradle": "Gradle", "build.gradle.kts": "Kotlin",
}

var byExt = map[string]string{
	".go": "Go", ".rs": "Rust", ".c": "C", ".h": "C", ".cc": "C++", ".cpp": "C++",
	".cxx": "C++", ".hpp": "C++", ".hh": "C++", ".m": "Objective-C", ".mm": "Objective-C++",
	".swift": "Swift", ".kt": "Kotlin", ".kts": "Kotlin", ".java": "Java", ".scala": "Scala",
	".groovy": "Groovy", ".gradle": "Gradle", ".clj": "Clojure", ".cljs": "ClojureScript",
	".cs": "C#", ".fs": "F#", ".vb": "Visual Basic", ".py": "Python", ".pyi": "Python",
	".ipynb": "Jupyter", ".rb": "Ruby", ".erb": "HTML (ERB)", ".php": "PHP", ".pl": "Perl",
	".lua": "Lua", ".r": "R", ".jl": "Julia", ".dart": "Dart", ".ex": "Elixir", ".exs": "Elixir",
	".erl": "Erlang", ".hs": "Haskell", ".ml": "OCaml", ".elm": "Elm", ".zig": "Zig",
	".nim": "Nim", ".v": "V", ".sol": "Solidity", ".js": "JavaScript", ".mjs": "JavaScript",
	".cjs": "JavaScript", ".jsx": "JavaScript", ".ts": "TypeScript", ".mts": "TypeScript",
	".cts": "TypeScript", ".tsx": "TSX", ".vue": "Vue.js", ".svelte": "Svelte", ".astro": "Astro",
	".html": "HTML", ".htm": "HTML", ".css": "CSS", ".scss": "SCSS", ".sass": "Sass",
	".less": "LESS", ".json": "JSON", ".jsonc": "JSON", ".yaml": "YAML", ".yml": "YAML",
	".toml": "TOML", ".xml": "XML", ".ini": "INI", ".md": "Markdown", ".mdx": "MDX",
	".rst": "reStructuredText", ".tex": "TeX", ".txt": "Text", ".csv": "CSV", ".sql": "SQL",
	".graphql": "GraphQL", ".gql": "GraphQL", ".proto": "Protocol Buffer", ".sh": "Bash",
	".bash": "Bash", ".zsh": "Zsh", ".fish": "Fish", ".ps1": "PowerShell", ".bat": "Batchfile",
	".tf": "HCL", ".hcl": "HCL", ".nix": "Nix", ".prisma": "Prisma", ".vim": "VimL",
	".el": "Emacs Lisp", ".lisp": "Common Lisp", ".asm": "Assembly", ".s": "Assembly",
	".wasm": "WebAssembly", ".wat": "WebAssembly", ".gd": "GDScript", ".glsl": "GLSL",
}

// Language names a file's language from its name, or "" when unknown.
func Language(path string) string {
	base := strings.ToLower(filepath.Base(path))
	if l, ok := byName[base]; ok {
		return l
	}
	if strings.HasPrefix(base, "dockerfile.") || strings.HasSuffix(base, ".dockerfile") {
		return "Docker"
	}
	return byExt[strings.ToLower(filepath.Ext(base))]
}
