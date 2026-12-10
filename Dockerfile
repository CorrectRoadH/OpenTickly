# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM ghcr.io/voidzero-dev/vite-plus:1.7.0 AS website-builder

USER root
RUN mkdir -p /workspace && chown vp:vp /workspace
USER vp
WORKDIR /workspace

COPY --chown=vp:vp package.json pnpm-lock.yaml pnpm-workspace.yaml tsconfig.json ./
COPY --chown=vp:vp patches/@sentry__bundler-plugins@11.13.0.patch ./patches/@sentry__bundler-plugins@11.13.0.patch
COPY --chown=vp:vp patches/sentry@0.49.0.patch ./patches/sentry@0.49.0.patch

# Manifests-first: copy every workspace member's package.json so pnpm can resolve
# the full graph, keeping the install layer cached across source-only edits.
COPY --chown=vp:vp apps/website/package.json ./apps/website/
COPY --chown=vp:vp apps/landing/package.json ./apps/landing/
COPY --chown=vp:vp apps/update-worker/package.json ./apps/update-worker/
COPY --chown=vp:vp packages/web-ui/package.json ./packages/web-ui/
COPY --chown=vp:vp packages/shared-contracts/package.json ./packages/shared-contracts/
COPY --chown=vp:vp packages/monitoring/package.json ./packages/monitoring/

RUN --mount=type=cache,id=opentoggl-pnpm,target=/home/vp/.local/share/pnpm/store,uid=1000,gid=1000 \
    vp install --filter opentoggl --filter @opentickly/website... --frozen-lockfile --ignore-scripts

COPY --chown=vp:vp apps/website ./apps/website
COPY --chown=vp:vp packages ./packages
COPY --chown=vp:vp tools ./tools

ARG SOURCE_SHA
RUN --mount=type=secret,id=SENTRY_AUTH_TOKEN,env=SENTRY_AUTH_TOKEN vp run @opentickly/website#build

FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS builder

ARG TARGETOS
ARG TARGETARCH

WORKDIR /workspace

COPY go.mod go.sum ./
RUN --mount=type=cache,id=opentoggl-gomod,target=/go/pkg/mod \
    go mod download
COPY apps ./apps
COPY --from=website-builder /workspace/apps/website/dist ./apps/backend/internal/web/dist

ARG OPENTOGGL_VERSION=dev
RUN --mount=type=cache,id=opentoggl-gomod,target=/go/pkg/mod \
    --mount=type=cache,id=opentoggl-gobuild,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w -X main.version=${OPENTOGGL_VERSION}" \
    -o /out/opentoggl ./apps/backend

FROM alpine:3.22 AS release
WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata \
    && printf '# required by current bootstrap env loader for runtime startup\n' > /app/.env.local \
    && adduser -D -u 10001 opentoggl

COPY --link --chmod=0755 apps/backend/opentoggl-entrypoint.sh /usr/local/bin/opentoggl-entrypoint
COPY --link --from=builder /out/opentoggl /usr/local/bin/opentoggl

ARG SOURCE_SHA
ENV SENTRY_RELEASE=api@${SOURCE_SHA}

ARG OPENTOGGL_VERSION=dev
LABEL org.opencontainers.image.title="OpenTickly" \
      org.opencontainers.image.description="Single-image OpenTickly runtime (web + API)" \
      org.opencontainers.image.source="https://github.com/CorrectRoadH/OpenTickly" \
      org.opencontainers.image.version="${OPENTOGGL_VERSION}"

USER opentoggl

EXPOSE 8080

ENTRYPOINT ["opentoggl-entrypoint"]
