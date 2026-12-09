#!/usr/bin/env bash
# The check's sqlint step: sqlint holds the module's statements, patterns, and migrations to
# sqlint.toml, with GOWORK=off. It needs no database and writes nothing.
# See architecture/standards/go-elemental/principles/dsl-driven-services.md
set -euo pipefail
cd "$(dirname "$0")/../.."
export GOWORK=off
echo "check: sqlint"
go tool sqlint
