package usersession

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/gotd/td/session"
	"golang.org/x/sys/unix"
)

// PathError carries an Exact refuse code.
type PathError struct {
	Code string
	Msg  string
}

func (e *PathError) Error() string {
	if e.Msg == "" {
		return e.Code
	}
	return e.Code + ": " + e.Msg
}

func pathRefuse(code, msg string) error {
	return &PathError{Code: code, Msg: msg}
}

// CodeOf returns Exact refuse code from PathError, or "".
func CodeOf(err error) string {
	var pe *PathError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

// Resolved is a verified session file path + parent directory.
type Resolved struct {
	AbsFile string
	AbsDir  string
	Base    string
}

// refuseDotDotComponents Deny ".." path segments before filepath.Clean/Abs.
// Clean collapses /symlink/../x lexically and never inspects the symlink
// component (no-follow walk bypass).
func refuseDotDotComponents(path string) error {
	for _, part := range strings.Split(path, string(filepath.Separator)) {
		if part == ".." {
			return pathRefuse(RefuseUnsafePath, "session path must not contain .. components")
		}
	}
	return nil
}

// absoluteNoDotDotJoin absolutizes without letting Clean erase ".." first.
func absoluteNoDotDotJoin(sessionPath string) (string, error) {
	raw := sessionPath
	if !filepath.IsAbs(raw) {
		wd, err := os.Getwd()
		if err != nil {
			return "", pathRefuse(RefuseUnsafePath, err.Error())
		}
		// Deny filepath.Join here — it Cleans and collapses ".." before refuse.
		raw = wd + string(filepath.Separator) + sessionPath
	}
	if err := refuseDotDotComponents(raw); err != nil {
		return "", err
	}
	return filepath.Clean(raw), nil
}

// Resolve absolutizes sessionPath. Paths with ".." are refused (Clean would
// skip symlink components in a no-follow walk).
func Resolve(sessionPath string) (Resolved, error) {
	if sessionPath == "" {
		return Resolved{}, pathRefuse(RefuseMissingPath, "empty session path")
	}
	abs, err := absoluteNoDotDotJoin(sessionPath)
	if err != nil {
		return Resolved{}, err
	}
	dir := filepath.Dir(abs)
	base := filepath.Base(abs)
	if base == "." || base == ".." || base == string(filepath.Separator) {
		return Resolved{}, pathRefuse(RefuseUnsafePath, "invalid basename")
	}
	return Resolved{AbsFile: abs, AbsDir: dir, Base: base}, nil
}

func refuseDirMode0700FD(dirfd int, label string) error {
	var st unix.Stat_t
	if err := unix.Fstat(dirfd, &st); err != nil {
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		return pathRefuse(RefuseUnsafePath, "session parent is not a directory")
	}
	if err := refuseExactMode(uint32(st.Mode), 0o700, RefuseDirMode, fmt.Sprintf("%s mode must be Exact 0700", label)); err != nil {
		return err
	}
	return nil
}

func isNotExistPathErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, unix.ENOENT) {
		return true
	}
	var pe *PathError
	if errors.As(err, &pe) && pe.Code == RefuseUnsafePath {
		return strings.Contains(pe.Msg, "no such file")
	}
	return strings.Contains(err.Error(), "no such file")
}

// ensureSessionDir creates AbsDir if missing (0700) using openat/mkdirat with
// O_NOFOLLOW per component — Deny Lstat leaf-only checks that follow intermediate
// symlink ancestors (incl. mkdir through /safe/link/...).
func ensureSessionDir(absDir string) error {
	if err := refuseDotDotComponents(absDir); err != nil {
		return err
	}
	absDir = filepath.Clean(absDir)
	if absDir == string(filepath.Separator) {
		return pathRefuse(RefuseUnsafePath, "session at filesystem root")
	}

	dirfd, err := openDirNoFollowWalk(absDir)
	if err == nil {
		defer unix.Close(dirfd)
		return refuseDirMode0700FD(dirfd, absDir)
	}
	if CodeOf(err) == RefuseSymlink {
		return err
	}
	if !isNotExistPathErr(err) {
		return err
	}
	if err := mkdirSessionTree(absDir); err != nil {
		return err
	}
	dirfd, err = openDirNoFollowWalk(absDir)
	if err != nil {
		return err
	}
	defer unix.Close(dirfd)
	return refuseDirMode0700FD(dirfd, absDir)
}

// mkdirSessionTree creates missing components with mkdirat on a no-follow held
// parent fd. Intermediate symlink components → RefuseSymlink (never mkdir through them).
func mkdirSessionTree(absDir string) error {
	if err := refuseDotDotComponents(absDir); err != nil {
		return err
	}
	absDir = filepath.Clean(absDir)
	if !filepath.IsAbs(absDir) {
		return pathRefuse(RefuseUnsafePath, "session dir must be absolute")
	}
	if absDir == string(filepath.Separator) {
		return pathRefuse(RefuseUnsafePath, "session at filesystem root")
	}

	dirfd, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return pathRefuse(RefuseUnsafePath, err.Error())
	}

	parts := strings.Split(absDir, string(filepath.Separator))
	built := string(filepath.Separator)
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			_ = unix.Close(dirfd)
			return pathRefuse(RefuseUnsafePath, "session path must not contain .. components")
		}
		built = filepath.Join(built, part)
		nfd, err := unix.Openat(dirfd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err == nil {
			_ = unix.Close(dirfd)
			dirfd = nfd
			continue
		}
		if errors.Is(err, unix.ELOOP) {
			_ = unix.Close(dirfd)
			return pathRefuse(RefuseSymlink, built)
		}
		if fi, lerr := os.Lstat(built); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			_ = unix.Close(dirfd)
			return pathRefuse(RefuseSymlink, built)
		}
		if !errors.Is(err, unix.ENOENT) {
			// Darwin: symlink + O_DIRECTORY may surface ENOTDIR — Lstat above handles symlink.
			_ = unix.Close(dirfd)
			return pathRefuse(RefuseUnsafePath, err.Error())
		}

		if err := unix.Mkdirat(dirfd, part, 0o700); err != nil && !errors.Is(err, unix.EEXIST) {
			_ = unix.Close(dirfd)
			return pathRefuse(RefuseUnsafePath, err.Error())
		}
		nfd, err = unix.Openat(dirfd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			_ = unix.Close(dirfd)
			if errors.Is(err, unix.ELOOP) {
				return pathRefuse(RefuseSymlink, built)
			}
			return pathRefuse(RefuseUnsafePath, err.Error())
		}
		if err := unix.Fchmod(nfd, 0o700); err != nil {
			_ = unix.Close(nfd)
			_ = unix.Close(dirfd)
			return pathRefuse(RefuseDirMode, err.Error())
		}
		_ = unix.Close(dirfd)
		dirfd = nfd
	}
	_ = unix.Close(dirfd)
	return nil
}

