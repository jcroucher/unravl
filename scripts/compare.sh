#!/usr/bin/env bash
# Measures every example app (examples/<brief>/<language>/), a fresh laravel/laravel install and
# Laravel's official Cloud starters for Laravel Go and Laravel Rust.
# Counts runtime dependencies only (no dev/test-only deps) and the lines of source they bring in.
# Needs Docker, python3, git and network access; installs nothing locally. Takes several minutes
# and a few GB of temporary disk (Rust crates are vendored). Prints a Markdown table.
set -eo pipefail
# The versions the blog post measured; override to measure others.
LARAVEL_APP=${LARAVEL_APP:-13.11.0}; LARAVEL_FRAMEWORK=${LARAVEL_FRAMEWORK:-13.45.0}
case "${1:-}" in -h|--help) sed -n '2,6p' "$0" | sed 's/^# \{0,1\}//'; exit 0;; esac
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$(mktemp -d)"
trap 'chmod -R u+w "$WORK" 2>/dev/null; rm -rf "$WORK"' EXIT
U=(-u "$(id -u):$(id -g)" -e HOME=/tmp)

fail() { echo "measurement failed in $1:" >&2; tail -20 "$1/.compare-log" >&2; exit 1; }

php_vendor_lines() { # the packages' own PHP, not the autoloader Composer generates (vendor/composer, vendor/autoload.php)
  lines "$1" -type f -name '*.php' -not -path "$1/composer/*" -not -path "$1/autoload.php"
}

lines() { # dir, find-args... -> total lines
  local dir="$1"; shift
  [ -d "$dir" ] || { echo 0; return; }
  find "$dir" "$@" -print0 | xargs -0 cat 2>/dev/null | wc -l | tr -d ' '
}

own_lines() { # app dir: the app's own source, tests excluded
  ( cd "$1" && find . \( -path ./vendor -o -path ./target -o -path ./bin -o -path ./tests -o -path ./test -o -path ./storage -o -path ./.cache -o -path ./node_modules -o -path ./build -o -path './.*' \) -prune -o \
      -type f \( -name '*.php' -o -name artisan -o -name '*.go' -o -name '*.rs' -o -name '*.rb' -o -name config.ru -o -name '*.sql' -o -name '*.html' -o -name '*.erb' \
      -o -name '*.ts' -o -name '*.js' -o -name '*.mjs' -o -name '*.py' -o -name '*.dart' \) \
      ! -name '*_test.go' ! -name '*.test.ts' ! -name '*_test.dart' ! -name 'test_*.py' -print0 | xargs -0 cat | wc -l | tr -d ' ' )
}

measure_php() { # dir -> "packages vendor_lines"
  docker run --rm "${U[@]}" -e COMPOSER_HOME=/tmp/composer -v "$1":/app -w /app composer:2 \
    install --no-dev --no-interaction --prefer-dist --ignore-platform-reqs >"$1/.compare-log" 2>&1 \
    || fail "$1"
  local n; n=$(python3 -c "import json,sys; d=json.load(open(sys.argv[1])); print(len(d['packages'] if isinstance(d,dict) else d))" "$1/vendor/composer/installed.json")
  echo "$n $(php_vendor_lines "$1/vendor")"
}

measure_go() { # modules and .go files actually compiled for this platform (go list -deps)
  docker run --rm "${U[@]}" -e GOPATH=/app/.cache/go -e GOCACHE=/app/.cache/go-build -e GOFLAGS=-mod=mod -v "$1":/app -w /app golang:1 sh -c '
    go list -deps -f "{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}{{end}}{{end}}" ./... | sort -u | grep -v "^$" > .compare-mods
    go list -deps -f "{{if .Module}}{{if not .Module.Main}}{{range .GoFiles}}{{\$.Dir}}/{{.}}
{{end}}{{end}}{{end}}" ./... | grep -v "^$" | xargs cat | wc -l > .compare-lines' >"$1/.compare-log" 2>&1 \
    || fail "$1"
  echo "$(wc -l < "$1/.compare-mods" | tr -d ' ') $(tr -d ' ' < "$1/.compare-lines")"
}

