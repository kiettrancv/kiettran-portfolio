# syntax=docker/dockerfile:1.7
ARG GO_IMAGE=golang:1.27.4-trixie
ARG RUNTIME_IMAGE=gcr.io/distroless/static-debian13:nonroot

FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN go mod download && go mod verify
RUN mkdir -p /out/licenses && cp /usr/local/go/LICENSE /out/licenses/Go-LICENSE && \
    go list -m -f '{{if .Dir}}{{.Path}} {{.Dir}}{{end}}' all > /out/licenses/modules.txt && \
    while read -r module directory; do \
      [ -n "$directory" ] || continue; \
      for notice in "$directory"/LICENSE* "$directory"/COPYING* "$directory"/NOTICE*; do \
        [ -f "$notice" ] || continue; \
        mkdir -p "/out/licenses/$module"; \
        cp "$notice" "/out/licenses/$module/"; \
      done; \
    done < /out/licenses/modules.txt
COPY cmd ./cmd
COPY internal ./internal
ARG TARGETOS
ARG TARGETARCH
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" -o /out/portfolio ./cmd/server && \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" -o /out/portfolio-cli ./cmd/cli && \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" -o /out/portfolio-archive ./cmd/archive && \
    mkdir -p /out/data

FROM ${RUNTIME_IMAGE}
ARG VCS_REF=unknown
LABEL org.opencontainers.image.title="KietTran Portfolio CMS" \
      org.opencontainers.image.revision=$VCS_REF
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=build /out/portfolio /out/portfolio-cli /out/portfolio-archive /app/
COPY THIRD_PARTY_NOTICES.txt /app/THIRD_PARTY_NOTICES.txt
COPY --from=build /out/licenses /app/licenses
USER 65532:65532
ENV APP_HOST=0.0.0.0 DATA_DIR=/data GOMEMLIMIT=192MiB
EXPOSE 8080
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=30s --timeout=4s --start-period=15s --retries=3 CMD ["/app/portfolio-cli", "healthcheck", "--ready"]
ENTRYPOINT ["/app/portfolio"]
