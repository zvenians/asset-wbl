FROM node:22-alpine AS web
WORKDIR /src
RUN npm install -g pnpm@10.28.0
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps ./apps
COPY packages ./packages
RUN pnpm install --frozen-lockfile && pnpm build

FROM golang:1.26-alpine AS go-build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/wbl-api ./cmd/server \
 && CGO_ENABLED=0 go build -trimpath -o /out/wbl-worker ./cmd/worker \
 && CGO_ENABLED=0 GOBIN=/out go install github.com/pressly/goose/v3/cmd/goose@v3.26.0

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S wbl && adduser -S -G wbl wbl \
 && mkdir -p /var/lib/wbl/files && chown wbl:wbl /var/lib/wbl/files
WORKDIR /app
COPY --from=go-build /out/ /usr/local/bin/
COPY --from=go-build /src/migrations ./migrations
COPY --from=web /src/apps/workspace/dist ./workspace
COPY --from=web /src/apps/reporting-portal/dist ./portal
ENV WEB_DIST_DIR=/app/workspace PORTAL_DIST_DIR=/app/portal FILE_STORAGE_DIR=/var/lib/wbl/files
USER wbl
EXPOSE 8080
CMD ["wbl-api"]