measure_rust() { # runtime crates (cargo tree, no build-only or proc-macro crates); lines = the .rs files a release build compiles for them
  docker run --rm "${U[@]}" -e CARGO_HOME=/app/.cache/cargo -v "$1":/app -w /app rust:1 \
    sh -c 'cargo tree -e normal,no-proc-macro --prefix none --format "{p}" > /app/.compare-tree && cargo build --release -q' >"$1/.compare-log" 2>&1 \
    || fail "$1"
  python3 - "$1" <<'PY'
import os, sys, glob
app = sys.argv[1]
crates = set()
for line in open(os.path.join(app, '.compare-tree')):
    parts = line.replace('(*)', '').split()
    if len(parts) >= 2 and not line.rstrip().endswith(')'):  # the app itself prints its path in parens
        crates.add(f"{parts[0]}-{parts[1].lstrip('v')}")
# Every source file the release binaries were built from, from Cargo's dep-info (.d) files; keep
# those inside a runtime crate's registry folder (build scripts and proc-macros are left out).
files = set()
for d in glob.glob(os.path.join(app, 'target/release/**/*.d'), recursive=True):  # deps/ (older Cargo) or build/<crate>/ (newer)
    for line in open(d):
        if ':' in line and not line.startswith(' '):
            for p in line.split(':', 1)[1].split():
                if p.endswith('.rs') and '/registry/src/' in p and p.split('/registry/src/')[1].split('/')[1] in crates:
                    files.add(p)
files = {os.path.join(app, f[len('/app/'):]) if f.startswith('/app/') else f for f in files}  # paths inside the container
missing = [f for f in files if not os.path.exists(f)]
if missing: sys.exit(f"{len(missing)} compiled files not found, e.g. {missing[0]}")
if not files: sys.exit("no compiled dependency files found in target/release")
total = sum(open(f, 'rb').read().count(b'\n') for f in files)
print(len(crates), total)
PY
}

measure_ruby() { # production gems (without development/test); lines = every installed .rb file in them (C extensions not counted)
  docker run --rm "${U[@]}" -e BUNDLE_PATH=/app/.compare-bundle -e BUNDLE_WITHOUT=development:test -v "$1":/app -w /app ruby:4.0 \
    sh -c 'bundle install --quiet && bundle list --name-only > /app/.compare-gems' >"$1/.compare-log" 2>&1 || fail "$1"
  echo "$(grep -c -v '^bundler$' "$1/.compare-gems") $(lines "$1/.compare-bundle" -path '*/gems/*' -type f -name '*.rb')"
}

measure_node() { # production packages (npm ci --omit=dev); lines = their JavaScript and TypeScript files
  docker run --rm "${U[@]}" -e npm_config_cache=/app/.cache/npm -v "$1":/app -w /app node:26 \
    sh -c 'npm ci --omit=dev --ignore-scripts --audit false --fund false -q' >"$1/.compare-log" 2>&1 || fail "$1"
  local n; n=$(python3 -c "import json,sys; d=json.load(open(sys.argv[1]))['packages']; print(sum(1 for k,v in d.items() if k and not v.get('dev') and not v.get('link')))" "$1/package-lock.json")
  echo "$n $(lines "$1/node_modules" -type f \( -name '*.js' -o -name '*.mjs' -o -name '*.cjs' -o -name '*.ts' \) -not -name '*.d.ts')"
}

measure_python() { # runtime distributions from requirements.txt (or pyproject); lines = their installed .py files
  docker run --rm "${U[@]}" -e PIP_CACHE_DIR=/app/.cache/pip -v "$1":/app -w /app python:3.14-slim \
    sh -c 'if [ -f requirements.txt ]; then pip install -q --target /app/.compare-py -r requirements.txt; else pip install -q --target /app/.compare-py .; fi' \
    >"$1/.compare-log" 2>&1 || fail "$1"
  local n; n=$(find "$1/.compare-py" -maxdepth 1 -name '*.dist-info' | grep -v -i -E '/app-[0-9]' | wc -l | tr -d ' ')
  echo "$n $(lines "$1/.compare-py" -type f -name '*.py' -not -path '*.dist-info/*')"
}

measure_dart() { # runtime packages (the root's direct dependencies and what they need); lines = the .dart files in their lib/ folders
  docker run --rm "${U[@]}" -e PUB_CACHE=/app/.cache/pub -v "$1":/app -w /app dart:stable \
    sh -c 'dart pub get >/dev/null && dart pub deps --json > /app/.compare-deps' >"$1/.compare-log" 2>&1 || fail "$1"
  python3 - "$1" <<'PY'
import json, os, sys, glob
app = sys.argv[1]
d = json.load(open(os.path.join(app, '.compare-deps')))
by = {p['name']: p for p in d['packages']}
root = next(p for p in d['packages'] if p['kind'] == 'root')
keep, todo = set(), list(root['directDependencies'])  # runtime dependencies and what they need
while todo:
    n = todo.pop()
    if n in keep or n not in by: continue
    keep.add(n); todo += by[n].get('dependencies', [])
pkgs = [by[n] for n in keep if by[n].get('source') == 'hosted']
total = 0
for p in pkgs:
    for f in glob.glob(os.path.join(app, '.cache/pub/hosted/*', f"{p['name']}-{p['version']}", 'lib', '**', '*.dart'), recursive=True):
        total += open(f, 'rb').read().count(b'\n')
print(len(pkgs), total)
PY
}

row() { # label dir language
  local copy="$WORK/copy-$(echo "$1" | tr -c 'a-zA-Z0-9\n' '-')-$3"
  mkdir -p "$copy"
  # Copy what a fresh clone has. Filter top-level names: macOS tar's --exclude matches at any depth.
  ( cd "$2" && ls -A | grep -v -x -E 'vendor|target|bin|storage|node_modules|\.cache|\.env|\.git|\.venv|\.dart_tool|build' \
      | while IFS= read -r f; do [ "$f" = app ] && [ -f app ] && continue; printf '%s\0' "$f"; done \
      | xargs -0 tar -cf - ) | (cd "$copy" && tar -xf -)
  local m; m=$(measure_"$3" "$copy")
  printf '| %s | %s | %s | %s | %s |\n' "$1" "$3" "${m%% *}" "$(own_lines "$copy")" "${m##* }"
}

