package usersession

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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
		raw = wd + string(filepath.Separator) + sessionPath
	}
	if err := refuseDotDotComponents(raw); err != nil {
		return "", err
	}
	return filepath.Clean(raw), nil
}

// Resolve absolutizes sessionPath. Paths with ".." are refused.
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

// SessionClass classifies an existing session file after path safety.
type SessionClass int

const (
	SessionAbsent SessionClass = iota
	SessionValid
	SessionCorrupt
)
