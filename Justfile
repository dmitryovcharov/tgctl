# Build env pin — Must match go.mod toolchain Exact (project-baseline / CI mirror).
# Runtime SSOT remains go.mod `toolchain` via scripts/ci/assert-go-toolchain.sh.
go_toolchain := "go1.27.4"

# SemVer SSOT — Exact file at module root (cli-semver-embed).
version_file := "VERSION"

# Shared verify gate (github-actions-ci-harden) — same scripts as CI; no GitHub services.
verify:
    bash scripts/ci/verify.sh

assert-toolchain:
    bash scripts/ci/assert-go-toolchain.sh

# Single shared build path — Deny a second Just-local go build implementation.
build:
    bash scripts/ci/assert-go-toolchain.sh
    bash scripts/ci/build-release-binary.sh tgctl

test:
    bash scripts/ci/assert-go-toolchain.sh
    go test ./...
