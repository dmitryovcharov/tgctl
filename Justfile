# Build env pin — Must match go.mod toolchain Exact.
go_toolchain := "go1.27.4"

# SemVer SSOT — Exact file at module root (cli-semver-embed).
version_file := "VERSION"

build:
    #!/usr/bin/env bash
    set -euo pipefail
    want="{{go_toolchain}}"
    have="$(go env GOVERSION)"
    if [[ "$have" != "$want" && "$have" != "${want#go}" ]]; then
      echo "refuse: local Go $have != pinned $want" >&2
      exit 2
    fi
    ver="$(tr -d '[:space:]' < "{{version_file}}")"
    if [[ -z "$ver" ]]; then
      echo "refuse: empty VERSION" >&2
      exit 2
    fi
    # Classical SemVer X.Y.Z (no leading v) — Deny injecting garbage via ldflags.
    # Same shape gate as outer scripts/verify-cli-semver-embed.sh (version_not_semver).
    if [[ ! "$ver" =~ ^[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$ ]]; then
      echo "refuse: version_not_semver" >&2
      exit 2
    fi
    sha="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
    if [[ "$sha" != "unknown" ]]; then
      if ! git diff --quiet 2>/dev/null \
        || ! git diff --cached --quiet 2>/dev/null \
        || [[ -n "$(git ls-files --others --exclude-standard 2>/dev/null)" ]]; then
        sha="${sha}+dirty"
      fi
    fi
    go build -ldflags "-X tgctl/internal/buildinfo.Version=${ver} -X tgctl/internal/buildinfo.Commit=${sha}" \
      -o tgctl ./cmd/tgctl

test:
    go test ./...
