FROM golang:1.24-alpine AS builder

WORKDIR /src/be/services/booking
COPY be/platform /src/be/platform
COPY contracts /src/contracts
COPY be/services/booking/go.mod be/services/booking/go.sum ./
RUN go mod download
COPY be/services/booking/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/booking ./cmd/booking

FROM alpine:3.22
RUN apk add --no-cache ca-certificates busybox-extras && addgroup -S app && adduser -S -G app app
COPY --from=builder /out/booking /usr/local/bin/booking
USER app
EXPOSE 9095
ENTRYPOINT ["/usr/local/bin/booking"]
