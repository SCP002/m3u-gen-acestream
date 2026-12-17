#!/bin/sh
set -eu

CONFIG="${WARP_CONFIG:-/etc/usque/config.json}"
INTERFACE="${WARP_INTERFACE:-warp0}"
SNI="${WARP_SNI:-www.cloudflare.com}"
PORT="${WARP_PORT:-443}"

exec /usr/local/bin/usque nativetun \
    --config "$CONFIG" \
    --http2 \
    --sni-address "$SNI" \
    --connect-port "$PORT" \
    --interface-name "$INTERFACE" \
    --on-connect /usr/local/bin/warp-on-connect.sh
