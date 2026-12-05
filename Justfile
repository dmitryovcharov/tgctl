# Build env pin — Must match go.mod toolchain Exact.
go_toolchain := "go1.27.4"

build:
    #!/usr/bin/env bash
    set -euo pipefail
    want="{{go_toolchain}}"
    have="$(go env GOVERSION)"
    if [[ "$have" != "$want" && "$have" != "${want#go}" ]]; then
      echo "refuse: local Go $have != pinned $want" >&2
      exit 2
    fi
    go build -o tgctl ./cmd/tgctl

test:
    go test ./...
