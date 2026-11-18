FROM golang:1.24-alpine AS builder

WORKDIR /src/be/services/payment
COPY be/platform /src/be/platform
COPY contracts /src/contracts
COPY be/services/payment/go.mod be/services/payment/go.sum ./
RUN go mod download
COPY be/services/payment/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/payment ./cmd/payment

FROM alpine:3.22
RUN apk add --no-cache ca-certificates busybox-extras && addgroup -S app && adduser -S -G app app
COPY --from=builder /out/payment /usr/local/bin/payment
USER app
EXPOSE 9096
ENTRYPOINT ["/usr/local/bin/payment"]