func checkNoHardlink(path string, fi os.FileInfo) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		if runtime.GOOS == "windows" {
			return pathRefuse(RefuseUnsafePath, "session path safety unsupported on windows in this slice")
		}
		return nil
	}
	if st.Nlink > 1 {
		return pathRefuse(RefuseHardlink, path)
	}
	return nil
}

// SessionClass classifies an existing session file after path safety.
type SessionClass int

const (
	SessionAbsent SessionClass = iota
	SessionValid
	SessionCorrupt
)

// Inspect classifies an existing session without creating directories or files
// (dry-run safe). Symlink session dir/file / unsafe existing file → refuse.
func Inspect(ctx context.Context, r Resolved) (SessionClass, error) {
	dirfd, err := openDirNoFollowWalk(r.AbsDir)
	if err != nil {
		if isNotExistPathErr(err) {
			return SessionAbsent, nil
		}
		return SessionAbsent, err
	}
	defer unix.Close(dirfd)
	if err := refuseDirMode0700FD(dirfd, r.AbsDir); err != nil {
		return SessionAbsent, err
	}
	return classifyFile(ctx, r)
}

// Prepare verifies/creates the session directory (0700, no symlinks) and
// classifies an existing session file.
func Prepare(ctx context.Context, r Resolved) (SessionClass, error) {
	if err := ensureSessionDir(r.AbsDir); err != nil {
		return SessionAbsent, err
	}

	return classifyFile(ctx, r)
}

// classifyFile loads via BoundStorage (held dirfd + openat O_NOFOLLOW for the
// whole read). Deny check-then-pathname FileStorage TOCTOU.
func classifyFile(ctx context.Context, r Resolved) (SessionClass, error) {
	storage, err := OpenBoundStorage(r)
	if err != nil {
		if isNotExistPathErr(err) {
			return SessionAbsent, nil
		}
		return SessionAbsent, err
	}
	defer storage.Close()

	loader := session.Loader{Storage: storage}
	data, err := loader.Load(ctx)
	if err != nil {
		if errors.Is(err, session.ErrNotFound) {
			return SessionAbsent, nil
		}
		if CodeOf(err) != "" {
			return SessionAbsent, err
		}
		raw, rerr := storage.LoadSession(ctx)
		if rerr == nil && len(raw) == 0 {
			return SessionCorrupt, pathRefuse(RefuseCorrupt, "existing session empty or ambiguous; Deny silent re-login")
		}
		if errors.Is(rerr, session.ErrNotFound) {
			return SessionAbsent, nil
		}
		if CodeOf(rerr) != "" {
			return SessionAbsent, rerr
		}
		return SessionCorrupt, pathRefuse(RefuseCorrupt, "session unreadable or ambiguous")
	}
	if data == nil || len(data.AuthKey) == 0 {
		return SessionCorrupt, pathRefuse(RefuseCorrupt, "session missing auth key")
	}
	return SessionValid, nil
}

// EnsureFileMode0600 sets Exact 0600 via openat O_NOFOLLOW on a held dirfd.
// Symlink / hardlink / unsafe → refuse **before** any mode mutation (Deny
// pathname os.Chmod that follows links and mutates the refuse target).
func EnsureFileMode0600(path string) error {
	r, err := Resolve(path)
	if err != nil {
		return err
	}
	s, err := OpenBoundStorage(r)
	if err != nil {
		return err
	}
	defer s.Close()

	exists, pre, err := s.refuseExistingSessionAt()
	if err != nil {
		return err
	}
	if !exists {
		return pathRefuse(RefuseUnsafePath, "session file missing")
	}

	fd, err := unix.Openat(s.dirfd, s.base, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return pathRefuse(RefuseSymlink, r.AbsFile)
		}
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	defer unix.Close(fd)
	if err := refuseBadSessionFD(fd, s.base); err != nil {
		return err
	}
	if err := refuseSameFileIdentity(&pre, fd); err != nil {
		return err
	}
	// Basename Must still name fd before mutate (Deny chmod of detached inode).
	if err := refuseDirentMatchesFD(s.dirfd, s.base, fd); err != nil {
		return err
	}
	if err := unix.Fchmod(fd, 0o600); err != nil {
		return pathRefuse(RefuseFileMode, err.Error())
	}
	if err := refuseSessionFDMode0600(fd); err != nil {
		return err
	}
	return refuseDirentMatchesFD(s.dirfd, s.base, fd)
}
