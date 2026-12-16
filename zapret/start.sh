#!/bin/sh
set -eu
nft -f rules.nft
exec binaries/linux-x86_64/nfqws2 --qnum=200 \
    --lua-init=@lua/zapret-lib.lua --lua-init=@lua/zapret-antidpi.lua \
    --filter-tcp=1-65535 --out-range=-d20 \
    --payload=unknown \
    --lua-desync=multisplit:pos=4:payload=unknown
