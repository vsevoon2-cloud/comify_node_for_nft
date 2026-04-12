# syntax=docker/dockerfile:1
FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY packages/contracts/go packages/contracts/go
COPY services/metadata services/metadata
ENV GOTOOLCHAIN=local
ENV GOSUMDB=off
WORKDIR /src/services/metadata
RUN go mod download
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /metadata ./cmd/metadata

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /metadata /usr/local/bin/metadata
ENV GRPC_LISTEN=:50052
EXPOSE 50052
ENTRYPOINT ["/usr/local/bin/metadata"]
