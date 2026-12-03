# Build from the repository root: docker build -f api/Dockerfile .
FROM golang:1.27-alpine AS build
WORKDIR /src/api
RUN apk add --no-cache ca-certificates git
COPY api/go.mod api/go.sum ./
RUN go mod download
COPY api/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/bootstrap-admin ./cmd/bootstrap-admin

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S gomarket \
    && adduser -S -G gomarket -h /nonexistent gomarket
WORKDIR /app
COPY --from=build --chown=gomarket:gomarket /out/ /app/bin/
COPY --chown=gomarket:gomarket db/migrations/ /app/db/migrations/
ENV HTTP_ADDR=:8080 \
    MIGRATIONS_DIR=/app/db/migrations
USER gomarket:gomarket
EXPOSE 8080
ENTRYPOINT ["/app/bin/api"]
