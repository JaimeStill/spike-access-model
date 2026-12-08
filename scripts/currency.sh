#!/usr/bin/env bash
# currency reports every pin that trails its latest release: the mise tools; in each module of
# $GO_MODULES the go directive, the direct requirements, and the modules its `tool` lines run; and
# the FROM tag of each compose/*/Dockerfile, against the image's highest release tag with the same
# suffix, such as -alpine. It prints one line for each, `<where>: <item> <pin> -> <latest>`, and
# exits 1 when there is any. A scan that fails exits nonzero with nothing on stdout and its
# diagnostics on stderr. It reads the network and writes nothing. Run it through `mise run currency`.
# See architecture/principles/rolling-currency.md
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
export GOWORK=off

latest_version() {
  local latest
  latest=$(mise latest "$1") || return
  if [ -z "$latest" ]; then
    echo "FAIL: mise latest $1 found no version; check the network or GitHub's rate limit, then rerun" >&2
    return 1
  fi
  echo "$latest"
}

trailing_mise_tools() {
  local pins tool pin latest
  pins=$(mise ls --current --no-global --json |
    jq -r 'to_entries[] | .key as $tool | .value[] | "\($tool) \(.requested_version)"') || return
  while read -r -u 3 tool pin; do
    latest=$(latest_version "$tool") || return
    if [ "$pin" != "$latest" ]; then
      echo "mise.toml: $tool $pin -> $latest"
    fi
  done 3<<<"$pins"
}

direct_modules() {
  go mod edit -json | jq -r '.Require[]? | select(.Indirect | not) | .Path'
}

tool_modules() {
  local tools
  tools=$(go mod edit -json | jq -r '.Tool[]?.Path') || return
  if [ -n "$tools" ]; then
    go list -f '{{if not .Module.Main}}{{.Module.Path}}{{end}}' tool
  fi
}

trailing_requirements() {
  local direct tools
  local -a modules
  direct=$(direct_modules) || return
  tools=$(tool_modules) || return
  mapfile -t modules < <(printf '%s\n' "$direct" "$tools" | sed '/^$/d' | sort -u)
  if [ ${#modules[@]} -gt 0 ]; then
    go list -m "${modules[@]/%/@latest}" >/dev/null || return
    go list -m -u -f "{{if .Update}}$1: {{.Path}} {{.Version}} -> {{.Update.Version}}{{end}}" "${modules[@]}"
  fi
}

trailing_go_directive() {
  go mod edit -json |
    jq -r --arg where "$1" --arg latest "$go_minor" \
      '(.Go | split(".")[:2] | join(".")) | select(. != $latest) | "\($where): go \(.) -> \($latest)"'
}

latest_image_tag() {
  local image=$1 pin=$2 suffix tags latest
  suffix=${pin#"${pin%%[!0-9.]*}"}
  tags=$(crane ls "$image") || return
  latest=$(awk -v suffix="$suffix" '
    substr($0, length($0) - length(suffix) + 1) == suffix {
      release = substr($0, 1, length($0) - length(suffix))
      if (release ~ /^[0-9]+(\.[0-9]+)+$/) print release
    }' <<<"$tags" | sort -V | tail -n1) || return
  if [ -z "$latest" ]; then
    echo "FAIL: crane ls $image found no release tag like $pin" >&2
    return 1
  fi
  echo "$latest$suffix"
}

trailing_images() {
  local dockerfile ref image pin latest
  for dockerfile in compose/*/Dockerfile; do
    ref=$(awk '$1 == "FROM" { print $2; exit }' "$dockerfile") || return
    image=${ref%:*}
    pin=${ref##*:}
    latest=$(latest_image_tag "$image" "$pin") || return
    if [ "$pin" != "$latest" ]; then
      echo "$dockerfile: $image $pin -> $latest"
    fi
  done
}

go_minor=$(latest_version go | cut -d. -f1,2)
lines=$(trailing_mise_tools)
trailing=${lines:+$lines$'\n'}
lines=$(trailing_images)
trailing+=${lines:+$lines$'\n'}
for mod in $GO_MODULES; do
  cd "$root/$mod"
  where=$mod/go.mod
  where=${where#./}
  lines=$(trailing_requirements "$where")
  trailing+=${lines:+$lines$'\n'}
  lines=$(trailing_go_directive "$where")
  trailing+=${lines:+$lines$'\n'}
done
if [ -n "$trailing" ]; then
  printf '%s' "$trailing"
  exit 1
fi
