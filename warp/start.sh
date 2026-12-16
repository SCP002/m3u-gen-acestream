#!/bin/sh
set -eu

CONFIG="${WARP_CONFIG:-/etc/usque/config.json}"
INTERFACE="${WARP_INTERFACE:-warp0}"
SNI="${WARP_SNI:-www.cloudflare.com}"
PORT="${WARP_PORT:-443}"

ENDPOINT="${WARP_ENDPOINT:-}"
if [ -z "$ENDPOINT" ]; then
    ENDPOINT="$(sed -n 's/.*"endpoint_h2_v4"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$CONFIG" | head -n 1)"
fi
ENDPOINT="${ENDPOINT:-162.159.198.2}"

DEFAULT_ROUTE="$(ip -4 route show default | awk '$2 == "via" { print; exit }')"
if [ -n "$DEFAULT_ROUTE" ]; then
    GATEWAY="$(printf '%s\n' "$DEFAULT_ROUTE" | awk '{ print $3 }')"
    DEV="$(printf '%s\n' "$DEFAULT_ROUTE" | awk '{ for (i = 1; i <= NF; i++) if ($i == "dev") { print $(i + 1); exit } }')"
    ip route replace "$ENDPOINT/32" via "$GATEWAY" dev "$DEV"
    # Keep the original default as a lower-priority fallback when the tunnel
    # interface disappears. `ip route change ... metric` does not work on
    # Docker-created metric-0 default routes, so replace it explicitly.
    CURRENT_METRIC="$(printf '%s\n' "$DEFAULT_ROUTE" | awk '{ for (i = 1; i <= NF; i++) if ($i == "metric") { print $(i + 1); exit } }')"
    CURRENT_METRIC="${CURRENT_METRIC:-0}"
    if [ "$CURRENT_METRIC" -lt 1000 ]; then
        ip route del default via "$GATEWAY" dev "$DEV"
        ip route add default via "$GATEWAY" dev "$DEV" metric 1000
    fi
elif [ -n "${WARP_ENDPOINT_GATEWAY:-}" ]; then
    ip route replace "$ENDPOINT/32" via "$WARP_ENDPOINT_GATEWAY" dev "${WARP_ORIGIN_DEV:-eth0}"
else
    echo "No gateway route found for $ENDPOINT; set WARP_ENDPOINT_GATEWAY" >&2
    exit 1
fi

export WARP_INTERFACE="$INTERFACE"
exec /usr/local/bin/usque nativetun \
    --config "$CONFIG" \
    --http2 \
    --sni-address "$SNI" \
    --connect-port "$PORT" \
    --interface-name "$INTERFACE" \
    --on-connect /usr/local/bin/warp-on-connect.sh
