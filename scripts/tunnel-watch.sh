#!/usr/bin/env bash
#
# Keeps the quick tunnel and the Pages origin in step.
#
# The free trycloudflare tunnel is not stable: it expires server-side after a
# while, and when it dies every /svc call returns 530. This watcher checks the
# current origin, and when it stops answering it starts a new tunnel, updates
# local state, pushes the new API_ORIGIN secret to Pages, redeploys, and rebuilds
# the local export.
#
# Run it in the background: scripts/tunnel-watch.sh
# It logs to .local/logs/tunnel-watch.log.

set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

ORIGIN_FILE=".local/api-origin.txt"
LOG=".local/logs/tunnel-watch.log"
BIN=".local/bin/cloudflared"
TUNNEL_LOG=".local/logs/cloudflared.log"
PROJECT="oddsvault-web"
API_LOCAL="http://127.0.0.1:8080/healthz"
PAGES_HEALTH="https://$PROJECT.pages.dev/svc/healthz"
CHECK_INTERVAL="${CHECK_INTERVAL:-30}"
# A Pages deployment can keep pointing at an expired tunnel while a new tunnel
# is already healthy. Re-check what the site actually serves and republish at
# most once every five minutes, so a stale origin cannot sit for hours.
LAST_PUBLISH=0

mkdir -p .local/logs

log() {
  printf '%s %s\n' "$(date -Is)" "$*" >>"$LOG"
}

tunnel_up() {
  local url
  url="$(cat "$ORIGIN_FILE" 2>/dev/null || true)"
  [ -n "$url" ] || return 1
  curl -fsS -m 8 "$url/healthz" >/dev/null 2>&1
}

local_api_up() {
  curl -fsS -m 5 "$API_LOCAL" >/dev/null 2>&1
}

pages_up() {
  curl -fsS -m 8 "$PAGES_HEALTH" >/dev/null 2>&1
}

start_tunnel() {
  local old_pid
  for old_pid in $(pgrep -f "[c]loudflared tunnel --no-autoupdate --url http://127.0.0.1:8080" 2>/dev/null); do
    kill "$old_pid" 2>/dev/null
  done
  sleep 1
  : >"$TUNNEL_LOG"
  setsid nohup "$BIN" tunnel --no-autoupdate --url http://127.0.0.1:8080 \
    >"$TUNNEL_LOG" 2>&1 </dev/null &
  log "cloudflared started"

  local url="" attempt
  for attempt in $(seq 1 30); do
    # A DNS failure makes cloudflared log its control-plane endpoint
    # ("https://api.trycloudflare.com/tunnel") in the error text. That is not
    # the public hostname, so it must never become the Pages origin. Only a
    # hostname from the "Your quick Tunnel has been created" banner counts.
    url="$(grep -Eo 'https://[a-z0-9-]+\.trycloudflare\.com' "$TUNNEL_LOG" \
      | grep -Ev '^https://(api|www|developers|dash|one)\.' | head -1)"
    [ -n "$url" ] && break
    if ! pgrep -f "[c]loudflared tunnel --no-autoupdate --url http://127.0.0.1:8080" >/dev/null 2>&1; then
      log "cloudflared exited before a tunnel was assigned"
      return 1
    fi
    sleep 2
  done
  if [ -z "$url" ]; then
    log "no tunnel url after 60s"
    return 1
  fi

  # Do not publish the origin until the tunnel actually answers health. A bad
  # URL left in the origin file would make Pages serve 530 on every /svc call.
  local code="000" attempt
  for attempt in $(seq 1 30); do
    code="$(curl -sS -m 5 -o /dev/null -w '%{http_code}' "$url/healthz" 2>/dev/null || true)"
    [ "$code" = "200" ] && break
    sleep 2
  done
  if [ "$code" != "200" ]; then
    log "tunnel did not answer health after 60s (last $code)"
    return 1
  fi
  printf '%s\n' "$url" >"$ORIGIN_FILE"
  log "tunnel url $url"
  log "tunnel healthy"
  return 0
}

publish_origin() {
  local url
  url="$(cat "$ORIGIN_FILE")"
  if "$ROOT/scripts/publish-pages.sh" "$url"; then
    log "pages deployed for $url and verified"
    return 0
  fi
  log "pages publish failed for $url; see .local/logs/publish-pages.log"
  return 1
}

log "watcher started (pid $$)"

# An older run could have written a control-plane hostname into the origin
# file. Clear it so the first check reopens a real tunnel instead of trusting
# a URL that cannot serve /svc.
case "$(cat "$ORIGIN_FILE" 2>/dev/null || true)" in
  https://api.* | https://www.* | https://developers.* | https://dash.* | https://one.*)
    log "clearing invalid origin from a previous run"
    : >"$ORIGIN_FILE"
    ;;
esac

while true; do
  if ! local_api_up; then
    log "local api is not answering; not touching the tunnel"
  elif ! tunnel_up; then
    log "tunnel is unhealthy; restarting"
    if start_tunnel; then
      LAST_PUBLISH="$(date +%s)"
      if ! publish_origin; then
        # A failed publish (for example an unreachable Cloudflare auth server)
        # must not sit out the five minute throttle. Retry on the next check.
        LAST_PUBLISH=0
      fi
    fi
  elif ! pages_up; then
    now="$(date +%s)"
    if [ $((now - LAST_PUBLISH)) -ge 300 ]; then
      LAST_PUBLISH="$now"
      log "pages origin is not answering; republishing"
      if ! publish_origin; then
        LAST_PUBLISH=0
      fi
    fi
  fi
  sleep "$CHECK_INTERVAL"
done
