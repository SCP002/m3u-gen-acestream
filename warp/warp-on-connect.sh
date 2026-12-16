#!/bin/sh
set -eu

IFACE="${WARP_INTERFACE:-warp0}"

ip route replace default dev "$IFACE" metric 100
ip -6 route replace default dev "$IFACE" metric 100 2>/dev/null || true
echo "WARP tunnel default route via $IFACE installed"
