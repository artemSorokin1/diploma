FROM golang:1.22-alpine AS builder
RUN apk add --no-cache gcc musl-dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -o /sdsync ./cmd/sdsync

FROM alpine:3.20
RUN apk add --no-cache iproute2 curl jq bash coreutils
COPY --from=builder /sdsync /usr/local/bin/sdsync
RUN mkdir -p /data/watch /data/cas /data
EXPOSE 8080
ENTRYPOINT ["sdsync"]
