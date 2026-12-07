package secretsink

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Resolved is a dest path split into absolute parent dir + basename after
// preflight (Must 3: canonical existing parent + basename).
type Resolved struct {
	AbsParent string
	Base      string
	AbsFile   string
}

func refuseDotDotComponents(path string) error {
	// Accept both `/` and `\` (Deny junction\.. collapse when Separator differs).
	norm := strings.ReplaceAll(path, `/`, string(filepath.Separator))
	norm = strings.ReplaceAll(norm, `\`, string(filepath.Separator))
	for _, part := range strings.Split(norm, string(filepath.Separator)) {
		if part == ".." {
			return refuse(CodePathUnsafe, "sink path must not contain .. components")
		}
	}
	return nil
}

// isWindowsDriveRelative reports bare X: and X:foo shapes (no rooted separator).
// Exact refuse — Deny treating drive-relative (incl. bare C: = cwd on volume) as
// rooted C:\… / cwd-join.
func isWindowsDriveRelative(path string) bool {
	norm := strings.ReplaceAll(path, `/`, `\`)
	if len(norm) < 2 || norm[1] != ':' {
		return false
	}
	d := norm[0]
	if !((d >= 'A' && d <= 'Z') || (d >= 'a' && d <= 'z')) {
		return false
	}
	rest := norm[2:]
	// Bare "C:" (rest empty) or "C:foo" (no leading \) — both drive-relative.
	return rest == "" || !strings.HasPrefix(rest, `\`)
}

// absoluteNoDotDotJoin absolutizes without letting Join/Clean erase ".." first
// (Deny junction\.. lexical collapse before component walk).
func absoluteNoDotDotJoin(raw string) (string, error) {
	if isWindowsDriveRelative(raw) {
		return "", refuse(CodePathUnsafe, "drive-relative path refused; require rooted volume path")
	}
	abs := raw
	if !filepath.IsAbs(abs) {
		wd, err := os.Getwd()
		if err != nil {
			return "", refuse(CodePathUnsafe, "cannot resolve cwd")
		}
		if err := refuseDotDotComponents(wd); err != nil {
			return "", err
		}
		abs = wd + string(filepath.Separator) + abs
	}
	if err := refuseDotDotComponents(abs); err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		// Deny filepath.Clean on Windows — would erase junction\.. before the
		// held component walk if a ".." refuse were ever skipped.
		return strings.ReplaceAll(abs, `/`, `\`), nil
	}
	return filepath.Clean(abs), nil
}

// ResolvePath absolutizes path without following symlinks for identity,
// requires an existing parent directory, and refuses worktree destinations.
func ResolvePath(raw string) (Resolved, error) {
	if strings.TrimSpace(raw) == "" {
		return Resolved{}, refuse(CodeInvalidArgs, "empty sink path")
	}
	if err := refuseDotDotComponents(raw); err != nil {
		return Resolved{}, err
	}
	abs, err := absoluteNoDotDotJoin(raw)
	if err != nil {
		return Resolved{}, err
	}
	if abs == string(filepath.Separator) || abs == "." {
		return Resolved{}, refuse(CodePathUnsafe, "sink path must not be filesystem root")
	}
	base := filepath.Base(abs)
	parent := filepath.Dir(abs)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return Resolved{}, refuse(CodePathUnsafe, "sink basename missing")
	}
	if strings.HasPrefix(base, TempPrefix) {
		return Resolved{}, refuse(CodePathUnsafe, "sink basename reserved for temp prefix")
	}
	fi, err := os.Lstat(parent)
	if err != nil {
		return Resolved{}, refuse(CodePathUnsafe, "sink parent does not exist")
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return Resolved{}, refuse(CodePathSymlink, "sink parent is a symlink")
	}
	if !fi.IsDir() {
		return Resolved{}, refuse(CodePathUnsafe, "sink parent is not a directory")
	}
	canonParent := parent
	if runtime.GOOS != "windows" {
		// Unix: EvalSymlinks so macOS /var→/private/var becomes a no-symlink walk
		// target for dirfd openat.
		canonParent, err = filepath.EvalSymlinks(parent)
		if err != nil {
			return Resolved{}, refuse(CodePathUnsafe, "cannot canonicalize sink parent")
		}
		if err := refuseDotDotComponents(canonParent); err != nil {
			return Resolved{}, err
		}
	}
	// Windows: Deny EvalSymlinks (follows junctions) — openSinkDirWalk validates
	// reparse components on the held walk (Deny Clean/Eval collapse before walk).
	absFile := filepath.Join(canonParent, base)
	if err := refuseWorktree(absFile); err != nil {
		return Resolved{}, err
	}
	return Resolved{AbsParent: canonParent, Base: base, AbsFile: absFile}, nil
}

// refuseWorktree Deny publishing into a git worktree (ancestor `.git`).
func refuseWorktree(absFile string) error {
	dir := filepath.Dir(absFile)
	for {
		gitPath := filepath.Join(dir, ".git")
		if _, err := os.Lstat(gitPath); err == nil {
			return refuse(CodeWorktreeDenied, "file sink inside git worktree denied in v1")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
}
