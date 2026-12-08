# syntax=docker/dockerfile:1
FROM golang:1.24-alpine AS build
WORKDIR /src

# The module ships without go.sum; `go mod tidy` resolves and records dependency checksums
# inside the container so the image builds on a clean checkout.
COPY go.mod ./
COPY . .
RUN go mod tidy \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.20
RUN apk add --no-cache ca-certificates \
 && adduser -D -u 10001 app
COPY --from=build /out/server /usr/local/bin/server
USER app
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/server"]
