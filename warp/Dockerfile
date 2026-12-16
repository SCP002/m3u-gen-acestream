FROM ubuntu:22.04

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl iproute2 unzip \
    && rm -rf /var/lib/apt/lists/*

ARG USQUE_VERSION=5.0.0
ARG USQUE_SHA256=5a59df1db181e4bb3b8f362534c033d5a547477656c231b6bea906b01ce7be72

ADD --checksum=sha256:${USQUE_SHA256} \
    https://github.com/Diniboy1123/usque/releases/download/v${USQUE_VERSION}/usque_${USQUE_VERSION}_linux_amd64.zip \
    /tmp/usque.zip

RUN unzip -j /tmp/usque.zip usque -d /usr/local/bin \
    && rm /tmp/usque.zip

COPY start.sh warp-on-connect.sh /usr/local/bin/
RUN chmod 0755 /usr/local/bin/usque /usr/local/bin/start.sh /usr/local/bin/warp-on-connect.sh

ENTRYPOINT ["/usr/local/bin/start.sh"]
