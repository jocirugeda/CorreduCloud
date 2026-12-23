# syntax=docker/dockerfile:1
# Motor de CorreduCloud: ingesta EIAC (ingest -vigilar) y publicador (worker).
#
#   docker build -t correducloud .
#
# Base debian:bookworm-slim y no distroless: el validador XSD ejecuta xmllint
# (libxml2-utils). Los XSD oficiales EIAC no se redistribuyen: se montan en
# /app/xsd (EIAC_XSD_DIR) en solo lectura.

ARG GO_VERSION=1.26

FROM golang:${GO_VERSION}-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/correducloud ./cmd/correducloud

FROM debian:bookworm-slim
ARG VERSION=dev
LABEL org.opencontainers.image.title="correducloud" \
      org.opencontainers.image.description="Motor de ingesta EIAC y publicación de CorreduCloud" \
      org.opencontainers.image.source="https://github.com/jocirugeda/CorreduCloud" \
      org.opencontainers.image.version="${VERSION}"
RUN apt-get update \
 && apt-get install -y --no-install-recommends libxml2-utils ca-certificates tzdata \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd --system --gid 10001 corredu \
 && useradd --system --uid 10001 --gid corredu --home-dir /data --shell /usr/sbin/nologin corredu \
 && mkdir -p /data/inbox /data/vault /data/markdown /data/ia /app/xsd \
 && chown -R corredu:corredu /data
COPY --from=build /out/correducloud /usr/local/bin/correducloud
ENV EIAC_INBOX=/data/inbox \
    VAULT_DIR=/data/vault \
    EIAC_XSD_DIR=/app/xsd \
    TZ=Europe/Madrid
USER corredu:corredu
WORKDIR /data
VOLUME ["/data/inbox", "/data/vault"]
ENTRYPOINT ["correducloud"]
CMD ["worker"]
