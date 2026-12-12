#!/usr/bin/env bash
# Black-box conformance test for the bookmarks brief. Language-agnostic: it only uses the
# app's ./run contract (install, artisan, serve) and HTTP. The checks under "edges" pin down
# skill-for-unravl 0.5.1's exact behaviour (unchanged in 0.5.2) where builds used to differ.
#   examples/bookmarks-api/conformance.sh examples/bookmarks-api/go [port]
# Against an already running instance (e.g. cloud-deploy-for-laravel-cloud's preflight --keep):
#   BASE=http://localhost:23456 ARTISAN="docker exec <container> ./app" conformance.sh <app-dir>
set -o pipefail
APP="$(cd "$1" && pwd)"; PORT="${2:-8200}"
# Each check is tagged [brief] (behaviour PROMPT.md states) or [skill] (a status code, message,
# format or edge case only the skill decides). Three edge checks are tagged [choice]: they assume
# limits (a URL of at most 2048 characters, at most 20 tags, tags of at most 50 characters) that
# neither the brief nor the skill sets, so a build that chose other limits fails them without
# breaking any rule. The summary scores them separately.
# The first 34 checks are the original test; the "edges" section was added in 0.5.0, after a
# review found builds disagreeing there, and extended in 0.5.1. The summary scores the two parts
# separately. One original check changed in 0.5.1: the 422 message now follows current Laravel
# ("The url field is required."), not the pre-Laravel 9 "The given data was invalid."
pass=0; fail=0; nb=0; ns=0; pb=0; ps=0; ne=0; pe=0; nc=0; pc=0; EDGES=""
tally() {
  case "$1" in \[choice\]*) nc=$((nc+1)); [ "$2" = 1 ] && pc=$((pc+1)); return;; esac
  if [ -n "$EDGES" ]; then ne=$((ne+1)); [ "$2" = 1 ] && pe=$((pe+1)); return; fi
  case "$1" in \[brief\]*) nb=$((nb+1)); [ "$2" = 1 ] && pb=$((pb+1));; *) ns=$((ns+1)); [ "$2" = 1 ] && ps=$((ps+1));; esac
}
ok()  { pass=$((pass+1)); tally "$1" 1; printf '  \033[32mPASS\033[0m %s\n' "$1"; }
bad() { fail=$((fail+1)); tally "$1" 0; printf '  \033[31mFAIL\033[0m %s\n' "$1"; }
check() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (expected $3, got $2)"; fi; }
stop() { docker ps -q --filter "publish=$PORT" | xargs docker stop >/dev/null 2>&1; }

cd "$APP"
echo "== $(basename "$APP"): setup"
if [ -z "${BASE:-}" ]; then
  BASE="http://localhost:$PORT"; ARTISAN="./run artisan"; STARTED=1
  trap stop EXIT
  ./run install >/dev/null 2>&1 || { echo "install failed"; exit 1; }
fi
$ARTISAN migrate:fresh --force >/dev/null 2>&1 || { echo "migrate:fresh --force failed"; exit 1; }
$ARTISAN user:create ann@example.com Ann >/dev/null 2>&1 || { echo "user:create failed"; exit 1; }
$ARTISAN user:create bob@example.com Bob >/dev/null 2>&1
ANN=$($ARTISAN token:create ann@example.com 2>/dev/null | sed -n 's/^Token: *//p' | tr -d '\r')
BOB=$($ARTISAN token:create bob@example.com 2>/dev/null | sed -n 's/^Token: *//p' | tr -d '\r')
[ -n "$ANN" ] && [ -n "$BOB" ] || { echo "token:create did not print 'Token: <token>'"; exit 1; }

if [ -n "${STARTED:-}" ]; then PORT=$PORT ./run serve >/dev/null 2>&1 & fi
for _ in $(seq 1 300); do curl -s -o /dev/null "$BASE/up" && break; sleep 1; done

echo "== $(basename "$APP"): health"
check "[skill] GET /up -> 200 without a token" "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/up")" 200

