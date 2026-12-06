package secretsink

import (
	"os"
	"path/filepath"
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
	for _, part := range strings.Split(path, string(filepath.Separator)) {
		if part == ".." {
			return refuse(CodePathUnsafe, "sink path must not contain .. components")
		}
	}
	return nil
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
	abs := raw
	if !filepath.IsAbs(abs) {
		wd, err := os.Getwd()
		if err != nil {
			return Resolved{}, refuse(CodePathUnsafe, "cannot resolve cwd")
		}
		if err := refuseDotDotComponents(wd); err != nil {
			return Resolved{}, err
		}
		abs = filepath.Join(wd, abs)
	}
	if err := refuseDotDotComponents(abs); err != nil {
		return Resolved{}, err
	}
	abs = filepath.Clean(abs)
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
	// Must 3: canonical existing parent — EvalSymlinks so macOS /var→/private/var
	// (and similar) become a no-symlink walk target for dirfd openat.
	canonParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return Resolved{}, refuse(CodePathUnsafe, "cannot canonicalize sink parent")
	}
	if err := refuseDotDotComponents(canonParent); err != nil {
		return Resolved{}, err
	}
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
