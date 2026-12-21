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

// Project names the project a folder belongs to: the closest project file
// at or above the folder (up to the repository root), else the repository
// root's name, else the folder's own name. It also reads the branch from
// git's HEAD, without running git.
func Project(dir string) (project, branch string) {
	root, gitDir, named := "", "", ""
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if named == "" {
			named = projectFile(d)
		}
		p := filepath.Join(d, ".git")
		if fi, err := os.Stat(p); err == nil {
			root, gitDir = d, p
			if !fi.IsDir() {
				// A worktree or submodule: ".git" names the real git dir.
				if b, err := os.ReadFile(p); err == nil {
					if g, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: "); ok {
						if !filepath.IsAbs(g) {
							g = filepath.Join(d, g)
						}
						gitDir = g
						// .../repo/.git/worktrees/name: the project is "repo".
						if i := strings.Index(g, string(filepath.Separator)+".git"+string(filepath.Separator)+"worktrees"); i > 0 {
							root = g[:i]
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
	if root == "" {
		if named != "" {
			return named, ""
		}
		return filepath.Base(filepath.Clean(dir)), ""
	}
	project = filepath.Base(root)
	if named == "" {
		named = projectFile(root) // a worktree's main repository
	}
	if named != "" {
		project = named
	}
	if b, err := os.ReadFile(filepath.Join(gitDir, "HEAD")); err == nil {
		branch, _ = strings.CutPrefix(strings.TrimSpace(string(b)), "ref: refs/heads/")
		if len(branch) == 40 && !strings.Contains(branch, "/") {
			branch = "" // a detached HEAD: a commit, not a branch
		}
	}
	return project, branch
}