# req METHOD PATH TOKEN [JSON] -> sets $status and $body
req() {
  local args=(-s -w '\n%{http_code}' -X "$1" -H 'Accept: application/json')
  [ -n "$3" ] && args+=(-H "Authorization: Bearer $3")
  [ -n "${4:-}" ] && args+=(-H 'Content-Type: application/json' --data "$4")
  local out; out=$(curl "${args[@]}" "$BASE$2")
  status=$(tail -n1 <<<"$out"); body=$(sed '$d' <<<"$out")
}
j() { jq -r "$1" <<<"$body" 2>/dev/null; }

echo "== $(basename "$APP"): authentication"
req GET /api/bookmarks "";                  check "[skill] no token -> 401" "$status" 401
check "[skill] 401 message" "$(j .message)" "Unauthenticated."
req GET /api/bookmarks "garbage";           check "[skill] malformed token -> 401" "$status" 401
req GET /api/bookmarks "${ANN%%|*}|wrong";  check "[skill] right id, wrong secret -> 401" "$status" 401
req GET /api/bookmarks "999|${ANN#*|}";     check "[skill] unknown id -> 401" "$status" 401

echo "== $(basename "$APP"): create"
req POST /api/bookmarks "$ANN" '{"url":"https://laravel.com","title":"Laravel","tags":["php","framework"]}'
check "[skill] create -> 201" "$status" 201
check "[brief] create returns url" "$(j .data.url)" "https://laravel.com"
check "[brief] create returns tags" "$(j '.data.tags|join(",")')" "php,framework"
FIRST=$(j .data.id)
req POST /api/bookmarks "$ANN" '{"url":"https://go.dev"}'
check "[skill] create without title/tags -> 201" "$status" 201
check "[brief] title null when not given" "$(j .data.title)" "null"
check "[brief] tags empty when not given" "$(j '.data.tags|length')" "0"
SECOND=$(j .data.id)
check "[brief] created_at present" "$(j '.data.created_at|type')" "string"

echo "== $(basename "$APP"): validation"
req POST /api/bookmarks "$ANN" '{"title":"no url"}'
check "[skill] missing url -> 422" "$status" 422
check "[skill] 422 message" "$(j .message)" "The url field is required."
check "[skill] required message" "$(j '.errors.url[0]')" "The url field is required."
req POST /api/bookmarks "$ANN" '{"url":"nope","tags":"x"}'
check "[skill] bad url and tags -> 422" "$status" 422
check "[skill] errors for url and tags" "$(j '.errors|has("url") and has("tags")')" "true"
req POST /api/bookmarks "$ANN" '{"url":"https://example.com","title":"2026"}'
check "[skill] numeric-looking title is a string -> 201" "$status" 201
NUMERIC=$(j .data.id)

echo "== $(basename "$APP"): list"
req GET /api/bookmarks "$ANN"
check "[skill] list -> 200" "$status" 200
check "[brief] ann sees her 3" "$(j '.data|length')" 3
check "[brief] newest first" "$(j '.data[0].id')" "$NUMERIC"
req GET "/api/bookmarks?tag=php" "$ANN"
check "[brief] tag filter" "$(j '[.data[].id]|join(",")')" "$FIRST"

echo "== $(basename "$APP"): isolation"
req POST /api/bookmarks "$BOB" '{"url":"https://rust-lang.org","tags":["php"]}'
check "[brief] bob creates -> 201" "$status" 201
req GET /api/bookmarks "$BOB";             check "[brief] bob sees only his 1" "$(j '.data|length')" 1
req GET "/api/bookmarks?tag=php" "$ANN";   check "[brief] ann's tag filter ignores bob's" "$(j '.data|length')" 1
req DELETE "/api/bookmarks/$FIRST" "$BOB"
if [ "$status" = 403 ] || [ "$status" = 404 ]; then ok "[brief] bob can't delete ann's -> $status"; else bad "[brief] bob deleting ann's gave $status"; fi

