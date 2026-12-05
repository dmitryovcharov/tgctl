// Package buildinfo is the SemVer + commit identity SSOT injected at link time.
package buildinfo

import "strings"

// Defaults when ldflags are absent (dev builds) — Deny empty printed identity.
var (
	Version = "dev"
	Commit  = "unknown"
)

// SemVer returns the non-empty SemVer string (fallback "dev").
func SemVer() string {
	v := strings.TrimSpace(Version)
	if v == "" {
		return "dev"
	}
	return v
}

// Rev returns the non-empty commit identity (fallback "unknown").
func Rev() string {
	c := strings.TrimSpace(Commit)
	if c == "" {
		return "unknown"
	}
	return c
}

// Display is the human line body: "<semver> (<commit>)".
func Display() string {
	return SemVer() + " (" + Rev() + ")"
}

// Line is the full CLI banner: "tgctl <semver> (<commit>)".
func Line() string {
	return "tgctl " + Display()
}
