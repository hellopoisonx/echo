# syntax=docker/dockerfile:1

ARG GO_VERSION=1.26.3

FROM golang:${GO_VERSION}-alpine AS builder

WORKDIR /src

RUN apk add --no-cache git ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/echo ./cmd/echo

FROM alpine:3.22

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata wget && \
    addgroup -S echo && adduser -S echo -G echo

COPY --from=builder /out/echo /usr/local/bin/echo

USER echo

EXPOSE 9000

ENTRYPOINT ["/usr/local/bin/echo"]
CMD ["serve"]
