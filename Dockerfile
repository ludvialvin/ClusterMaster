# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/cluster-master .

FROM scratch

COPY --from=builder /out/cluster-master /cluster-master

EXPOSE 8080
VOLUME ["/data"]

ENTRYPOINT ["/cluster-master"]
CMD ["-addr", ":8080", "-state", "/data/state.json"]
