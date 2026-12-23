# syntax=docker/dockerfile:1
# TimeCodin in one small image: the web UI is built, embedded in the Go binary,
# and the binary runs alone on a distroless base. Data lives in /data.

FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml ./
# A private registry, if you use one: docker build --secret id=npmrc,src=$HOME/.npmrc .
RUN --mount=type=secret,id=npmrc,target=/root/.npmrc pnpm install --frozen-lockfile
COPY web/ ./
# The What’s new page is made from it.
COPY CHANGELOG.md ../
ENV BOARDUI_TELEMETRY_DISABLED=1
RUN pnpm build

FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/
COPY --from=web /src/web/dist ./web/dist
# SQLite is pure Go here, so the binary needs no C libraries.
ARG VERSION=
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.release=$VERSION" -o /out/timecodin ./cmd/timecodin
RUN mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
LABEL org.opencontainers.image.source=https://github.com/davidamunga/timecodin \
      org.opencontainers.image.licenses=AGPL-3.0-only
COPY --from=server /out/timecodin /timecodin
COPY LICENSE web/public/licenses.txt /licenses/
COPY --from=server --chown=65532:65532 /out/data /data
ENV TIMECODIN_ADDR=:8080 \
    TIMECODIN_DB=/data/timecodin.db
VOLUME /data
EXPOSE 8080
HEALTHCHECK --start-period=60s --start-interval=1s CMD ["/timecodin", "health"]
ENTRYPOINT ["/timecodin"]
CMD ["serve"]
