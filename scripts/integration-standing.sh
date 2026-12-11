#!/usr/bin/env bash
# The integration:standing task: builds the service without the race detector and runs the standing
# suite against it, the development PostgreSQL, and the development NATS, all of which it leaves up.
# Run it through `mise run integration:standing`.
# See architecture/standards/go-elemental/principles/tests-and-docs.md
set -euo pipefail
cd "$(dirname "$0")/.."
export ACCESS_STANDING_DSN="postgres://app:app@127.0.0.1:${POSTGRES_PORT:-5444}/postgres?sslmode=disable"
export ACCESS_INTEGRATION_NATS="nats://127.0.0.1:${NATS_PORT:-4244}"

bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT

go build -o "$bin/server" ./cmd/server
PATH="$bin:$PATH" go test -count=1 -timeout 6h -v -tags standing ./integration/
