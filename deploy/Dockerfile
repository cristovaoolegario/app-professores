FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /api ./cmd/api

FROM postgres:16.16-alpine3.25@sha256:e7642ac3e515e24afb33f63eb6a21f3326e4c0ae6110129f5ef206ee48502c93 AS banco

FROM alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
# pg_dump e pg_restore vêm da imagem do banco, a mesma de compose.yaml: uma cópia
# feita por uma versão mais nova não se repõe nesta.
COPY --from=banco /usr/local/bin/pg_dump /usr/local/bin/pg_restore /usr/local/bin/
COPY --from=banco /usr/local/lib/libpq.so.5 /usr/local/lib/
RUN apk add --no-cache ca-certificates lz4-libs zstd-libs libldap krb5-libs && \
    adduser -D -H -u 10001 app && install -d -o app -g app -m 700 /copias
COPY --from=build /api /usr/local/bin/api
RUN pg_dump --version && pg_restore --version
LABEL app-professores=1
USER app
CMD ["api", "serve"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --start-interval=1s \
  CMD ["wget", "-qO", "/dev/null", "http://127.0.0.1:8080/healthz"]
