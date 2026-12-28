FROM node:26-trixie-slim AS node-base

FROM node-base AS frontend-builder
WORKDIR /build
COPY panel/frontend/package*.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY panel/frontend/ ./
RUN npm run build && \
    find dist/assets -type f \( -name '*.js' -o -name '*.css' \) -size +1024c -exec gzip -9nk {} +

FROM golang:1.27.4-trixie AS go-builder
ENV GOTOOLCHAIN=local
ARG APP_VERSION=dev
ARG GO_AGENT_LDFLAGS="-s -w -X main.agentVersion=${APP_VERSION}"
WORKDIR /src
COPY plugin-sdk/go.mod plugin-sdk/go.sum ./plugin-sdk/
COPY go-agent/go.mod go-agent/go.sum ./go-agent/
WORKDIR /src/go-agent
RUN --mount=type=cache,target=/go/pkg/mod go mod download
WORKDIR /src
COPY plugin-sdk/ ./plugin-sdk/
COPY go-agent/ ./go-agent/
WORKDIR /src/go-agent

FROM go-builder AS agent-packages
COPY scripts/build-agent-assets.sh /build-agent-assets.sh
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    sh /build-agent-assets.sh /out "$GO_AGENT_LDFLAGS" gzip

FROM go-builder AS agent-binary
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags "${GO_AGENT_LDFLAGS}" -o /out/nre-agent ./cmd/nre-agent

FROM golang:1.27.4-trixie AS backend-go-builder
ARG APP_VERSION=dev
ARG BUILD_TIME=dev
ENV GOTOOLCHAIN=local
WORKDIR /src
COPY plugin-sdk/go.mod plugin-sdk/go.sum ./plugin-sdk/
COPY go-agent/go.mod go-agent/go.sum ./go-agent/
COPY panel/backend-go/go.mod panel/backend-go/go.sum ./panel/backend-go/
WORKDIR /src/panel/backend-go
RUN --mount=type=cache,target=/go/pkg/mod go mod download
WORKDIR /src
COPY plugin-sdk/ ./plugin-sdk/
COPY go-agent/ ./go-agent/
COPY panel/backend-go/ ./panel/backend-go/
WORKDIR /src/panel/backend-go
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X main.appVersion=${APP_VERSION} -X main.buildTime=${BUILD_TIME}" \
      -o /out/nre-control-plane ./cmd/nre-control-plane

FROM gcr.io/distroless/static-debian12 AS go-agent-runtime
COPY --from=agent-binary /out/nre-agent /usr/local/bin/nre-agent
ENTRYPOINT ["/usr/local/bin/nre-agent"]

FROM alpine:3.23 AS control-plane-runtime
ENV PANEL_BACKEND_HOST=0.0.0.0 \
    PANEL_BACKEND_PORT=8080
WORKDIR /opt/nginx-reverse-emby
COPY --from=backend-go-builder /usr/share/zoneinfo/ /usr/share/zoneinfo/
COPY --chmod=755 scripts/join-agent.sh scripts/deploy-compose.sh ./scripts/
COPY --chmod=644 scripts/join-agent.ps1 ./scripts/
COPY official-market.lock ./official-market.lock
COPY --from=frontend-builder /build/dist ./panel/frontend/dist/
COPY --from=backend-go-builder /out/nre-control-plane /usr/local/bin/nre-control-plane
COPY --from=agent-packages /out/ ./panel/public/agent-assets/

VOLUME ["/opt/nginx-reverse-emby/panel/data"]
# The image exposes only the existing panel/control listener. Internal relay
# mTLS runs on agent-managed data-plane listeners, not a second control port.
EXPOSE 8080
CMD ["/usr/local/bin/nre-control-plane"]
