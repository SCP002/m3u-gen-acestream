FROM ubuntu:22.04

RUN apt-get update && apt-get install -y --no-install-recommends nftables \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /opt/zapret

ARG ZAPRET_SHA256=00144e38f19ad1a82e5671310fcf854f0a27a7af3a17e2038b027336eb8caac6

ADD --checksum=sha256:${ZAPRET_SHA256} \
    https://github.com/bol-van/zapret2/releases/download/v1.0.9/zapret2-v1.0.9.tar.gz /tmp/zapret.tgz

RUN tar xzf /tmp/zapret.tgz --strip-components=1 \
    zapret2-v1.0.9/binaries/linux-x86_64/nfqws2 zapret2-v1.0.9/lua \
    && binaries/linux-x86_64/nfqws2 --version

COPY start.sh rules.nft ./

ENTRYPOINT ["sh", "start.sh"]