echo "| App | Language | Runtime dependencies | App's own lines | Dependency source lines |"
echo "|---|---|---:|---:|---:|"

echo "Building fresh laravel/laravel..." >&2
docker run --rm "${U[@]}" -e COMPOSER_HOME=/tmp/composer -v "$WORK":/app -w /app composer:2 \
  sh -c "composer create-project laravel/laravel:$LARAVEL_APP laravel --no-install --no-scripts --no-interaction -q \
    && cd laravel && composer require laravel/framework:$LARAVEL_FRAMEWORK --no-update -q \
    && composer update --no-dev --no-scripts --prefer-dist --ignore-platform-reqs --no-interaction -q" >"$WORK/.compare-log" 2>&1 \
  || fail "$WORK"
V=$(python3 -c "import json; print([p['version'] for p in json.load(open('$WORK/laravel/vendor/composer/installed.json'))['packages'] if p['name']=='laravel/framework'][0])")
printf '| fresh laravel/laravel (%s, framework %s) | php | %s | %s | %s |\n' "$LARAVEL_APP" "$V" \
  "$(python3 -c "import json; print(len(json.load(open('$WORK/laravel/vendor/composer/installed.json'))['packages']))")" \
  "$(own_lines "$WORK/laravel")" "$(php_vendor_lines "$WORK/laravel/vendor")"
echo "  (laravel/laravel $LARAVEL_APP: app/ and routes/ alone are $(lines "$WORK/laravel/app" -name '*.php') + $(lines "$WORK/laravel/routes" -name '*.php') lines;" \
  "laravel/framework itself is $(lines "$WORK/laravel/vendor/laravel/framework" -type f -name '*.php') lines)" >&2

# Laravel's official Cloud starters for Laravel Go and Laravel Rust (the framework ports), measured
# the same way: an empty app plus the framework it depends on.
for lang in go rust; do
  echo "Fetching laravel/cloud-starter-laravel-$lang..." >&2
  git clone -q --depth 1 "https://github.com/laravel/cloud-starter-laravel-$lang.git" "$WORK/starter-$lang" 2>/dev/null \
    && row "cloud-starter-laravel-$lang (official, empty app)" "$WORK/starter-$lang" "$lang"
done

for dir in "$ROOT"/examples/*/*/; do
  dir="${dir%/}"
  if   [ -f "$dir/composer.json" ]; then lang=php
  elif [ -f "$dir/go.mod" ];        then lang=go
  elif [ -f "$dir/Cargo.toml" ];    then lang=rust
  elif [ -f "$dir/Gemfile" ];       then lang=ruby
  elif [ -f "$dir/package.json" ];  then lang=node
  elif [ -f "$dir/pyproject.toml" ] || [ -f "$dir/requirements.txt" ]; then lang=python
  elif [ -f "$dir/pubspec.yaml" ];  then lang=dart
  else continue; fi
  echo "Measuring $(basename "$(dirname "$dir")")/$(basename "$dir")..." >&2
  row "$(basename "$(dirname "$dir")")" "$dir" "$lang"
done
for dir in "$ROOT"/examples/*/no-skill/*/; do   # the control builds, made without the skill
  dir="${dir%/}"
  if   [ -f "$dir/composer.json" ]; then lang=php
  elif [ -f "$dir/go.mod" ];        then lang=go
  elif [ -f "$dir/Cargo.toml" ];    then lang=rust
  elif [ -f "$dir/Gemfile" ];       then lang=ruby
  elif [ -f "$dir/package.json" ];  then lang=node
  elif [ -f "$dir/pyproject.toml" ] || [ -f "$dir/requirements.txt" ]; then lang=python
  elif [ -f "$dir/pubspec.yaml" ];  then lang=dart
  else continue; fi
  echo "Measuring $(basename "$(dirname "$(dirname "$dir")")")/no-skill/$(basename "$dir")..." >&2
  row "$(basename "$(dirname "$(dirname "$dir")")") (no skill)" "$dir" "$lang"
done

cat <<'NOTES'

How each column is counted (lines are physical lines, comments and blanks included):
- App's own lines: server-side source outside vendor/target/tests, including config, migrations
  and templates. Front-end code (the starters' React/TypeScript) is not counted.
- Dependency source lines, by language. Go and Rust: only the files compiled for this platform
  (`go list -deps`; the `.d` files of a release build, runtime crates only, so no build scripts
  or proc-macros). PHP and Ruby have no compile step: every installed `.php` / `.rb` file in the
  production dependencies (Composer's generated autoloader excluded).
- Native code is never counted: C in Ruby gems and PHP extensions, C and assembly in Rust
  crates such as ring or aws-lc, libpq. Nor are language standard libraries.
NOTES
