FROM golang:1.27.4-alpine3.24 AS build

ARG SERVICE=gateway
WORKDIR /src

RUN apk add --no-cache git ca-certificates

COPY server/go.mod server/go.sum ./
RUN go mod download

COPY server/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/service ./cmd/${SERVICE}

FROM alpine:3.24.4

RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app
COPY --from=build /out/service /usr/local/bin/service
COPY server/migrations /app/migrations
COPY demo /app/demo

ENV MIGRATIONS_DIR=/app/migrations
ENV DEMO_ROUTES_DIR=/app/demo/routes

USER app
ENTRYPOINT ["/usr/local/bin/service"]
