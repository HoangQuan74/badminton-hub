FROM golang:1.24-alpine AS builder

WORKDIR /src/be/services/cron
COPY be/platform /src/be/platform
COPY contracts /src/contracts
COPY be/services/cron/go.mod be/services/cron/go.sum ./
RUN go mod download
COPY be/services/cron/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/cron ./cmd/cron

FROM alpine:3.22
RUN apk add --no-cache ca-certificates busybox-extras && addgroup -S app && adduser -S -G app app
COPY --from=builder /out/cron /usr/local/bin/cron
USER app
ENTRYPOINT ["/usr/local/bin/cron"]
