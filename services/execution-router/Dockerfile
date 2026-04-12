# syntax=docker/dockerfile:1
FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY packages/contracts/go packages/contracts/go
COPY services/execution-router services/execution-router
ENV GOTOOLCHAIN=local
ENV GOSUMDB=off
WORKDIR /src/services/execution-router
RUN go mod download
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /router ./cmd/router

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /router /usr/local/bin/router
ENV GRPC_LISTEN=:50051
ENV HTTP_LISTEN=:8080
EXPOSE 50051
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/router"]
