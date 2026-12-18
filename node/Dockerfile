# syntax=docker/dockerfile:1.7
FROM golang:1.23-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/node ./cmd/node && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/node /node
COPY --from=build --chown=65532:65532 /out/data /data
USER nonroot
VOLUME /data
ENV DATA_DIR=/data RPC_ADDR=:8545 P2P_PORT=4001
EXPOSE 8545 4001
ENTRYPOINT ["/node"]
