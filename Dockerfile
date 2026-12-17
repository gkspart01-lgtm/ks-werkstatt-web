# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY server/go.mod ./
COPY server/*.go ./
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/server .

# distroless/static: nur CA-Zertifikate, tzdata, /tmp und ein nonroot-User (~2 MB)
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
# Fallback-Inhalt, falls (noch) kein GitHub-Sync konfiguriert ist
COPY site/ /srv/site/
ENV GOMEMLIMIT=24MiB GOGC=50 TZ=Europe/Berlin
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD ["/server", "healthcheck"]
ENTRYPOINT ["/server"]
