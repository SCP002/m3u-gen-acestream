#!/bin/sh
set -eu

IFACE="${USQUE_IFACE:?USQUE_IFACE is not set}"
ENDPOINT="${USQUE_ENDPOINT:?USQUE_ENDPOINT is not set}"
ENDPOINT="${ENDPOINT%:*}"

DEFAULT_ROUTE="$(ip -4 route show default | awk '$2 == "via" { print; exit }')"
if [ -z "$DEFAULT_ROUTE" ]; then
    echo "No original gateway route found for $ENDPOINT" >&2
    exit 1
fi

GATEWAY="$(printf '%s\n' "$DEFAULT_ROUTE" | awk '{ print $3 }')"
DEV="$(printf '%s\n' "$DEFAULT_ROUTE" | awk '{ for (i = 1; i <= NF; i++) if ($i == "dev") { print $(i + 1); exit } }')"
ip route replace "$ENDPOINT/32" via "$GATEWAY" dev "$DEV"

# Keep LAN/private destinations.
for PRIVATE_NET in 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16; do
    ip route replace "$PRIVATE_NET" via "$GATEWAY" dev "$DEV"
done

# Keep the original default as a lower-priority fallback when the tunnel
# interface disappears. `ip route change` matches the route by its current
# metric, so the implicit metric-0 route must be recreated.
CURRENT_METRIC="$(printf '%s\n' "$DEFAULT_ROUTE" | awk '{ for (i = 1; i <= NF; i++) if ($i == "metric") { print $(i + 1); exit } }')"
CURRENT_METRIC="${CURRENT_METRIC:-0}"
if [ "$CURRENT_METRIC" -lt 1000 ]; then
    ip route del default via "$GATEWAY" dev "$DEV"
    ip route add default via "$GATEWAY" dev "$DEV" metric 1000
fi

ip route replace default dev "$IFACE" metric 100
ip -6 route replace default dev "$IFACE" metric 100 2>/dev/null || true
echo "WARP tunnel default route via $IFACE installed"
