FROM golang:1.26.1-bookworm AS builder

WORKDIR /usr/local/app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o notvpn-server .

FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    iproute2 \
    iptables \
    procps \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /usr/local/app

COPY --from=builder /usr/local/app/notvpn-server .

EXPOSE 8080/tcp
EXPOSE 9434/udp

CMD ["./notvpn-server"]