echo "== $(basename "$APP"): delete and errors"
req DELETE "/api/bookmarks/$SECOND" "$ANN"; check "[skill] delete -> 204" "$status" 204
check "[skill] 204 has no body" "$body" ""
req DELETE "/api/bookmarks/$SECOND" "$ANN"; check "[skill] delete again -> 404" "$status" 404
req DELETE /api/bookmarks/abc "$ANN";      check "[skill] non-numeric id -> 404" "$status" 404
req PUT /api/bookmarks "$ANN";             check "[skill] wrong verb -> 405" "$status" 405
req GET /api/nope "$ANN";                  check "[skill] unknown route -> 404" "$status" 404
check "[skill] 404 is JSON" "$(j '.message|type')" "string"

echo "== $(basename "$APP"): edges (skill 0.5.1, http.md \"Exact behaviour at the edges\")"
# raw METHOD PATH [curl args...] -> $status, $body, $hdrs (lower-cased header lines)
raw() {
  local m="$1" p="$2"; shift 2; local h; h=$(mktemp)
  local out; out=$(curl -s -D "$h" -w '\n%{http_code}' -X "$m" "$@" "$BASE$p")
  status=$(tail -n1 <<<"$out"); body=$(sed '$d' <<<"$out"); hdrs=$(tr -d '\r' <"$h" | tr 'A-Z' 'a-z'); rm -f "$h"
}
hdr() { sed -n "s/^$1: *//p" <<<"$hdrs" | head -1; }
EDGES=1
req DELETE "/api/bookmarks/$FIRST" "$BOB"
check "[skill] someone else's bookmark is a 404, not a 403" "$status" 404
A=(-H 'Accept: application/json'); AUTH=(-H "Authorization: Bearer $ANN"); JS=(-H 'Content-Type: application/json')
req POST /api/bookmarks "$ANN" '{"url":"https://example.org/edge","title":"<a&b>/é"}'
EDGE=$(j .data.id)
check "[skill] created_at in Laravel's format" "$(j '.data.created_at|test("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}\\.000000Z$")')" true
check "[skill] record keys in resource order" "$(j '.data|keys_unsorted|join(",")')" "id,url,title,tags,created_at"
case "$body" in *'"<a&b>/é"'*) ok "[skill] <, &, / and non-ASCII written unescaped";; *) bad "[skill] <, &, / and non-ASCII written unescaped (got $body)";; esac
raw PUT /api/bookmarks "${A[@]}" "${AUTH[@]}"
check "[skill] 405 Allow header" "$(hdr allow)" "get, head, post"
raw HEAD /api/bookmarks "${A[@]}" "${AUTH[@]}" --head
check "[skill] HEAD on a GET route -> 200" "$status" 200
raw HEAD /api/bookmarks "${A[@]}" --head
check "[skill] HEAD without a token -> 401" "$status" 401
raw HEAD /up --head
check "[skill] HEAD /up -> 200" "$status" 200
raw GET "/up?x=%ZZ"
check "[skill] /up ignores a malformed query -> 200" "$status" 200
raw OPTIONS /api/bookmarks "${A[@]}"
check "[skill] OPTIONS -> 200 without a token" "$status" 200
check "[skill] OPTIONS Allow header" "$(hdr allow)" "get, head, post"
raw DELETE "/api/bookmarks/+$EDGE" "${A[@]}" "${AUTH[@]}"
check "[skill] id '+N' -> 404" "$status" 404
raw DELETE "/api/bookmarks/-1" "${A[@]}" "${AUTH[@]}"
check "[skill] id '-1' -> 404" "$status" 404
raw DELETE "/api/bookmarks/99999999999999999999" "${A[@]}" "${AUTH[@]}"
check "[skill] id beyond 64 bits -> 404" "$status" 404
raw GET /api/bookmarks "${A[@]}" -H "Authorization: bearer $ANN"
check "[skill] lower-case 'bearer' -> 200" "$status" 200
raw GET /api/bookmarks "${A[@]}" -H "Authorization: Bearer  $ANN"
check "[skill] two spaces after Bearer -> 200" "$status" 200
raw GET /api/bookmarks "${A[@]}" -H "Authorization: Bearer ${ANN%%|*}|abc"
check "[skill] secret of the wrong shape -> 401" "$status" 401
raw POST /api/bookmarks "${A[@]}" "${AUTH[@]}" --data-urlencode 'url=https://form.example'
check "[skill] form-encoded body is ignored -> 422" "$status" 422
req POST /api/bookmarks "$ANN" '{"url":"https://example.org/o","title":{}}'
check "[skill] title {} -> 422" "$status" 422
check "[skill] title {} message" "$(j '.errors.title[0]')" "The title field must be a string."
req POST /api/bookmarks "$ANN" '{"url":"https://example.org/l","title":[]}'
check "[skill] title [] is not present -> 201" "$status" 201
check "[skill] title [] stored as null" "$(j .data.title)" "null"
req POST /api/bookmarks "$ANN" '{"url":"https://example.org/t","tags":{"0":"a"}}'
check "[skill] tags as an object -> 422" "$(j '.errors.tags[0]')" "The tags field must be an array."
req POST /api/bookmarks "$ANN" '{"url":"https://example.com/a b"}'
check "[skill] url with a space -> 422" "$status" 422
req POST /api/bookmarks "$ANN" '{"url":"https://例え.jp"}'
check "[skill] url with a non-ASCII domain -> 201" "$status" 201
req POST /api/bookmarks "$ANN" '{"url":"https://example.com:99999"}'
check "[skill] url with port 99999 -> 201" "$status" 201
LONG="ftp://$(printf 'a%.0s' $(seq 1 2050))"
req POST /api/bookmarks "$ANN" "{\"url\":\"$LONG\"}"
check "[choice] url messages in rule order" "$(j '.errors.url|join("|")')" "The url field must be a valid URL.|The url field must not be greater than 2048 characters."
req POST /api/bookmarks "$ANN" '{"url":"https://example.org","tags":["a","b","c","d","e","f","g","h","i","j","k","l","m","n","o","p","q","r","s","t",""]}'
check "[choice] too many tags and an empty item both reported" "$(j '.errors|keys_unsorted|join(",")')" "tags,tags.20"
req POST /api/bookmarks "$ANN" '{"title":5,"tags":"x"}'
check "[skill] errors in declared order" "$(j '.errors|keys_unsorted|join(",")')" "url,title,tags"
req GET "/api/bookmarks?tag=nomatch&tag=php" "$ANN"
check "[skill] repeated query parameter: last wins" "$(j '[.data[].id]|join(",")')" "$FIRST"
req GET "/api/bookmarks?tag=%20php%20" "$ANN"
check "[skill] query values are trimmed" "$(j '[.data[].id]|join(",")')" "$FIRST"
req GET "/api/bookmarks?tag=php;tag=x" "$ANN"
check "[skill] ';' is part of the value" "$(j '.data|length')" 0
req GET "/api/bookmarks?tag%5B%5D=php" "$ANN"
check "[skill] ?tag[]= -> 422" "$(j '.errors.tag[0]')" "The tag field must be a string."
req GET "/api/bookmarks?tag=$(printf 'a%.0s' $(seq 1 51))" "$ANN"
check "[choice] ?tag over 50 characters -> 422" "$status" 422
req GET "/api/bookmarks?tag=%ZZ" "$ANN";   check "[skill] bad percent-encoding -> 400" "$status" 400
check "[skill] 400 message" "$(j .message)" "Bad Request"
req GET "/api/bookmarks?tag=%FF" "$ANN";   check "[skill] invalid UTF-8 in the query -> 400" "$status" 400
req GET "/api/bookmarks?tag=a%00b" "$ANN"; check "[skill] NUL in the query -> 400" "$status" 400
req POST /api/bookmarks "$ANN" '{"url":"https://example.org","title":"a\u0000b"}'
check "[skill] NUL in a JSON string -> 400" "$status" 400
raw GET //api/bookmarks "${A[@]}" "${AUTH[@]}"
check "[skill] //api/bookmarks -> 404, no redirect" "$status" 404
raw GET /nope -H 'Accept: text/html'
check "[skill] unknown page for a browser -> 404" "$status" 404
case "$(hdr content-type)" in text/html*) ok "[skill] ...answered as HTML";; *) bad "[skill] ...answered as HTML (got $(hdr content-type))";; esac
head -c 2100000 /dev/zero | tr '\0' a > "${TMPDIR:-/tmp}/conf-big.$$"
raw POST /api/bookmarks "${A[@]}" "${JS[@]}" --data-binary "@${TMPDIR:-/tmp}/conf-big.$$"
check "[skill] 2.1 MB body without a token -> 413 (size before auth)" "$status" 413
check "[skill] 413 message" "$(j .message)" "The POST data is too large."
raw POST /api/bookmarks "${A[@]}" "${JS[@]}" "${AUTH[@]}" --data-binary "@${TMPDIR:-/tmp}/conf-big.$$"
check "[skill] 2.1 MB body with a token -> 413" "$status" 413
rm -f "${TMPDIR:-/tmp}/conf-big.$$"
# 0.5.1: Laravel Go and Laravel Rust, where they agree (references/laravel-differences.md)
req POST /api/bookmarks "$ANN" '{"title":{}}'
check "[skill] 422 message counts the other errors" "$(j .message)" "The url field is required. (and 1 more error)"
req POST /api/bookmarks "$ANN" '{"url":'
check "[skill] invalid JSON -> 400" "$status" 400
check "[skill] invalid JSON message" "$(j .message)" "The request body is not valid JSON."
req POST /api/bookmarks "" '{"url":'
check "[skill] invalid JSON without a token -> 401 (auth before input)" "$status" 401
req POST /api/bookmarks "$ANN" ' '
check "[skill] whitespace-only JSON body is empty input -> 422" "$status" 422
req GET "/api/bookmarks?tag=%ZZ" ""
check "[skill] malformed query without a token -> 401 (auth before input)" "$status" 401
raw GET /api/bookmarks// "${A[@]}" "${AUTH[@]}"
check "[skill] /api/bookmarks// -> 200, no redirect" "$status" 200
raw GET /nope -H 'Accept: text/html, application/json'
case "$(hdr content-type)" in text/html*) ok "[skill] most preferred Accept type wins (HTML)";; *) bad "[skill] most preferred Accept type wins (HTML) (got $(hdr content-type))";; esac
raw GET /nope -H 'X-Requested-With: XMLHttpRequest'
case "$(hdr content-type)" in *json*) ok "[skill] XHR accepting anything gets JSON";; *) bad "[skill] XHR accepting anything gets JSON (got $(hdr content-type))";; esac
raw GET /nope -H 'X-Requested-With: XMLHttpRequest' -H 'Accept: text/html, */*'
case "$(hdr content-type)" in text/html*) ok "[skill] XHR preferring HTML gets HTML";; *) bad "[skill] XHR preferring HTML gets HTML (got $(hdr content-type))";; esac
raw GET /api/bookmarks "${A[@]}" "${AUTH[@]}"
check "[skill] X-Content-Type-Options" "$(hdr x-content-type-options)" "nosniff"
check "[skill] X-Frame-Options" "$(hdr x-frame-options)" "sameorigin"
raw GET /up
check "[skill] security headers on /up too" "$(hdr x-content-type-options)" "nosniff"

echo "== $(basename "$APP"): $pass passed, $fail failed"
echo "   original test: $((pb+ps))/$((nb+ns)) ([brief] $pb/$nb, [skill] $ps/$ns); edges added in 0.5.0 and 0.5.1: $pe/$ne"
echo "   [choice], limits neither the brief nor the skill sets (url 2048, 20 tags, tag 50): $pc/$nc"
[ "$fail" -eq 0 ]
