ARG POSTGRES_VERSION=18.7

FROM --platform=$BUILDPLATFORM golang:1.27.5 AS build

ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG BUILD_IDENTITY
ARG LOCAL_BUILD=0
ARG COVERAGE=0
ARG GOTOOLCHAIN=auto
ARG VERSION

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN test "$(go run ./cmd/docflow-server version)" = "$VERSION" \
    && flags="$(DOCFLOW_LOCAL_BUILD=$LOCAL_BUILD go run ./tools/buildmeta from-identity "$BUILD_IDENTITY")" \
    && if [ "$COVERAGE" = "1" ]; then \
         CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -cover -trimpath -ldflags "$flags" -o /out/docflow-server ./cmd/docflow-server; \
       else \
         CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "$flags" -o /out/docflow-server ./cmd/docflow-server; \
       fi

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o /out/seq-init ./cmd/seq-init

# Keep the exact PostgreSQL client version without inheriting the database server.
FROM postgres:${POSTGRES_VERSION}-alpine3.25 AS pg-tools

# musl ldd lists the architecture-specific loader and transitive libraries.
# Dereference symlinks but preserve the paths used by the loader.
RUN set -eu; \
    mkdir -p /runtime/usr/local/bin /runtime/etc/ssl/certs /runtime/usr/share /runtime/tmp; \
    chmod 1777 /runtime/tmp; \
    mkdir -p /runtime/var/lib/docflow/backups; \
    chown -R 65532:65532 /runtime/var/lib/docflow; \
    cp /etc/ssl/certs/ca-certificates.crt /runtime/etc/ssl/certs/; \
    cp -a /usr/share/zoneinfo /runtime/usr/share/; \
    for tool in pg_dump pg_restore; do \
        cp "/usr/local/bin/$tool" /runtime/usr/local/bin/; \
        ldd "/usr/local/bin/$tool" >> /tmp/pg-libs; \
    done; \
    awk '$1 ~ /^\// {print $1} $2 == "=>" {print $3}' /tmp/pg-libs | sort -u | \
    while read -r lib; do \
        mkdir -p "/runtime${lib%/*}"; \
        cp -L "$lib" "/runtime$lib"; \
    done; \
    chroot /runtime /usr/local/bin/pg_dump --version; \
    chroot /runtime /usr/local/bin/pg_restore --version

FROM scratch
ENV PATH=/usr/local/bin

ARG VERSION=dev
ARG BUILD_IDENTITY
LABEL org.opencontainers.image.title="Docflow Server" \
      org.opencontainers.image.description="Docflow management API and transactional outbox worker" \
      org.opencontainers.image.version=$VERSION \
      io.docflow.build.identity=$BUILD_IDENTITY \
      org.opencontainers.image.source="https://github.com/Volkov-D-A/docs-register-and-track"

COPY --from=pg-tools /runtime/ /
COPY --from=build /out/docflow-server /usr/local/bin/docflow-server
COPY --from=build /out/seq-init /usr/local/bin/seq-init
USER 65532:65532
HEALTHCHECK --interval=30s --timeout=10s --start-period=30s --retries=3 \
    CMD ["/usr/local/bin/docflow-server", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/docflow-server"]
CMD ["run"]
