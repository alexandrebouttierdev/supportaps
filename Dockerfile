# syntax=docker/dockerfile:1
FROM node:24-bookworm-slim@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8 AS frontend
WORKDIR /work
# Les fichiers de développement et les dépendances Node restent dans cette étape.
RUN --mount=type=bind,target=/source,readonly \
    --mount=type=secret,id=proxy_ca \
    if [ -r /run/secrets/proxy_ca ]; then export NODE_EXTRA_CA_CERTS=/run/secrets/proxy_ca; fi && \
    cp /source/package.json /source/package-lock.json . && \
    cp -R /source/web ./web && npm ci --omit=dev --ignore-scripts --fetch-retries=1 --fetch-timeout=20000 && npm run build

FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS source-build
WORKDIR /src
ARG SUPPORTOPS_VERSION=dev
# SQLite utilise le compilateur C fourni par l’image de compilation.
RUN --mount=type=bind,target=/src,readonly \
    --mount=from=frontend,source=/work/web/static,target=/src/web/static,readonly \
    --mount=type=secret,id=proxy_ca \
    if [ -r /run/secrets/proxy_ca ]; then \
      cat /etc/ssl/certs/ca-certificates.crt /run/secrets/proxy_ca > /tmp/build-cas.pem && \
      export SSL_CERT_FILE=/tmp/build-cas.pem; \
    fi && go mod download && CGO_ENABLED=1 go build -trimpath -tags sqlite_omit_load_extension,netgo,osusergo \
    -ldflags="-s -w -X main.version=${SUPPORTOPS_VERSION} -linkmode external -extldflags -static" -o /supportops ./cmd/supportops && rm -f /tmp/build-cas.pem

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS runtime
ENV APP_HOST=0.0.0.0 APP_PORT=3000 DATABASE_PATH=/var/lib/supportops/supportops.db
EXPOSE 3000
HEALTHCHECK --interval=30s --timeout=4s CMD ["/usr/local/bin/supportops", "healthcheck"]
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/supportops"]


# Le contexte local permet d’empaqueter le binaire vérifié de la release.
FROM scratch AS supportops_binary
FROM runtime AS package
COPY --from=supportops_binary --chmod=0755 /supportops /usr/local/bin/supportops

# La cible par défaut compile toujours les sources dans Docker.
FROM runtime AS release
COPY --from=source-build /supportops /usr/local/bin/supportops
