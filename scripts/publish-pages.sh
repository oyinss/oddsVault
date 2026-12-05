#!/usr/bin/env bash
#
# Publish the API origin to the Pages project.
#
# The quick tunnel gets a new hostname whenever it restarts, and the worker binds
# API_ORIGIN per deployment, so a new origin needs the secret updated and a fresh
# deploy. This does that in one place, with its own log and a verification step,
# so the watcher can call it and a person can run it by hand.
#
#   scripts/publish-pages.sh https://example.trycloudflare.com
#
set -uo pipefail

# Wrangler's token refresh uses Node's global fetch. On hosts where IPv6 is
# blackholed, undici's address-family autoselection stalls on the AAAA record
# and the refresh times out, so every secret put and deploy fails with "auth
# token has expired ... could not be refreshed". Force IPv4-only DNS for the
# Node processes this script spawns; curl already reaches Cloudflare over IPv4.
export NODE_OPTIONS="${NODE_OPTIONS:+$NODE_OPTIONS }--no-network-family-autoselection --dns-result-order=ipv4first"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1

URL="${1:-$(cat .local/api-origin.txt 2>/dev/null || true)}"
PROJECT="${CF_PAGES_PROJECT:-oddsvault-web}"
LOG="$ROOT/.local/logs/publish-pages.log"
BUILD_LOG="$ROOT/.local/logs/publish-build.log"
LOCK="/tmp/oddsvault-deploy.lock"
# A stable snapshot of the export is deployed, not out/ itself. next build
# empties out/ before writing, and the local web server rebuilds out/ when it
# sees that gap; deploying a snapshot keeps the upload consistent.
STAGING="$ROOT/.local/deploy-out"

if [ -z "$URL" ]; then
    echo "no origin given and .local/api-origin.txt is empty" >&2
    exit 2
fi

mkdir -p "$ROOT/.local/logs"
: >"$LOG"
log() { printf '%s %s\n' "$(date -Is)" "$*" | tee -a "$LOG"; }

log "publishing origin $URL"

# Serialise with any other build, so two publishes never fight over out/.
exec 9>"$LOCK" || exit 1
flock -w 600 9 || { log "could not take the deploy lock"; exit 3; }

printf '%s\n' "$URL" | (cd apps/web && npx wrangler pages secret put API_ORIGIN --project-name "$PROJECT") >>"$LOG" 2>&1 \
    || log "warning: setting API_ORIGIN failed"

TOKEN="$(grep -E '^JOURNAL_TOKEN=' .env 2>/dev/null | cut -d= -f2- || true)"
if [ -n "$TOKEN" ]; then
    printf '%s\n' "$TOKEN" | (cd apps/web && npx wrangler pages secret put JOURNAL_TOKEN --project-name "$PROJECT") >>"$LOG" 2>&1 \
        || log "warning: setting JOURNAL_TOKEN failed"
fi

cd apps/web || exit 1
# The public site must never be built against this machine's local API. Force
# the same-origin /svc proxy into the exported bundle: an inherited env var or
# a leftover .env.development must not leak a localhost URL into production.
rm -rf out
export NEXT_PUBLIC_API_BASE_URL=/svc
if ! npm run build >"$BUILD_LOG" 2>&1; then
    log "build failed; last lines:"
    tail -8 "$BUILD_LOG" >>"$LOG"
    exit 4
fi
rm -rf "$STAGING"
cp -a out "$STAGING"
if grep -Rqs "http://localhost:8080" "$STAGING/_next/static/chunks"; then
    log "build error: exported bundle still points at http://localhost:8080"
    exit 4
fi
log "build ok (svc proxy)"

if ! npx wrangler pages deploy "$STAGING" --project-name "$PROJECT" --branch=main --commit-dirty=true \
    >>"$LOG" 2>&1; then
    log "deploy command failed"
    exit 5
fi
log "deploy command ok"

code=""
for _ in $(seq 1 15); do
    code="$(/usr/bin/curl -sS -m 8 -o /dev/null -w '%{http_code}' "https://$PROJECT.pages.dev/svc/healthz" 2>/dev/null || true)"
    [ "$code" = "200" ] && break
    sleep 4
done
if [ "$code" = "200" ]; then
    log "verified: https://$PROJECT.pages.dev/svc/healthz answered 200"
else
    log "warning: /svc/healthz answered ${code:-nothing} after the deploy"
fi

# A healthy proxy is not enough: the HTML must also reference a bundle that
# talks to /svc. This catches a deploy that shipped a localhost-bound build.
site_ok=0
for _ in $(seq 1 10); do
    html="$(/usr/bin/curl -fsS -m 8 -A "Mozilla/5.0" "https://$PROJECT.pages.dev/corners/" 2>/dev/null || true)"
    chunks="$(printf '%s' "$html" | grep -oE '/_next/static/chunks/[^"]+\.js' | sort -u || true)"
    if [ -n "$chunks" ]; then
        bad=0
        good=0
        for chunk in $chunks; do
            body="$(/usr/bin/curl -fsS -m 8 "https://$PROJECT.pages.dev$chunk" 2>/dev/null || true)"
            case "$body" in
                *localhost:8080*) bad=1; break ;;
                *'"/svc"'*) good=1 ;;
            esac
        done
        if [ "$bad" = "0" ] && [ "$good" = "1" ]; then
            site_ok=1
            break
        fi
    fi
    sleep 4
done
if [ "$site_ok" = "1" ]; then
    log "verified: public bundle uses the /svc proxy"
else
    log "warning: public bundle still looks stale or localhost-bound"
fi

# Restore the local export. It also uses /svc: local-web.mjs proxies that
# prefix to the Go API, so there is no localhost-bound build left in out/.
if NEXT_PUBLIC_API_BASE_URL=/svc npm run build >"$ROOT/.local/logs/publish-local.log" 2>&1; then
    log "local export rebuilt"
else
    log "warning: local export rebuild failed"
fi

exit 0
