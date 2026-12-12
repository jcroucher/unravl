#!/usr/bin/env bash
# For each example app: run the Laravel Cloud preflight, and for apps with a conformance test,
# keep the Cloud-shaped instance (LARAVEL_CLOUD=1, IPv6, TLS-only Postgres, read-only app
# folder, production env) and run the black-box conformance test against it.
#   scripts/cloud-check.sh [app-dir ...]     default: every examples/*/*/ with laravel-cloud.json
# Needs Docker, jq and curl.
set -o pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PREFLIGHT="$ROOT/skills/cloud-deploy-for-laravel-cloud/scripts/preflight.sh"
strip() { sed 's/\x1b\[[0-9;]*m//g'; }
status=0

apps=("$@")
if [ ${#apps[@]} -eq 0 ]; then
  for d in "$ROOT"/examples/*/*/; do [ -f "$d/laravel-cloud.json" ] && apps+=("${d%/}"); done
fi

for app in "${apps[@]}"; do
  app="$(cd "$app" && pwd)"; brief="$(dirname "$app")"
  name="$(basename "$brief")/$(basename "$app")"
  conformance="$brief/conformance.sh"
  if [ -x "$conformance" ]; then
    out=$("$PREFLIGHT" "$app" --keep 2>&1 | strip)
  else
    out=$("$PREFLIGHT" "$app" 2>&1 | strip)
  fi
  summary=$(grep 'preflight:' <<<"$out")
  echo "== $name: $summary"
  grep -E 'FAIL|WARN' <<<"$out"
  grep -q ' 0 failed' <<<"$summary" || status=1

  base=$(sed -n 's/.*export BASE=//p' <<<"$out")
  artisan=$(sed -n 's/.*export ARTISAN="\(.*\)"/\1/p' <<<"$out")
  cleanup=$(sed -n 's/^Clean up: //p' <<<"$out")
  if [ -n "$base" ] && [ -n "$cleanup" ]; then
    result=$(BASE="$base" ARTISAN="$artisan" "$conformance" "$app" 2>&1 | strip)
    echo "   conformance against the Cloud-shaped instance: $(grep 'passed,' <<<"$result" | sed 's/.*: //')"
    grep FAIL <<<"$result"
    grep -q ' 0 failed' <<<"$result" || status=1
    eval "$cleanup" >/dev/null 2>&1
  fi
done
exit $status
