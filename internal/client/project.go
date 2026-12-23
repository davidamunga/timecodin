package client

import (
	"os"
	"path/filepath"
	"strings"
)

// projectFiles name a project when placed in a folder, the first line
// being the name. TimeCodin's own comes first; WakaTime's works too.
var projectFiles = []string{".timecodin-project", ".wakatime-project"}

// projectFile reads the name from a project file in dir, or "".
func projectFile(dir string) string {
	for _, name := range projectFiles {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			if line := strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0]); line != "" {
				return line
			}
		}
	}
	return ""
}

// Place is what the server is told about where someone works.
type Place struct {
	Project, Branch string
	File            string // inside the project, with forward slashes
	Private         bool
}

// hidden stands in for the file of a private project.
const hidden = "HIDDEN"

// Locate says what to send about a file. A private project gets its made-up
// name and nothing else. An error means the list of private projects can't
// be read; the place is then empty, so that no real name gets out.
func Locate(file string) (Place, error) {
	f := find(filepath.Dir(file))
	private, err := loadPrivate()
	if err != nil {
		return Place{File: hidden, Private: true}, err
	}
	if _, name := private.match(f); name != "" {
		return Place{Project: name, File: hidden, Private: true}, nil
	}
	p := Place{Project: f.project, Branch: f.branch, File: filepath.Base(file)}
	if rel, err := filepath.Rel(f.top, file); err == nil && filepath.IsLocal(rel) {
		p.File = filepath.ToSlash(rel)
	}
	return p, nil
}

// Project names the project a folder belongs to, and its branch, the way
// the server may know them: see Locate.
func Project(dir string) (project, branch string) {
	p, _ := Locate(filepath.Join(dir, "x"))
	return p.Project, p.Branch
}

// found is a folder's project as it is on this computer.
type found struct {
	project, branch string
	dir             string // the folder itself
	top             string // the project's folder, which files are named from
	// The same two in the main repository, when dir is in a git worktree.
	mainDir, mainTop string
}

// find looks for the closest project file at or above the folder (up to the
// repository root), else takes the repository root's name, else the folder's
// own name. It reads the branch from git's HEAD, without running git.
func find(dir string) found {
	dir = filepath.Clean(dir)
	root, main, gitDir, named, namedAt := "", "", "", "", ""
	for d := dir; ; d = filepath.Dir(d) {
		if named == "" {
			if named = projectFile(d); named != "" {
				namedAt = d
			}
		}
		p := filepath.Join(d, ".git")
		if fi, err := os.Stat(p); err == nil {
			root, main, gitDir = d, d, p
			if !fi.IsDir() {
				// A worktree or submodule: ".git" names the real git dir.
				if b, err := os.ReadFile(p); err == nil {
					if g, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: "); ok {
						g = filepath.FromSlash(g)
						if !filepath.IsAbs(g) {
							g = filepath.Join(d, g)
						}
						gitDir = g
						// .../repo/.git/worktrees/name: the project is "repo".
						if i := strings.Index(g, string(filepath.Separator)+".git"+string(filepath.Separator)+"worktrees"); i > 0 {
							main = g[:i]
						}
					}
				}
			}
			break
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	f := found{project: named, dir: dir, top: namedAt}
	if root == "" {
		if named == "" {
			f.project, f.top = filepath.Base(dir), dir
		}
		f.mainDir, f.mainTop = f.dir, f.top
		return f
	}
	if named == "" {
		f.top = root
		if f.project = projectFile(main); f.project == "" {
			f.project = filepath.Base(main)
		}
	}
	inMain := func(p string) string {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return p
		}
		return filepath.Join(main, rel)
	}
	f.mainDir, f.mainTop = inMain(f.dir), inMain(f.top)
	if b, err := os.ReadFile(filepath.Join(gitDir, "HEAD")); err == nil {
		f.branch, _ = strings.CutPrefix(strings.TrimSpace(string(b)), "ref: refs/heads/")
		if len(f.branch) == 40 && !strings.Contains(f.branch, "/") {
			f.branch = "" // a detached HEAD: a commit, not a branch
		}
	}
	return f
}
